package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"nos/backend/nosd/pkg/agentclient"
)

// fakeNetAgent answers the network actions like nos-agent on systemd-networkd.
type fakeNetAgent struct {
	actions  []string
	revertAt time.Time
	// gone answers confirm and revert with 404 (the agent reverted already).
	gone bool
}

func (f *fakeNetAgent) PostJSON(_ context.Context, path string, body any, out any) error {
	req := body.(AgentRequest)
	f.actions = append(f.actions, req.Action)
	switch req.Action {
	case "network.interface.configure":
		b, _ := json.Marshal(map[string]string{"status": "pending", "revert_at": f.revertAt.Format(time.RFC3339)})
		return json.Unmarshal(b, out)
	case "network.interface.confirm", "network.interface.revert":
		if f.gone {
			return &agentclient.HTTPError{Status: http.StatusNotFound, Body: `{"error":"no network change is waiting"}`}
		}
		return nil
	}
	return &agentclient.HTTPError{Status: http.StatusBadRequest, Body: `{"error":"unknown action"}`}
}

func (f *fakeNetAgent) GetJSON(context.Context, string, any) error { return nil }

func netRouter(h *SystemConfigHandler) http.Handler {
	r := chi.NewRouter()
	r.Post("/interfaces/{iface}", h.ConfigureInterface)
	r.Post("/confirm", h.ConfirmNetwork)
	r.Post("/keep", h.KeepNetwork)
	r.Post("/revert", h.RevertNetwork)
	r.Get("/pending", h.PendingNetwork)
	return r
}

func netDo(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	var out map[string]any
	_ = json.Unmarshal(res.Body.Bytes(), &out)
	return res.Code, out
}

const pageToken = "abcdefghijklmnopqrstuvwxyz0123456789-_ABCDEF"

func newNetHandler(f *fakeNetAgent) (*SystemConfigHandler, http.Handler) {
	h := NewSystemConfigHandler(zerolog.Nop(), f)
	return h, netRouter(h)
}

// The page's token keeps the change; a wrong one doesn't, and the token
// isn't given to anyone who asks what is waiting.
func TestNetworkChangeConfirmedWithThePagesToken(t *testing.T) {
	f := &fakeNetAgent{revertAt: time.Now().Add(90 * time.Second)}
	_, r := newNetHandler(f)
	code, ans := netDo(t, r, "POST", "/interfaces/lo", `{"dhcp":false,"ipv4_address":"127.0.0.1/8","confirm_token":"`+pageToken+`"}`)
	if code != http.StatusAccepted || ans["status"] != "pending" || ans["confirm_token"] != pageToken || ans["revert_at"] == "" {
		t.Fatalf("apply: %d %v", code, ans)
	}
	code, ans = netDo(t, r, "GET", "/pending", "")
	if code != 200 || ans["pending"] != true || ans["interface"] != "lo" || ans["confirm_token"] != nil {
		t.Fatalf("pending: %d %v", code, ans)
	}
	// A second change waits for the first.
	if code, _ := netDo(t, r, "POST", "/interfaces/lo", `{"dhcp":true}`); code != http.StatusConflict {
		t.Fatalf("second change: %d", code)
	}
	if code, _ := netDo(t, r, "POST", "/confirm", `{"token":"`+strings.Repeat("x", 40)+`"}`); code != http.StatusForbidden {
		t.Fatalf("wrong token: %d", code)
	}
	if code, _ := netDo(t, r, "POST", "/confirm", `{"token":"short"}`); code != http.StatusBadRequest {
		t.Fatalf("malformed token: %d", code)
	}
	if code, ans := netDo(t, r, "POST", "/confirm", `{"token":"`+pageToken+`"}`); code != 200 || ans["status"] != "kept" {
		t.Fatalf("confirm: %d %v", code, ans)
	}
	if code, _ := netDo(t, r, "POST", "/confirm", `{"token":"`+pageToken+`"}`); code != http.StatusNotFound {
		t.Fatalf("second confirm: %d", code)
	}
	if got := strings.Join(f.actions, ","); got != "network.interface.configure,network.interface.confirm" {
		t.Fatalf("agent actions: %s", got)
	}
}

