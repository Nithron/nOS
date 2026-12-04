package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/internal/version"
	"nos/backend/nosd/pkg/httpx"
)

// configFormat names the export file (decision D-12).
const (
	configFormat  = "nos-config"
	configVersion = 1
)

type exportUser struct {
	Username string   `json:"username"`
	Roles    []string `json:"roles"`
}

type exportApp struct {
	ID      string         `json:"id"`
	Version string         `json:"version,omitempty"`
	Params  map[string]any `json:"params,omitempty"`
}

// configFile is the export: each section in its own API's shape, minus
// what is secret or belongs to the old machine.
type configFile struct {
	Format     string            `json:"format"`
	Version    int               `json:"version"`
	NosVersion string            `json:"nos_version"`
	ExportedAt time.Time         `json:"exported_at"`
	Users      []exportUser      `json:"users"`
	Groups     []json.RawMessage `json:"groups"`
	Shares     []json.RawMessage `json:"shares"`
	Schedules  json.RawMessage   `json:"schedules,omitempty"`
	Hostname   json.RawMessage   `json:"hostname,omitempty"`
	Timezone   json.RawMessage   `json:"timezone,omitempty"`
	NTP        json.RawMessage   `json:"ntp,omitempty"`
	Policy     json.RawMessage   `json:"policy,omitempty"`
	Appearance json.RawMessage   `json:"appearance,omitempty"`
	Apps       []exportApp       `json:"apps"`
}

