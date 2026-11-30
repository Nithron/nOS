package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// F-9's "done when", in the router: export, take the settings away, import,
// export again: the same users, groups and shares.
func TestExportImportRoundTrip(t *testing.T) {
	e := newLoginEnv(t, false)
	admin, csrf := e.signIn(t)
	must := func(method, path, body string, want int) []byte {
		t.Helper()
		res := e.call(method, path, body, admin, csrf)
		if res.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, res.Code, res.Body.String())
		}
		return res.Body.Bytes()
	}
	must(http.MethodPost, "/api/v1/users", `{"username":"bob","password":"Bob-Secret-1"}`, http.StatusCreated)
	must(http.MethodPost, "/api/v1/groups", `{"name":"family","description":"Us","members":["alice","bob"]}`, http.StatusCreated)
	must(http.MethodPost, "/api/v1/shares", `{"name":"photos","description":"Pictures","owners":["group:family"],"readers":["user:bob"],"smb":{"enabled":true}}`, http.StatusCreated)

	var first configFile
	if err := json.Unmarshal(must(http.MethodGet, "/api/v1/system/export", "", http.StatusOK), &first); err != nil {
		t.Fatal(err)
	}
	if first.Format != configFormat || len(first.Users) != 2 || len(first.Groups) != 1 || len(first.Shares) != 1 {
		t.Fatalf("export: %+v", first)
	}
	raw, _ := json.Marshal(first)
	for _, secret := range []string{"Bob-Secret-1", "password_hash", "totp"} {
		if json.Valid(raw) && containsFold(string(raw), secret) {
			t.Fatalf("the export holds %q", secret)
		}
	}

	// A new machine: the share, the group and bob gone.
	must(http.MethodDelete, "/api/v1/shares/photos", "", http.StatusNoContent)
	must(http.MethodDelete, "/api/v1/groups/family", "", http.StatusNoContent)
	var users []struct{ ID, Username string }
	_ = json.Unmarshal(must(http.MethodGet, "/api/v1/users", "", http.StatusOK), &users)
	for _, u := range users {
		if u.Username == "bob" {
			must(http.MethodDelete, "/api/v1/users/"+u.ID, "", http.StatusNoContent)
		}
	}

	// A dry run changes nothing.
	var dry struct {
		DryRun bool `json:"dry_run"`
		Items  []importItem
	}
	_ = json.Unmarshal(must(http.MethodPost, "/api/v1/system/import?dry_run=1", string(raw), http.StatusOK), &dry)
	if !dry.DryRun || len(dry.Items) < 4 {
		t.Fatalf("dry run: %+v", dry)
	}
	must(http.MethodGet, "/api/v1/shares/photos", "", http.StatusNotFound)

	var res struct {
		Items  []importItem
		Failed int
	}
	_ = json.Unmarshal(must(http.MethodPost, "/api/v1/system/import", string(raw), http.StatusOK), &res)
	pw := ""
	for _, it := range res.Items {
		if it.Section == "users" && it.Name == "bob" && it.Result == "created" {
			pw = it.Password
		}
		if (it.Section == "users" || it.Section == "groups" || it.Section == "shares") && it.Result == "failed" {
			t.Errorf("import: %+v", it)
		}
	}
	if pw == "" {
		t.Fatalf("bob wasn't made with a password: %+v", res.Items)
	}
	e.signInAs(t, "bob", pw) // the one-time password works

	var second configFile
	_ = json.Unmarshal(must(http.MethodGet, "/api/v1/system/export", "", http.StatusOK), &second)
	if !reflect.DeepEqual(first.Users, second.Users) {
		t.Errorf("users: %+v != %+v", first.Users, second.Users)
	}
	if !sameJSON(t, first.Groups, second.Groups, "created_at", "updated_at") || !sameJSON(t, first.Shares, second.Shares) {
		t.Errorf("groups or shares differ:\n%s\n%s", first.Shares, second.Shares)
	}

	// The audit log says what each import did, and which was the dry run.
	var dryDetail, importDetail string
	for _, entry := range auditEntries(t, e) {
		if entry.Action != "POST /api/v1/system/import" {
			continue
		}
		if strings.HasPrefix(entry.Detail, "dry run: ") {
			dryDetail = entry.Detail
		} else {
			importDetail = entry.Detail
		}
	}
	if !strings.Contains(dryDetail, "created ") || !strings.HasPrefix(importDetail, "created ") || !strings.HasSuffix(importDetail, ", failed 0") {
		t.Errorf("the import's audit entries: %q, %q", dryDetail, importDetail)
	}

	// Not a settings file; not for a user.
	must(http.MethodPost, "/api/v1/system/import", `{"format":"something"}`, http.StatusBadRequest)
	bob, bobCSRF := e.signInAs(t, "bob", pw)
	if res := e.call(http.MethodGet, "/api/v1/system/export", "", bob, bobCSRF); res.Code != http.StatusForbidden {
		t.Errorf("a user exported: %d", res.Code)
	}
}

func containsFold(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if equalFold(s[i:i+len(sub)], sub) {
			return true
		}
	}
	return false
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i]|0x20, b[i]|0x20
		if x != y {
			return false
		}
	}
	return true
}

// sameJSON compares two lists of objects, without the keys named.
func sameJSON(t *testing.T, a, b []json.RawMessage, skip ...string) bool {
	t.Helper()
	norm := func(list []json.RawMessage) []map[string]any {
		out := []map[string]any{}
		for _, r := range list {
			var m map[string]any
			_ = json.Unmarshal(r, &m)
			for _, k := range skip {
				delete(m, k)
			}
			out = append(out, m)
		}
		return out
	}
	return reflect.DeepEqual(norm(a), norm(b))
}