// Without a token from the page, nosd makes one and answers with it.
func TestNetworkChangeWithoutAPageToken(t *testing.T) {
	_, r := newNetHandler(&fakeNetAgent{revertAt: time.Now().Add(time.Minute)})
	code, ans := netDo(t, r, "POST", "/interfaces/lo", `{"dhcp":false,"ipv4_address":"127.0.0.1/8"}`)
	tok, _ := ans["confirm_token"].(string)
	if code != http.StatusAccepted || !reConfirmToken.MatchString(tok) {
		t.Fatalf("apply: %d %v", code, ans)
	}
	if code, _ := netDo(t, r, "POST", "/interfaces/lo", `{"dhcp":false,"ipv4_address":"127.0.0.1/8","confirm_token":"bad token"}`); code != http.StatusBadRequest {
		t.Fatalf("bad page token: %d", code)
	}
}

// Too late: the agent has put the previous settings back.
func TestNetworkConfirmTooLate(t *testing.T) {
	f := &fakeNetAgent{revertAt: time.Now().Add(-time.Second)}
	_, r := newNetHandler(f)
	if code, _ := netDo(t, r, "POST", "/interfaces/lo", `{"dhcp":false,"ipv4_address":"127.0.0.1/8","confirm_token":"`+pageToken+`"}`); code != http.StatusAccepted {
		t.Fatalf("apply: %d", code)
	}
	if code, _ := netDo(t, r, "POST", "/confirm", `{"token":"`+pageToken+`"}`); code != http.StatusGone {
		t.Fatalf("expired: %d", code)
	}
	// Reverted by the agent before nosd's clock ran out.
	f.revertAt, f.gone = time.Now().Add(time.Minute), true
	if code, _ := netDo(t, r, "POST", "/interfaces/lo", `{"dhcp":false,"ipv4_address":"127.0.0.1/8","confirm_token":"`+pageToken+`"}`); code != http.StatusAccepted {
		t.Fatalf("apply: %d", code)
	}
	if code, _ := netDo(t, r, "POST", "/confirm", `{"token":"`+pageToken+`"}`); code != http.StatusGone {
		t.Fatalf("reverted by the agent: %d", code)
	}
}

// Revert now; then nothing waits.
func TestNetworkRevertNow(t *testing.T) {
	f := &fakeNetAgent{revertAt: time.Now().Add(time.Minute)}
	_, r := newNetHandler(f)
	if code, _ := netDo(t, r, "POST", "/revert", ""); code != http.StatusNotFound {
		t.Fatalf("nothing waiting: %d", code)
	}
	netDo(t, r, "POST", "/interfaces/lo", `{"dhcp":false,"ipv4_address":"127.0.0.1/8"}`)
	if code, ans := netDo(t, r, "POST", "/revert", ""); code != 200 || ans["status"] != "reverted" {
		t.Fatalf("revert: %d %v", code, ans)
	}
	if _, ans := netDo(t, r, "GET", "/pending", ""); ans["pending"] != false {
		t.Fatalf("still pending: %v", ans)
	}
}

func TestNetworkChangeValidates(t *testing.T) {
	_, r := newNetHandler(&fakeNetAgent{revertAt: time.Now().Add(time.Minute)})
	for _, body := range []string{
		`{"dhcp":false,"ipv4_address":"10.0.0.1"}`,
		`{"dhcp":false,"ipv4_address":"10.0.0.1/24","ipv4_gateway":"x"}`,
		`{"dhcp":true,"dns":["not-an-ip"]}`,
	} {
		if code, _ := netDo(t, r, "POST", "/interfaces/lo", body); code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, code)
		}
	}
	if code, _ := netDo(t, r, "POST", "/interfaces/nosuchif0", `{"dhcp":true}`); code != http.StatusNotFound {
		t.Errorf("missing interface: %d", code)
	}
}

// A signed-in admin keeps it without the token (the page was reloaded).
func TestNetworkKeepWithASession(t *testing.T) {
	f := &fakeNetAgent{revertAt: time.Now().Add(time.Minute)}
	_, r := newNetHandler(f)
	if code, _ := netDo(t, r, "POST", "/keep", ""); code != http.StatusNotFound {
		t.Fatalf("nothing waiting: %d", code)
	}
	netDo(t, r, "POST", "/interfaces/lo", `{"dhcp":false,"ipv4_address":"127.0.0.1/8"}`)
	if code, ans := netDo(t, r, "POST", "/keep", ""); code != 200 || ans["status"] != "kept" {
		t.Fatalf("keep: %d %v", code, ans)
	}
	if _, ans := netDo(t, r, "GET", "/pending", ""); ans["pending"] != false {
		t.Fatalf("still pending: %v", ans)
	}
}
