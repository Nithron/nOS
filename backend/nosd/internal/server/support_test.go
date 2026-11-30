package server

import (
	"net/http"
	"strings"
	"testing"
)

// Secrets are redacted by key, as JSON, YAML and key=value write them
// (pre-v1 #26: JSON's "password": "x" slipped through).
func TestRedactLine(t *testing.T) {
	for in, want := range map[string]string{
		`{"password": "hunter2", "user": "bob"}`:     `{"password": "REDACTED", "user": "bob"}`,
		`"smtp_password":"s3cret",`:                  `"smtp_password":"REDACTED",`,
		`  "api_token": "nos_at_abc",`:               `  "api_token": "REDACTED",`,
		`"private_key": "-----BEGIN...",`:            `"private_key": "REDACTED",`,
		`password: hunter2`:                          `password: REDACTED`,
		`  client_secret: 'abc def'`:                 `  client_secret: REDACTED`,
		`PSK=abcdef`:                                 `PSK=REDACTED`,
		`token = xyz`:                                `token = REDACTED`,
		`PresharedKey = q+MmYHWxw3BVL5ZnjmQ=`:        `PresharedKey = REDACTED`,
		`"username": "bob", "path": "/srv/shares/a"`: `"username": "bob", "path": "/srv/shares/a"`,
		`nothing secret here`:                        `nothing secret here`,
	} {
		if got := redactLine(in); got != want {
			t.Errorf("redactLine(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

// The bundle holds settings and the audit log: administrators only.
func TestSupportBundleIsForAdmins(t *testing.T) {
	e := newLoginEnv(t, false)
	admin, csrf := e.signIn(t)
	if res := e.call(http.MethodPost, "/api/v1/users", `{"username":"bob","password":"Bob-Secret-1","roles":["user"]}`, admin, csrf); res.Code != http.StatusCreated {
		t.Fatalf("create bob: %d", res.Code)
	}
	bob, bobCSRF := e.signInAs(t, "bob", "Bob-Secret-1")
	if res := e.call(http.MethodGet, "/api/v1/support/bundle", "", bob, bobCSRF); res.Code != http.StatusForbidden {
		t.Fatalf("a user got the support bundle: %d", res.Code)
	}
	if res := e.call(http.MethodGet, "/api/v1/support/bundle", "", admin, csrf); res.Code != http.StatusOK || !strings.Contains(res.Header().Get("Content-Type"), "gzip") {
		t.Fatalf("admin: %d %s", res.Code, res.Header().Get("Content-Type"))
	}
}
