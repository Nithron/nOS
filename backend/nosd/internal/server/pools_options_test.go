package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/internal/config"
)

func TestPoolOptionsGetDefault(t *testing.T) {
	r := NewRouter(config.FromEnv())
	// Without real pools, findPoolMountByID will 404; skip when no pools present
	req := httptest.NewRequest(http.MethodGet, "/api/v1/pools/doesnotexist/options", nil)
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusNotFound && res.Code != http.StatusOK {
		t.Fatalf("unexpected code: %d", res.Code)
	}
}

func TestPoolOptionsPostValidation(t *testing.T) {
	// Skip on windows due to unix socket client
	if runtime.GOOS == "windows" {
		t.Skip("skip on windows")
	}
	// Prepare fake pools.json and fstab interactions by limiting PATH (agent calls may fail but we only assert 422)
	r := NewRouter(config.FromEnv())
	body := map[string]string{"mountOptions": "nodatacow"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pools/x/options", bytes.NewReader(b))
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	// We don't have a pool x, so it may 404 earlier than validation; accept either 404 or 422 depending on environment
	if res.Code != http.StatusNotFound && res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 404 or 422, got %d", res.Code)
	}
}

func TestSavePoolOptionsStore(t *testing.T) {
	cfg := config.Defaults()
	dir := t.TempDir()
	cfg.EtcDir = dir
	if err := updatePoolOptions(cfg, func(st *poolOptionsStore) {
		st.Records = append(st.Records, poolOptionsRecord{Mount: "/mnt/p1", MountOptions: "compress=zstd:3,noatime"})
	}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "nos", "pools.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte("\"/mnt/p1\"")) {
		t.Fatalf("record not written: %s", string(b))
	}
}

func TestValidateMountOptions_AllowsKnown(t *testing.T) {
	cases := []string{
		"compress=zstd",
		"compress=zstd:3",
		"compress=zstd:15,noatime,ssd,discard=async,autodefrag",
		"noatime,nodiratime,discard",
	}
	for _, c := range cases {
		if err := validateMountOptions(c); err != nil {
			t.Fatalf("unexpected error for %s: %v", c, err)
		}
	}
}

func TestValidateMountOptions_RejectsBad(t *testing.T) {
	bad := []string{
		"compress=lzo",
		"compress=zstd:0",
		"compress=zstd:16",
		"nodatacow",
		"unknownopt",
	}
	for _, b := range bad {
		if err := validateMountOptions(b); err == nil {
			t.Fatalf("expected error for %s", b)
		}
	}
}

// postPoolOptions calls the handler for pool id with body, the agent
// replaced by agent (nil: the agent must not be called).
func postPoolOptions(t *testing.T, cfg config.Config, id, body string, agent func(mount, opts string) (poolOptionsReply, error)) *httptest.ResponseRecorder {
	t.Helper()
	old := applyPoolOptions
	applyPoolOptions = func(_ *http.Request, _ config.Config, mount, opts string) (poolOptionsReply, error) {
		if agent == nil {
			t.Fatalf("the agent was asked to apply %q to %s", opts, mount)
		}
		return agent(mount, opts)
	}
	t.Cleanup(func() { applyPoolOptions = old })
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pools/x/options", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	w := httptest.NewRecorder()
	handlePoolOptionsPost(cfg)(w, req)
	return w
}

func TestPoolOptionsPostAppliesThroughTheAgent(t *testing.T) {
	cfg := config.Defaults()
	cfg.EtcDir = t.TempDir()
	var gotMount, gotOpts string
	w := postPoolOptions(t, cfg, "/mnt/pool", `{"mountOptions":"compress=zstd:3,noatime"}`, func(mount, opts string) (poolOptionsReply, error) {
		gotMount, gotOpts = mount, opts
		return poolOptionsReply{Remounted: true, Fstab: "UUID=2222 /mnt/pool btrfs compress=zstd:3,noatime,nofail 0 0"}, nil
	})
	if w.Code != http.StatusOK || gotMount != "/mnt/pool" || gotOpts != "compress=zstd:3,noatime" {
		t.Fatalf("status %d, agent got %q %q: %s", w.Code, gotMount, gotOpts, w.Body)
	}
	var resp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["rebootRequired"] != false {
		t.Fatalf("remounted, but rebootRequired: %v", resp)
	}
	st, _ := loadPoolOptions(cfg)
	if len(st.Records) != 1 || st.Records[0].MountOptions != "compress=zstd:3,noatime" {
		t.Fatalf("recorded %+v", st.Records)
	}
}

