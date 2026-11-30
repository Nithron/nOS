package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func (e loginEnv) callToken(method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	e.r.ServeHTTP(res, req)
	return res
}

func createToken(t *testing.T, e loginEnv, body string) (string, string) {
	t.Helper()
	admin, csrf := e.signIn(t)
	res := e.call(http.MethodPost, "/api/v1/tokens", body, admin, csrf)
	if res.Code != http.StatusCreated {
		t.Fatalf("create token: %d %s", res.Code, res.Body.String())
	}
	var out struct {
		Token struct{ ID string } `json:"token"`
		Value string              `json:"value"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil || out.Value == "" {
		t.Fatalf("create token: %s", res.Body.String())
	}
	return out.Token.ID, out.Value
}

// F-3's "done when": a token with shares:read lists shares and gets 403 on
// anything else; revoked, it gets 401.
func TestAPITokenScopes(t *testing.T) {
	e := newLoginEnv(t, false)
	id, tok := createToken(t, e, `{"name":"nAI","scopes":["shares:read"]}`)

	if res := e.callToken(http.MethodGet, "/api/v1/shares", "", tok); res.Code != http.StatusOK {
		t.Fatalf("list shares: %d %s", res.Code, res.Body.String())
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/shares"},
		{http.MethodGet, "/api/v1/pools"},
		{http.MethodGet, "/api/v1/apps/installed"},
		{http.MethodGet, "/api/v1/users"},
		{http.MethodGet, "/api/v1/tokens"},
		{http.MethodPost, "/api/v1/tokens"},
		{http.MethodGet, "/api/v1/auth/me"},
		{http.MethodGet, "/api/v1/net/status"},
		{http.MethodPost, "/api/v1/updates/apply"},
		{http.MethodGet, "/api/v1/no-such-route"},
	} {
		if res := e.callToken(c.method, c.path, `{}`, tok); res.Code != http.StatusForbidden {
			t.Errorf("%s %s with shares:read: %d", c.method, c.path, res.Code)
		}
	}
	// The decoded path looked like a share's (or a pool's snapshots) while chi
	// routes the raw one.
	_, snapTok := createToken(t, e, `{"name":"snap","scopes":["snapshots:read"]}`)
	if res := e.callToken(http.MethodGet, "/api/v1/pools/a%2fsnapshots", "", snapTok); !strings.Contains(res.Body.String(), "token.path") {
		t.Errorf("an encoded slash reached a handler: %d %s", res.Code, res.Body.String())
	}
	if res := e.callToken(http.MethodGet, "/api/v1/shares", "", tok+"x"); res.Code != http.StatusUnauthorized {
		t.Errorf("a wrong token: %d", res.Code)
	}

	admin, csrf := e.signIn(t)
	if res := e.call(http.MethodGet, "/api/v1/tokens", "", admin, csrf); res.Code != http.StatusOK || strings.Contains(res.Body.String(), tok) || strings.Contains(res.Body.String(), `"hash"`) {
		t.Errorf("list tokens: %d %s", res.Code, res.Body.String())
	}
	if res := e.call(http.MethodDelete, "/api/v1/tokens/"+id, "", admin, csrf); res.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", res.Code)
	}
	if res := e.callToken(http.MethodGet, "/api/v1/shares", "", tok); res.Code != http.StatusUnauthorized {
		t.Errorf("a revoked token: %d", res.Code)
	}
}

// A write scope needs no CSRF token (none can be sent with a bearer token).
func TestAPITokenWriteNeedsNoCSRF(t *testing.T) {
	e := newLoginEnv(t, false)
	_, tok := createToken(t, e, `{"name":"script","scopes":["shares:write"]}`)
	res := e.callToken(http.MethodPost, "/api/v1/shares", `{}`, tok)
	if res.Code == http.StatusUnauthorized || res.Code == http.StatusForbidden {
		t.Fatalf("shares:write was refused: %d %s", res.Code, res.Body.String())
	}
}

// Only an administrator with a session makes tokens.
func TestOnlyAdminsMakeTokens(t *testing.T) {
	e := newLoginEnv(t, false)
	admin, csrf := e.signIn(t)
	if res := e.call(http.MethodPost, "/api/v1/users", `{"username":"bob","password":"Bob-Secret-1"}`, admin, csrf); res.Code != http.StatusCreated {
		t.Fatalf("create bob: %d", res.Code)
	}
	bob, bobCSRF := e.signInAs(t, "bob", "Bob-Secret-1")
	if res := e.call(http.MethodPost, "/api/v1/tokens", `{"name":"x","scopes":["shares:read"]}`, bob, bobCSRF); res.Code != http.StatusForbidden {
		t.Errorf("a user made a token: %d", res.Code)
	}
	if res := e.call(http.MethodPost, "/api/v1/tokens", `{"name":"x","scopes":["users:write"]}`, admin, csrf); res.Code != http.StatusBadRequest {
		t.Errorf("an unknown scope: %d", res.Code)
	}
}

// Every route has a token rule, and the areas that can lock you out or take
// over the box are never open to one.
func TestTokenScopeOfEveryRoute(t *testing.T) {
	e := newLoginEnv(t, false)
	never := []string{"/api/v1/auth", "/api/v1/users", "/api/v1/groups", "/api/v1/tokens", "/api/v1/setup", "/api/v1/net", "/api/v1/network", "/api/v1/updates", "/api/v1/recovery", "/api/v1/support", "/api/v1/sync", "/api/v1/system/hostname", "/api/v1/system/ntp", "/api/v1/system/timezone", "/api/v1/system/export", "/api/v1/system/import", "/api/v1/audit", "/api/v1/telemetry", "/api/v1/settings", "/api/v1/policy", "/dav"}
	open := 0
	_ = chi.Walk(e.r.(*chi.Mux), func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		path = strings.ReplaceAll(path, "/*/", "/")
		scope := tokenScopeFor(method, path)
		for _, p := range never {
			if (path == p || strings.HasPrefix(path, p+"/")) && scope != "" {
				t.Errorf("%s %s is open to tokens with %s", method, path, scope)
			}
		}
		if scope != "" {
			open++
		}
		return nil
	})
	if open < 40 {
		t.Errorf("only %d routes are open to tokens", open)
	}
	if got := tokenScopeFor(http.MethodPost, "/api/v1/pools/{id}/snapshots"); got != "snapshots:write" {
		t.Errorf("pool snapshots: %q", got)
	}
}
