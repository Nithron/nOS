package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	nosync "nos/backend/nosd/pkg/sync"
)

// A share with sync turned off isn't offered to sync clients and its sync
// endpoints answer "not found"; other shares are unaffected.
func TestShareSyncSwitch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NOS_SHARES_PATH", filepath.Join(dir, "shares.json"))
	t.Setenv("NOS_ETC_DIR", dir)
	e := newLoginEnv(t, false)
	admin, csrf := e.signIn(t)
	for _, body := range []string{
		`{"name":"docs","owners":["group:users"]}`,
		`{"name":"media","owners":["group:users"],"sync":{"enabled":false}}`,
		`{"name":"archive","readers":["group:users"]}`,
	} {
		if res := e.call(http.MethodPost, "/api/v1/shares", body, admin, csrf); res.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", body, res.Code, res.Body.String())
		}
	}
	res := e.call(http.MethodPost, "/api/v1/sync/devices/register", `{"device_name":"laptop","device_type":"linux"}`, admin, csrf)
	var reg struct {
		DeviceToken string `json:"device_token"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &reg); err != nil || reg.DeviceToken == "" {
		t.Fatalf("register: %d %s", res.Code, res.Body.String())
	}
	device := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+reg.DeviceToken)
		rr := httptest.NewRecorder()
		e.r.ServeHTTP(rr, req)
		return rr
	}
	list := device("/api/v1/sync/shares").Body.String()
	if !strings.Contains(list, `"docs"`) || !strings.Contains(list, `"archive"`) || strings.Contains(list, `"media"`) {
		t.Fatalf("sync shares: %s", list)
	}
	// Where a share is on nOS stays on nOS (pre-v1 #92: devices got the
	// absolute path).
	if strings.Contains(list, "share_path") || strings.Contains(list, "/srv/shares") {
		t.Fatalf("sync shares: %s", list)
	}
	// Each share carries what the clients leave alone and the largest file
	// that syncs (pre-v1 #81: the clients never got either).
	var synced struct {
		Shares []struct {
			Name            string   `json:"share_name"`
			ExcludePatterns []string `json:"exclude_patterns"`
			MaxSyncSize     int64    `json:"max_sync_size"`
			ReadOnly        bool     `json:"read_only"`
		}
	}
	if err := json.Unmarshal([]byte(list), &synced); err != nil || len(synced.Shares) != 2 {
		t.Fatalf("sync shares: %s", list)
	}
	for _, sh := range synced.Shares {
		if !slices.Contains(sh.ExcludePatterns, ".git") || sh.MaxSyncSize != nosync.MaxFileSize {
			t.Fatalf("the share's patterns and size limit: %s", list)
		}
		// A share the user may only read says so, and the clients don't
		// send changes to it (pre-v1 #85).
		if sh.ReadOnly != (sh.Name == "archive") {
			t.Errorf("%s: read_only %v", sh.Name, sh.ReadOnly)
		}
	}
	var shares []struct {
		ID, Name string
		Sync     struct{ Enabled bool }
	}
	if err := json.Unmarshal(e.call(http.MethodGet, "/api/v1/shares", "", admin, "").Body.Bytes(), &shares); err != nil {
		t.Fatal(err)
	}
	for _, sh := range shares {
		if sh.Sync.Enabled != (sh.Name != "media") {
			t.Errorf("%s: sync.enabled=%v", sh.Name, sh.Sync.Enabled)
		}
		code := device("/api/v1/sync/state/" + sh.ID).Code
		if sh.Name == "media" && code != http.StatusNotFound {
			t.Errorf("media's sync state: %d", code)
		}
		if sh.Name == "docs" && code != http.StatusOK {
			t.Errorf("docs's sync state: %d", code)
		}
	}
}
