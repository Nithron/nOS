package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

// userMayCall lists the changing routes a signed-in user who isn't an
// administrator may call, and why. Every other POST, PUT, PATCH or DELETE
// under /api/v1 must answer a user 403. Adding a route here is a decision:
// say what limits it to the user's own things.
var userMayCall = map[string]string{
	"POST /api/v1/auth/login":            "signing in",
	"POST /api/v1/auth/logout":           "the user's own session",
	"POST /api/v1/auth/refresh":          "the user's own session",
	"POST /api/v1/auth/sessions/revoke":  "the user's own sessions",
	"POST /api/v1/auth/password":         "the user's own password (current password required)",
	"POST /api/v1/auth/totp/enroll":      "the user's own two-factor sign-in",
	"POST /api/v1/auth/totp/verify":      "the user's own two-factor sign-in",
	"POST /api/v1/auth/verify-totp":      "the user's own two-factor sign-in",
	"POST /api/v1/auth/2fa/enroll":       "the user's own two-factor sign-in",
	"POST /api/v1/auth/2fa/verify":       "the user's own two-factor sign-in",
	"POST /api/v1/auth/2fa/disable":      "the user's own two-factor sign-in",
	"POST /api/v1/auth/2fa/backup-codes": "the user's own two-factor sign-in",
	"POST /api/v1/setup/otp/verify":      "first-boot setup: needs the setup code, not a session",
	"POST /api/v1/setup/first-admin":     "first-boot setup: needs the setup token",
	"POST /api/v1/setup/complete":        "first-boot setup: needs the setup token or an admin",

	"POST /api/v1/monitor/timeseries": "a read: queries metrics (POST for the query body)",

	// NithronSync: every user pairs and syncs their own devices. syncAuth
	// sets the caller from the session or device token (client-sent identity
	// headers are dropped); device handlers act only on the caller's
	// devices, file handlers only on shares the caller can read or write.
	"POST /api/v1/sync/devices/register":                               "the user's own device",
	"POST /api/v1/sync/devices/refresh":                                "the user's own device",
	"PATCH /api/v1/sync/devices/{device_id}":                           "the user's own device",
	"DELETE /api/v1/sync/devices/{device_id}":                          "the user's own device",
	"PUT /api/v1/sync/config":                                          "the user's own device's sync settings",
	"PUT /api/v1/sync/state/{share_id}":                                "the user's own device's sync state, a share they can read",
	"POST /api/v1/sync/files/{share_id}/hash":                          "a share the user can read",
	"POST /api/v1/sync/files/{share_id}/metadata":                      "a share the user can read",
	"POST /api/v1/sync/files/{share_id}/delta":                         "a share the user can write",
	"PUT /api/v1/sync/conflicts/{conflict_id}":                         "conflicts of the user's own devices",
	"POST /api/v1/sync/shared-folders":                                 "a folder the user shares",
	"DELETE /api/v1/sync/shared-folders/{folder_id}":                   "a folder the user owns",
	"POST /api/v1/sync/shared-folders/{folder_id}/members":             "a folder the user owns",
	"PUT /api/v1/sync/shared-folders/{folder_id}/members/{user_id}":    "a folder the user owns",
	"DELETE /api/v1/sync/shared-folders/{folder_id}/members/{user_id}": "a folder the user owns",
	"PUT /api/v1/sync/invites/{invite_id}/accept":                      "the user's own invites",
	"PUT /api/v1/sync/invites/{invite_id}/decline":                     "the user's own invites",
}

// openIssues are changing routes a user can still call, each an open issue
// of docs/dev/pre-v1-plan.md; the fix for that issue removes the line.
var openIssues = map[string]string{
	"POST /api/v1/health/smart/scan": "#13, a SMART scan that does nothing",

	"POST /api/v1/sync/encryption/initialize":                     "#15, the encryption placeholder",
	"POST /api/v1/sync/encryption/unlock":                         "#15, the encryption placeholder",
	"POST /api/v1/sync/encryption/lock":                           "#15, the encryption placeholder",
	"POST /api/v1/sync/encryption/recover":                        "#15, the encryption placeholder",
	"PUT /api/v1/sync/encryption/settings":                        "#15, the encryption placeholder",
	"POST /api/v1/sync/encryption/devices/{device_id}/public-key": "#15, the encryption placeholder",
	"POST /api/v1/sync/encryption/shares/{share_id}/disable":      "#15, the encryption placeholder",
}

