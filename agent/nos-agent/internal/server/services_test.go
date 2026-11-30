package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeServiceCmd(t *testing.T, out string) *[]string {
	t.Helper()
	var ran []string
	old := serviceCmd
	serviceCmd = func(name string, args ...string) ([]byte, error) {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return []byte(out), nil
	}
	t.Cleanup(func() { serviceCmd = old })
	return &ran
}

func post(t *testing.T, h http.HandlerFunc, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(b)))
	return rec
}

// nosd reads a service's journal through the agent (it can't read the
// system journal), for allowed units only, with a capped number of lines
// (pre-v1 #27).
func TestJournal(t *testing.T) {
	ran := fakeServiceCmd(t, "2026-11-30T10:00:00+0000 host smbd[1]: ready\n")
	rec := post(t, handleJournal, map[string]any{"unit": "smbd", "lines": 50})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "smbd[1]: ready") {
		t.Fatalf("journal: %d %s", rec.Code, rec.Body.String())
	}
	if got := strings.Join(*ran, ";"); got != "journalctl -u smbd.service -n 50 --no-pager -o short-iso" {
		t.Fatalf("ran: %s", got)
	}
	*ran = nil
	post(t, handleJournal, map[string]any{"unit": "nos-app@whoami", "lines": 99999})
	if got := strings.Join(*ran, ";"); got != "journalctl -u nos-app@whoami.service -n 2000 --no-pager -o short-iso" {
		t.Fatalf("an app's journal, lines capped: %s", got)
	}
	for _, bad := range []string{"sshd", "systemd-logind", "nos-app@../x", "smbd -f", ""} {
		*ran = nil
		if rec := post(t, handleJournal, map[string]any{"unit": bad}); rec.Code != http.StatusBadRequest || len(*ran) != 0 {
			t.Errorf("%q: %d, ran %v", bad, rec.Code, *ran)
		}
	}
}

// Restarting a service: an allowed one only, never nosd or the agent itself
// (pre-v1 #28).
func TestServiceRestart(t *testing.T) {
	ran := fakeServiceCmd(t, "")
	if rec := post(t, handleServiceRestart, map[string]any{"unit": "caddy"}); rec.Code != http.StatusOK {
		t.Fatalf("restart caddy: %d %s", rec.Code, rec.Body.String())
	}
	if got := strings.Join(*ran, ";"); got != "systemctl restart caddy.service" {
		t.Fatalf("ran: %s", got)
	}
	for _, bad := range []string{"nosd", "nos-agent", "sshd", "nos-app@x", ""} {
		*ran = nil
		if rec := post(t, handleServiceRestart, map[string]any{"unit": bad}); rec.Code != http.StatusBadRequest || len(*ran) != 0 {
			t.Errorf("%q: %d, ran %v", bad, rec.Code, *ran)
		}
	}
}