// internal sends method path body through the router as the admin making r
// (their cookies and CSRF token): the API's own checks, side effects and
// audit entries apply.
func (d *routeDeps) internal(r *http.Request, method, path string, body any) (int, []byte) {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	// The import's own routing context must not leak in: chi reuses one it
	// finds, so the inner request starts without it.
	ctx := context.WithValue(r.Context(), chi.RouteCtxKey, (*chi.Context)(nil))
	req := httptest.NewRequest(method, path, rd).WithContext(ctx)
	req.RemoteAddr = r.RemoteAddr
	for _, h := range []string{"Cookie", "X-CSRF-Token", "Authorization", "User-Agent"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func ok(code int) bool { return code >= 200 && code < 300 }

// handleConfigExport answers GET /api/v1/system/export.
func (d *routeDeps) handleConfigExport(w http.ResponseWriter, r *http.Request) {
	f := configFile{Format: configFormat, Version: configVersion, NosVersion: version.Version, ExportedAt: time.Now().UTC(),
		Users: []exportUser{}, Groups: []json.RawMessage{}, Shares: []json.RawMessage{}, Apps: []exportApp{}}
	get := func(path string) (json.RawMessage, error) {
		code, b := d.internal(r, http.MethodGet, path, nil)
		if !ok(code) {
			return nil, fmt.Errorf("%s: HTTP %d", path, code)
		}
		return b, nil
	}
	var problems []string
	note := func(err error) {
		if err != nil {
			problems = append(problems, err.Error())
		}
	}
	if b, err := get("/api/v1/users"); err == nil {
		var users []exportUser
		note(json.Unmarshal(b, &users))
		f.Users = append(f.Users, users...)
	} else {
		note(err)
	}
	if b, err := get("/api/v1/groups"); err == nil {
		note(json.Unmarshal(b, &f.Groups))
	} else {
		note(err)
	}
	if b, err := get("/api/v1/shares"); err == nil {
		var list []map[string]json.RawMessage
		note(json.Unmarshal(b, &list))
		for _, sh := range list {
			// Made again on the new machine.
			for _, k := range []string{"id", "path", "created_at", "updated_at", "sync_disabled"} {
				delete(sh, k)
			}
			raw, _ := json.Marshal(sh)
			f.Shares = append(f.Shares, raw)
		}
	} else {
		note(err)
	}
	for path, dst := range map[string]*json.RawMessage{
		"/api/v1/schedules": &f.Schedules, "/api/v1/system/hostname": &f.Hostname, "/api/v1/system/timezone": &f.Timezone,
		"/api/v1/system/ntp": &f.NTP, "/api/v1/policy": &f.Policy, "/api/v1/settings/appearance": &f.Appearance,
	} {
		if b, err := get(path); err == nil {
			*dst = b
		} else {
			note(err)
		}
	}
	if b, err := get("/api/v1/apps/installed"); err == nil {
		var list struct{ Items []exportApp }
		note(json.Unmarshal(b, &list))
		f.Apps = append(f.Apps, list.Items...)
	} else {
		note(err)
	}
	if len(problems) > 0 {
		w.Header().Set("X-Nos-Export-Incomplete", fmt.Sprint(len(problems)))
	}
	sortByName(&f)
	w.Header().Set("Content-Disposition", `attachment; filename="nos-config-`+time.Now().UTC().Format("20060102-150405")+`.json"`)
	writeJSON(w, f)
}

// sortByName puts each list in name order, so two exports of the same
// settings are the same file whatever order the APIs list them in.
func sortByName(f *configFile) {
	sort.SliceStable(f.Users, func(i, j int) bool { return f.Users[i].Username < f.Users[j].Username })
	sort.SliceStable(f.Apps, func(i, j int) bool { return f.Apps[i].ID < f.Apps[j].ID })
	f.Groups = byName(f.Groups)
	f.Shares = byName(f.Shares)
}

// byName returns the records in order of their "name" field.
func byName(list []json.RawMessage) []json.RawMessage {
	type named struct {
		name string
		raw  json.RawMessage
	}
	records := make([]named, 0, len(list))
	for _, raw := range list {
		var n struct{ Name string }
		_ = json.Unmarshal(raw, &n) // a record without a name sorts first
		records = append(records, named{n.Name, raw})
	}
	sort.SliceStable(records, func(i, j int) bool { return records[i].name < records[j].name })
	sorted := make([]json.RawMessage, 0, len(records))
	for _, rec := range records {
		sorted = append(sorted, rec.raw)
	}
	return sorted
}

// importItem is what happened to one thing in the file.
type importItem struct {
	Section string `json:"section"`
	Name    string `json:"name"`
	// Result: created, updated, unchanged (dry run: would be) or failed.
	Result string `json:"result"`
	Detail string `json:"detail,omitempty"`
	// Password: a new user's, shown this once.
	Password string `json:"password,omitempty"`
}

// importResult is what an import did (or, a dry run, would do), item by item.
type importResult struct {
	DryRun bool         `json:"dry_run"`
	Items  []importItem `json:"items"`
	Failed int          `json:"failed"`
}

func randomPassword() string {
	b := make([]byte, 15)
	_, _ = rand.Read(b)
	// Letters, digits, and the mix the password rules ask for.
	return "Nos-" + base64.RawURLEncoding.EncodeToString(b) + "9a"
}

// apiProblem is the message of an API error answer.
func apiProblem(b []byte) string {
	var e struct {
		Error struct{ Message string } `json:"error"`
	}
	if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	if len(b) > 200 {
		b = b[:200]
	}
	return string(bytes.TrimSpace(b))
}

// handleConfigImport answers POST /api/v1/system/import[?dry_run=1].
func (d *routeDeps) handleConfigImport(w http.ResponseWriter, r *http.Request) {
	var f configFile
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&f); err != nil {
		httpx.WriteTypedError(w, http.StatusBadRequest, "import.invalid", "Not a nOS settings file", 0)
		return
	}
	if f.Format != configFormat || f.Version < 1 || f.Version > configVersion {
		httpx.WriteTypedError(w, http.StatusBadRequest, "import.invalid", fmt.Sprintf("Not a nOS settings file this version reads (format %q, version %d)", f.Format, f.Version), 0)
		return
	}
	dry := r.URL.Query().Get("dry_run") == "1"
	items := []importItem{}
	add := func(section, name, result, detail string) {
		items = append(items, importItem{Section: section, Name: name, Result: result, Detail: detail})
	}
	// do runs one call unless this is a dry run.
	do := func(section, name, result, method, path string, body any) {
		if dry {
			add(section, name, result, "")
			return
		}
		code, b := d.internal(r, method, path, body)
		if ok(code) {
			add(section, name, result, "")
		} else {
			add(section, name, "failed", apiProblem(b))
		}
	}
	exists := func(path string) bool {
		code, _ := d.internal(r, http.MethodGet, path, nil)
		return ok(code)
	}

	// Users first: groups and shares name them.
	current := map[string]bool{}
	if code, b := d.internal(r, http.MethodGet, "/api/v1/users", nil); ok(code) {
		var list []exportUser
		_ = json.Unmarshal(b, &list)
		for _, u := range list {
			current[u.Username] = true
		}
	}
	for _, u := range f.Users {
		if current[u.Username] {
			add("users", u.Username, "unchanged", "already here; roles and password kept")
			continue
		}
		if dry {
			add("users", u.Username, "created", "with a new password")
			continue
		}
		pw := randomPassword()
		code, b := d.internal(r, http.MethodPost, "/api/v1/users", CreateUserRequest{Username: u.Username, Password: pw, Roles: u.Roles})
		if ok(code) {
			items = append(items, importItem{Section: "users", Name: u.Username, Result: "created", Password: pw})
		} else {
			add("users", u.Username, "failed", apiProblem(b))
		}
	}
	for _, g := range f.Groups {
		var head struct{ Name string }
		if json.Unmarshal(g, &head) != nil || head.Name == "" {
			add("groups", "?", "failed", "a group without a name")
			continue
		}
		var body map[string]any
		_ = json.Unmarshal(g, &body)
		if exists("/api/v1/groups/" + url.PathEscape(head.Name)) {
			delete(body, "name")
			do("groups", head.Name, "updated", http.MethodPut, "/api/v1/groups/"+url.PathEscape(head.Name), body)
		} else {
			do("groups", head.Name, "created", http.MethodPost, "/api/v1/groups", body)
		}
	}
	for _, sh := range f.Shares {
		var body map[string]any
		if json.Unmarshal(sh, &body) != nil {
			add("shares", "?", "failed", "not a share")
			continue
		}
		name, _ := body["name"].(string)
		if exists("/api/v1/shares/" + url.PathEscape(name)) {
			delete(body, "name")
			do("shares", name, "updated", http.MethodPatch, "/api/v1/shares/"+url.PathEscape(name), body)
		} else {
			do("shares", name, "created", http.MethodPost, "/api/v1/shares", body)
		}
	}
	for _, s := range []struct {
		section, name, method, path string
		body                        json.RawMessage
	}{
		{"schedules", "schedules", http.MethodPost, "/api/v1/schedules", f.Schedules},
		{"system", "hostname", http.MethodPost, "/api/v1/system/hostname", f.Hostname},
		{"system", "time zone", http.MethodPost, "/api/v1/system/timezone", f.Timezone},
		{"system", "time servers", http.MethodPost, "/api/v1/system/ntp", f.NTP},
		{"policy", "policy", http.MethodPut, "/api/v1/policy", f.Policy},
		{"appearance", "appearance", http.MethodPut, "/api/v1/settings/appearance", f.Appearance},
	} {
		if len(s.body) == 0 || string(s.body) == "null" {
			continue
		}
		do(s.section, s.name, "updated", s.method, s.path, s.body)
	}
	installed := map[string]bool{}
	if code, b := d.internal(r, http.MethodGet, "/api/v1/apps/installed", nil); ok(code) {
		var list struct{ Items []exportApp }
		_ = json.Unmarshal(b, &list)
		for _, a := range list.Items {
			installed[a.ID] = true
		}
	}
	for _, a := range f.Apps {
		if installed[a.ID] {
			add("apps", a.ID, "unchanged", "already installed")
			continue
		}
		// Its secrets weren't exported: the install makes new ones.
		do("apps", a.ID, "created", http.MethodPost, "/api/v1/apps/install", a)
	}
	failed := 0
	for _, it := range items {
		if it.Result == "failed" {
			failed++
		}
	}
	// The audit entry says what the import did; each call it replayed has
	// its own entry too.
	auditNoteOf(r).Detail = importSummary(items, dry)
	writeJSON(w, importResult{DryRun: dry, Items: items, Failed: failed})
}

// importSummary counts an import's items by result, for its audit entry:
// "created 3, updated 1, unchanged 2, failed 0", after "dry run: " for a
// preview.
func importSummary(items []importItem, dry bool) string {
	counts := map[string]int{}
	for _, it := range items {
		counts[it.Result]++
	}
	parts := make([]string, 0, 4)
	for _, result := range []string{"created", "updated", "unchanged", "failed"} {
		parts = append(parts, fmt.Sprintf("%s %d", result, counts[result]))
	}
	summary := strings.Join(parts, ", ")
	if dry {
		return "dry run: " + summary
	}
	return summary
}

// registerConfig serves export and import to administrators with a session.
func (d *routeDeps) registerConfig(pr chi.Router) {
	pr.With(d.adminRequired).Get("/api/v1/system/export", d.handleConfigExport)
	pr.With(d.adminRequired).Post("/api/v1/system/import", d.handleConfigImport)
}
