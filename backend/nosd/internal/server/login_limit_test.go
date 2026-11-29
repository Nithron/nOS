package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nos/backend/nosd/internal/config"
)

// loginFrom signs in through Caddy as nOS ships it: the TCP peer is the
// loopback address and Caddy puts the client's address in X-Forwarded-For.
func (e loginEnv) loginFrom(t *testing.T, client, user, password string) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"username": user, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(b))
	req.RemoteAddr = "127.0.0.1:41000"
	req.Header.Set("X-Forwarded-For", client)
	res := httptest.NewRecorder()
	e.r.ServeHTTP(res, req)
	return res
}

func limitedLoginEnv(t *testing.T) loginEnv {
	t.Helper()
	e := newLoginEnv(t, false)
	t.Setenv("NOS_RATE_LOGIN_PER_15M", "5")
	e.r = NewRouter(config.FromEnv())
	return e
}

// Wrong passwords from one client must not lock out another: behind Caddy
// every request came from 127.0.0.1, so five bad attempts from anyone
// locked everyone out for 15 minutes.
func TestLoginLimitIsPerClient(t *testing.T) {
	e := limitedLoginEnv(t)
	for i := 0; i < 6; i++ {
		e.loginFrom(t, "203.0.113.7", "alice", "wrong")
	}
	if res := e.loginFrom(t, "203.0.113.7", "alice", "wrong"); res.Code != http.StatusTooManyRequests {
		t.Fatalf("the attacking client isn't limited: %d", res.Code)
	}
	if res := e.loginFrom(t, "198.51.100.20", "alice", "Correct-Horse-9"); res.Code != http.StatusOK {
		t.Fatalf("another client was locked out: %d %s", res.Code, res.Body)
	}
}

// Successful sign-ins don't use up attempts.
func TestLoginLimitCountsOnlyFailures(t *testing.T) {
	e := limitedLoginEnv(t)
	for i := 0; i < 8; i++ {
		if res := e.loginFrom(t, "198.51.100.20", "alice", "Correct-Horse-9"); res.Code != http.StatusOK {
			t.Fatalf("sign-in %d: %d", i+1, res.Code)
		}
	}
	// A success also clears the client's failures for that user.
	for i := 0; i < 4; i++ {
		e.loginFrom(t, "198.51.100.20", "alice", "wrong")
	}
	e.loginFrom(t, "198.51.100.20", "alice", "Correct-Horse-9")
	for i := 0; i < 4; i++ {
		if res := e.loginFrom(t, "198.51.100.20", "alice", "wrong"); res.Code == http.StatusTooManyRequests {
			t.Fatalf("failure %d after a success was limited", i+1)
		}
	}
}

// The 429 answer is JSON with the wait, in the body and in Retry-After.
func TestLoginLimitAnswer(t *testing.T) {
	e := limitedLoginEnv(t)
	var res *httptest.ResponseRecorder
	for i := 0; i < 7; i++ {
		res = e.loginFrom(t, "203.0.113.7", "alice", "wrong")
	}
	if res.Code != http.StatusTooManyRequests || res.Header().Get("Retry-After") == "" {
		t.Fatalf("status %d, Retry-After %q", res.Code, res.Header().Get("Retry-After"))
	}
	var body struct {
		Error struct {
			Code          string `json:"code"`
			RetryAfterSec int    `json:"retryAfterSec"`
		} `json:"error"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || body.Error.Code != "rate.limited" || body.Error.RetryAfterSec <= 0 {
		t.Fatalf("body %s (%v)", res.Body, err)
	}
}

// A client that isn't the local proxy can't choose its own address.
func TestClientIPTrustsOnlyTheLocalProxy(t *testing.T) {
	cfg := config.Defaults()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.0.2.50:5000"
	req.Header.Set("X-Forwarded-For", "10.9.9.9")
	if got := clientIP(req, cfg); got != "192.0.2.50" {
		t.Fatalf("a remote client chose its address: %s", got)
	}
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("X-Forwarded-For", "10.9.9.9, 203.0.113.7")
	if got := clientIP(req, cfg); got != "203.0.113.7" {
		t.Fatalf("behind the local proxy: %s, want the address it added", got)
	}
	req.Header.Del("X-Forwarded-For")
	if got := clientIP(req, cfg); got != "127.0.0.1" {
		t.Fatalf("a local request: %s", got)
	}
}

// A session records the client's address range, not the proxy's.
func TestSessionRecordsTheClientAddress(t *testing.T) {
	e := limitedLoginEnv(t)
	res := e.loginFrom(t, "198.51.100.20", "alice", "Correct-Horse-9")
	if res.Code != http.StatusOK {
		t.Fatalf("sign-in: %d", res.Code)
	}
	cookies := res.Result().Cookies()
	list := e.call(http.MethodGet, "/api/v1/auth/sessions", "", cookies, "")
	if !strings.Contains(list.Body.String(), `"198.51.100.0"`) {
		t.Fatalf("sessions: %s", list.Body)
	}
}