// notWalked are routes this test doesn't call as a user, and why.
var notWalked = map[string]string{}

var routeParam = regexp.MustCompile(`\{[^}]*\}`)

// Every changing API route needs an administrator, unless userMayCall says
// otherwise. Found by walking the router, so a new route is covered when it
// is added. (The network API had no admin check at all: any user could add
// a WireGuard peer or open the firewall.)
func TestChangingRoutesNeedAnAdmin(t *testing.T) {
	e := newLoginEnv(t, false)
	admin, csrf := e.signIn(t)
	if res := e.call(http.MethodPost, "/api/v1/users", `{"username":"bob","password":"Bob-Secret-1"}`, admin, csrf); res.Code != http.StatusCreated {
		t.Fatalf("create bob: %d", res.Code)
	}
	bob, bobCSRF := e.signInAs(t, "bob", "Bob-Secret-1")

	type route struct{ method, path string }
	var routes []route
	_ = chi.Walk(e.r.(*chi.Mux), func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		switch method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			return nil
		}
		if strings.HasPrefix(path, "/api/v1/") {
			routes = append(routes, route{method, strings.TrimSuffix(path, "/*")})
		}
		return nil
	})
	if len(routes) < 50 {
		t.Fatalf("walked only %d changing routes", len(routes))
	}

	var open []string
	seen := map[string]bool{}
	for _, rt := range routes {
		key := rt.method + " " + rt.path
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, ok := userMayCall[key]; ok {
			continue
		}
		if _, ok := notWalked[key]; ok {
			continue
		}
		if _, ok := openIssues[key]; ok {
			continue
		}
		path := routeParam.ReplaceAllString(rt.path, "x")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		res := e.callCtx(ctx, rt.method, path, `{}`, bob, bobCSRF)
		cancel()
		if res.Code != http.StatusForbidden {
			open = append(open, key+" -> "+http.StatusText(res.Code))
		}
	}
	sort.Strings(open)
	for _, o := range open {
		t.Errorf("a user may call %s", o)
	}
	for key := range userMayCall {
		if !seen[key] {
			t.Errorf("userMayCall lists %s, which no longer exists", key)
		}
	}
}

// callCtx is call with a deadline, so a handler that waits on something the
// test doesn't run can't hang the walk.
func (e loginEnv) callCtx(ctx context.Context, method, path, body string, cookies []*http.Cookie, csrf string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	e.r.ServeHTTP(res, req)
	return res
}

// The network API is for administrators, reads included (WireGuard peers and
// keys, HTTPS, the firewall); an administrator still gets through.
func TestNetworkAPIIsForAdministrators(t *testing.T) {
	e := newLoginEnv(t, false)
	admin, csrf := e.signIn(t)
	if res := e.call(http.MethodPost, "/api/v1/users", `{"username":"bob","password":"Bob-Secret-1"}`, admin, csrf); res.Code != http.StatusCreated {
		t.Fatalf("create bob: %d", res.Code)
	}
	bob, bobCSRF := e.signInAs(t, "bob", "Bob-Secret-1")
	for _, path := range []string{"/api/v1/net/status", "/api/v1/net/wg/state", "/api/v1/net/https/config", "/api/v1/net/firewall/state"} {
		if res := e.call(http.MethodGet, path, "", bob, bobCSRF); res.Code != http.StatusForbidden {
			t.Errorf("a user read %s: %d", path, res.Code)
		}
	}
	res := e.call(http.MethodPost, "/api/v1/net/wg/peers/add", `{}`, admin, csrf)
	if res.Code == http.StatusForbidden || res.Code == http.StatusUnauthorized {
		t.Errorf("an administrator was refused: %d", res.Code)
	}
}

// App logs can hold anything an app prints: administrators only.
func TestAppLogsAreForAdministrators(t *testing.T) {
	e := newLoginEnv(t, false)
	admin, csrf := e.signIn(t)
	if res := e.call(http.MethodPost, "/api/v1/users", `{"username":"bob","password":"Bob-Secret-1"}`, admin, csrf); res.Code != http.StatusCreated {
		t.Fatalf("create bob: %d", res.Code)
	}
	bob, bobCSRF := e.signInAs(t, "bob", "Bob-Secret-1")
	if res := e.call(http.MethodGet, "/api/v1/apps/whoami/logs", "", bob, bobCSRF); res.Code != http.StatusForbidden {
		t.Fatalf("a user read app logs: %d", res.Code)
	}
}
