package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Revoking sessions changes state, so it needs the CSRF token like every
// other signed-in POST (pre-v1 #38: another site could make a signed-in
// browser sign out all its sessions).
func TestSessionsRevokeNeedsCSRF(t *testing.T) {
	e := newLoginEnv(t, false)
	b, _ := json.Marshal(map[string]string{"username": "alice", "password": "Correct-Horse-9"})
	login := httptest.NewRecorder()
	e.r.ServeHTTP(login, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(b)))
	if login.Code != http.StatusOK {
		t.Fatalf("login: %d", login.Code)
	}
	cookies := login.Result().Cookies()
	var csrf string
	for _, c := range cookies {
		if c.Name == cookieCSRF {
			csrf = c.Value
		}
	}
	revoke := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sessions/revoke", bytes.NewReader([]byte(`{"scope":"all"}`)))
		for _, c := range cookies {
			req.AddCookie(c)
		}
		if token != "" {
			req.Header.Set("X-CSRF-Token", token)
		}
		res := httptest.NewRecorder()
		e.r.ServeHTTP(res, req)
		return res
	}
	// A CSRF failure is 403: the session is fine, so 401 would only make
	// the web refresh and retry it (pre-v1 #39).
	if res := revoke(""); res.Code != http.StatusForbidden || !bytes.Contains(res.Body.Bytes(), []byte("auth.csrf")) {
		t.Fatalf("without the token: %d %s", res.Code, res.Body.String())
	}
	if res := revoke("not-the-token"); res.Code != http.StatusForbidden || !bytes.Contains(res.Body.Bytes(), []byte("auth.csrf.invalid")) {
		t.Fatalf("with a wrong token: %d", res.Code)
	}
	if res := revoke(csrf); res.Code != http.StatusOK {
		t.Fatalf("with the token: %d %s", res.Code, res.Body.String())
	}
}