func TestPoolOptionsPostNotRemounted(t *testing.T) {
	cfg := config.Defaults()
	cfg.EtcDir = t.TempDir()
	w := postPoolOptions(t, cfg, "/mnt/pool", `{"mountOptions":"noatime"}`, func(string, string) (poolOptionsReply, error) {
		return poolOptionsReply{Remounted: false, RemountNote: "remount failed, the options apply at the next mount: busy"}, nil
	})
	var resp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if w.Code != http.StatusOK || resp["rebootRequired"] != true || !strings.Contains(fmt.Sprint(resp["note"]), "next mount") {
		t.Fatalf("status %d: %v", w.Code, resp)
	}
}

func TestPoolOptionsPostAgentFailureChangesNothing(t *testing.T) {
	cfg := config.Defaults()
	cfg.EtcDir = t.TempDir()
	w := postPoolOptions(t, cfg, "/mnt/pool", `{"mountOptions":"noatime"}`, func(string, string) (poolOptionsReply, error) {
		return poolOptionsReply{}, fmt.Errorf("/etc/fstab has no btrfs line for /mnt/pool")
	})
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "no btrfs line") {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if st, _ := loadPoolOptions(cfg); len(st.Records) != 0 {
		t.Fatalf("recorded options the agent didn't apply: %+v", st.Records)
	}
}

func TestPoolOptionsPostRefusesBadOptionsBeforeTheAgent(t *testing.T) {
	cfg := config.Defaults()
	cfg.EtcDir = t.TempDir()
	for _, opts := range []string{"suid", "compress=lzo", "nodatacow", ""} {
		w := postPoolOptions(t, cfg, "/mnt/pool", `{"mountOptions":"`+opts+`"}`, nil)
		if w.Code != http.StatusBadRequest && w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%q: status %d", opts, w.Code)
		}
	}
}

// Regression: the pool device tx and pool destroy used to call the store save
// while already holding the pools.json lock, which deadlocks (flock is per open
// file). updatePoolOptions must work when called from code that isn't holding
// the lock, and repeated calls must not block.
func TestUpdatePoolOptionsDoesNotDeadlock(t *testing.T) {
	cfg := config.Defaults()
	cfg.EtcDir = t.TempDir()
	done := make(chan error, 1)
	go func() {
		for i := 0; i < 3; i++ {
			if err := updatePoolOptions(cfg, func(st *poolOptionsStore) {
				st.Records = append(st.Records, poolOptionsRecord{Mount: "/mnt/p"})
			}); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("updatePoolOptions blocked")
	}
	st, _ := loadPoolOptions(cfg)
	if len(st.Records) != 3 {
		t.Fatalf("want 3 records, got %d", len(st.Records))
	}
}

// Import and create used to write pools.json as a bare list, and options as
// {"records": [...]}; each wiped the other's data.
func TestPoolsFileFormatsMerge(t *testing.T) {
	cfg := config.Defaults()
	cfg.EtcDir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(cfg.EtcDir, "nos"), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `[{"Name":"old","Mount":"/mnt/old","Devices":["/dev/sdb"],"MountOptions":"compress=zstd:3","CreatedAt":"2026-01-01T00:00:00Z"}]`
	if err := os.WriteFile(poolsStorePath(cfg), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := recordPool(cfg, poolOptionsRecord{Name: "new", Mount: "/mnt/new", UUID: "u-1", MountOptions: "noatime"}); err != nil {
		t.Fatal(err)
	}
	if err := updatePoolOptions(cfg, func(st *poolOptionsStore) { st.Records[0].MountOptions = "compress=zstd:5" }); err != nil {
		t.Fatal(err)
	}
	if err := recordPool(cfg, poolOptionsRecord{Mount: "/mnt/new", Devices: []string{"/dev/sdc"}}); err != nil {
		t.Fatal(err)
	}
	st, err := loadPoolOptions(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Records) != 2 {
		t.Fatalf("records: %+v", st.Records)
	}
	old, cur := st.Records[0], st.Records[1]
	if old.Name != "old" || old.MountOptions != "compress=zstd:5" || old.Devices[0] != "/dev/sdb" || old.CreatedAt.Year() != 2026 {
		t.Errorf("legacy record lost data: %+v", old)
	}
	if cur.UUID != "u-1" || cur.MountOptions != "noatime" || cur.Devices[0] != "/dev/sdc" || cur.CreatedAt.IsZero() {
		t.Errorf("new record: %+v", cur)
	}

	// A file that can't be parsed is never overwritten.
	if err := os.WriteFile(poolsStorePath(cfg), []byte(`{"records": [`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := recordPool(cfg, poolOptionsRecord{Mount: "/mnt/x"}); err == nil {
		t.Fatal("write over an unreadable pools.json must fail")
	}
	if b, _ := os.ReadFile(poolsStorePath(cfg)); string(b) != `{"records": [` {
		t.Fatalf("unreadable pools.json overwritten: %s", b)
	}
}
