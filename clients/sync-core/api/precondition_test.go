package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"nos/clients/sync-core/config"
)

// Uploads and deletes name the version this device last synced; nosd
// refuses one that changed since (412), which the client reports as
// ErrChanged (pre-v1 #70: they were unconditional and another device's
// change was lost).
func TestConditionalChanges(t *testing.T) {
	const synced = "5d41402abc4b2a76b9719d911017c592"
	var seen http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		_, _ = io.Copy(io.Discard, r.Body)
		switch {
		case r.Header.Get("X-Nos-If-Hash") == "stale", r.Header.Get("If-None-Match") == "*" && r.URL.Path == "/dav/s/exists.txt":
			w.WriteHeader(http.StatusPreconditionFailed)
		case r.URL.Path == "/api/v1/sync/files/s/delta" && r.Method == http.MethodPost:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusPreconditionFailed)
			_, _ = w.Write([]byte(`{"error":{"code":"sync.base_changed","message":"changed"}}`))
		case r.Method == http.MethodPut:
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg.Update(func(c *config.Config) { c.ServerURL, c.DeviceToken = srv.URL, "nos_dt_x" })
	dav, api := NewWebDAVClient(cfg), NewClient(cfg)
	src := filepath.Join(t.TempDir(), "f")
	_ = os.WriteFile(src, []byte("x"), 0o644)
	ctx := context.Background()

	if err := dav.UploadIf(ctx, "s", src, "a.txt", Precondition{Hash: synced}); err != nil || seen.Get("X-Nos-If-Hash") != synced {
		t.Fatalf("upload: %v, header %q", err, seen.Get("X-Nos-If-Hash"))
	}
	if err := dav.UploadIf(ctx, "s", src, "new.txt", Precondition{Absent: true}); err != nil || seen.Get("If-None-Match") != "*" {
		t.Fatalf("new file: %v, header %q", err, seen.Get("If-None-Match"))
	}
	if err := dav.UploadIf(ctx, "s", src, "a.txt", Precondition{Hash: "stale"}); !errors.Is(err, ErrChanged) {
		t.Fatalf("changed since: %v", err)
	}
	if err := dav.UploadIf(ctx, "s", src, "exists.txt", Precondition{Absent: true}); !errors.Is(err, ErrChanged) {
		t.Fatalf("made since: %v", err)
	}
	if err := dav.DeleteIf(ctx, "s", "a.txt", Precondition{Hash: "stale"}); !errors.Is(err, ErrChanged) {
		t.Fatalf("delete of a changed file: %v", err)
	}
	if err := dav.DeleteIf(ctx, "s", "a.txt", Precondition{Hash: synced}); err != nil || seen.Get("X-Nos-If-Hash") != synced {
		t.Fatalf("delete: %v", err)
	}
	if err := api.UploadDelta(ctx, "s", "a.txt", synced, "old", nil); !errors.Is(err, ErrChanged) {
		t.Fatalf("delta on a changed base: %v", err)
	}
}
