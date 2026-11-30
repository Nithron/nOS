package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/internal/audit"
)

func auditEntries(t *testing.T, e loginEnv) []audit.Entry {
	t.Helper()
	l := audit.New(filepath.Join(filepath.Dir(os.Getenv("NOS_SESSIONS_PATH")), "audit"))
	got, err := l.Find(audit.Query{})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// F-7's "done when": every changing route writes an audit entry, with the
// route it was (here as a user the routes refuse, so nothing is changed).
func TestEveryChangingRouteIsAudited(t *testing.T) {
	e := newLoginEnv(t, false)
	admin, csrf := e.signIn(t)
	if res := e.call(http.MethodPost, "/api/v1/users", `{"username":"bob","password":"Bob-Secret-1"}`, admin, csrf); res.Code != http.StatusCreated {
		t.Fatalf("create bob: %d", res.Code)
	}
	type route struct{ method, path string }
	var routes []route
	seen := map[string]bool{}
	_ = chi.Walk(e.r.(*chi.Mux), func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		path = normalRoute(path)
		if !isChange(method) || !strings.HasPrefix(path, "/api/v1/") || path == "/api/v1/auth/refresh" || seen[method+path] {
			return nil
		}
		seen[method+path] = true
		routes = append(routes, route{method, path})
		return nil
	})
	if len(routes) < 50 {
		t.Fatalf("walked only %d changing routes", len(routes))
	}
	var missing []string
	for _, rt := range routes {
		// Afresh each time: some of these (sign-out, revoking sessions) end it.
		bob, bobCSRF := e.signInAs(t, "bob", "Bob-Secret-1")
		before := len(auditEntries(t, e))
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		e.callCtx(ctx, rt.method, routeParam.ReplaceAllString(rt.path, "x"), `{}`, bob, bobCSRF)
		cancel()
		got := auditEntries(t, e)
		want := rt.method + " " + rt.path
		if rt.path == "/api/v1/auth/login" {
			want = "auth.login"
		}
		if len(got) != before+1 || got[0].Action != want {
			last := ""
			if len(got) > 0 {
				last = got[0].Action
			}
			missing = append(missing, want+" (last: "+last+")")
		}
	}
	for _, m := range missing {
		t.Errorf("not audited: %s", m)
	}
}

func TestSignInsAreAuditedWithTheNameTried(t *testing.T) {
	e := newLoginEnv(t, false)
	if res := e.call(http.MethodPost, "/api/v1/auth/login", `{"username":"alice","password":"wrong"}`, nil, ""); res.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d", res.Code)
	}
	admin, csrf := e.signIn(t)
	got := auditEntries(t, e)
	if len(got) < 2 || got[0].Action != "auth.login" || got[0].Outcome != "ok" || got[0].Actor.Username != "alice" ||
		got[1].Outcome != "failed" || got[1].Actor.Username != "alice" || got[1].Actor.IP == "" {
		t.Fatalf("sign-ins: %+v", got)
	}

	// A change by an API token says which token.
	_, tok := createToken(t, e, `{"name":"nAI","scopes":["shares:write"]}`)
	e.callToken(http.MethodPost, "/api/v1/shares", `{}`, tok)
	got = auditEntries(t, e)
	if !strings.HasPrefix(got[0].Actor.Via, "token:") || got[0].Action != "POST /api/v1/shares" || got[0].Actor.Username != "alice" {
		t.Fatalf("token change: %+v", got[0])
	}

	// Only an administrator with a session reads it; the chain holds.
	res := e.call(http.MethodGet, "/api/v1/audit/verify", "", admin, csrf)
	var v struct {
		OK      bool
		Entries int
	}
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &v) != nil || !v.OK || v.Entries < 4 {
		t.Fatalf("verify: %d %s", res.Code, res.Body.String())
	}
	if res := e.callToken(http.MethodGet, "/api/v1/audit", "", tok); res.Code != http.StatusForbidden {
		t.Errorf("a token read the audit log: %d", res.Code)
	}
	if res := e.call(http.MethodGet, "/api/v1/audit/export?format=csv", "", admin, csrf); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "auth.login") {
		t.Errorf("export: %d", res.Code)
	}
}

func TestCSVCellsAreNotFormulas(t *testing.T) {
	if csvSafe("=cmd()") != "'=cmd()" || csvSafe("ok") != "ok" {
		t.Fatal("formula not escaped")
	}
}
