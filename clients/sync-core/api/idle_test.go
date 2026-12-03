package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nos/clients/sync-core/config"
)

// A transfer runs as long as bytes keep moving; only one that stalls for
// the idle limit is given up (pre-v1 #71: a whole transfer had 5 minutes,
// so a large file on a slow link always failed). Here the limit is 100 ms
// and each transfer takes about 400 ms.
func TestTransfersStopOnlyWhenIdle(t *testing.T) {
	old := transferIdleTimeout
	transferIdleTimeout = 100 * time.Millisecond
	t.Cleanup(func() { transferIdleTimeout = old })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/slow.bin"):
			for i := 0; i < 20; i++ { // a chunk every 20 ms
				_, _ = w.Write(make([]byte, 1024))
				w.(http.Flusher).Flush()
				time.Sleep(20 * time.Millisecond)
			}
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/stalled.bin"):
			_, _ = w.Write(make([]byte, 1024))
			w.(http.Flusher).Flush()
			time.Sleep(600 * time.Millisecond)
		case r.Method == http.MethodPut:
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer srv.Close()
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg.Update(func(c *config.Config) { c.ServerURL, c.DeviceToken = srv.URL, "nos_dt_x" })
	dav := NewWebDAVClient(cfg)
	dir := t.TempDir()
	ctx := context.Background()

	start := time.Now()
	if err := dav.Download(ctx, "s", "slow.bin", filepath.Join(dir, "slow.bin")); err != nil {
		t.Fatalf("a slow, steady download: %v", err)
	}
	if took := time.Since(start); took < 300*time.Millisecond {
		t.Fatalf("the download took %v: the test isn't testing", took)
	}
	if err := dav.Download(ctx, "s", "stalled.bin", filepath.Join(dir, "stalled.bin")); err == nil || !strings.Contains(err.Error(), "no data") {
		t.Fatalf("a stalled download: %v", err)
	}
	start = time.Now()
	resp, err := dav.doRequest(ctx, http.MethodPut, dav.buildURL("s", "up.bin"), &slowReader{left: 20}, nil)
	if err != nil {
		t.Fatalf("a slow, steady upload: %v", err)
	}
	resp.Body.Close()
	if took := time.Since(start); took < 300*time.Millisecond {
		t.Fatalf("the upload took %v: the test isn't testing", took)
	}
}

// slowReader gives 1 KiB every 20 ms, left times.
type slowReader struct{ left int }

func (r *slowReader) Read(p []byte) (int, error) {
	if r.left == 0 {
		return 0, io.EOF
	}
	time.Sleep(20 * time.Millisecond)
	r.left--
	return copy(p, make([]byte, min(len(p), 1024))), nil
}
