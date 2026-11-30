package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nos/clients/sync-core/config"
)

// The bandwidth limit (pre-v1 #80: a setting that did nothing) holds
// transfers both ways to the limit; 0 is no limit, and a change applies to
// what is under way.
func TestThrottleLimitsBothDirections(t *testing.T) {
	body := strings.Repeat("x", 48<<10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	th := NewThrottle(16) // KB/s: 48 KB takes about 2 s after the first 16 KB
	client := &http.Client{Transport: th.Wrap(http.DefaultTransport)}
	timed := func(send string) (time.Duration, int) {
		t.Helper()
		start := time.Now()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodPut, srv.URL, bytes.NewReader([]byte(send)))
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		got, _ := io.ReadAll(resp.Body)
		return time.Since(start), len(got)
	}

	if d, n := timed(""); n != len(body) || d < 1500*time.Millisecond {
		t.Fatalf("download of 48 KB at 16 KB/s took %v (%d bytes)", d, n)
	}
	th.SetLimit(0)
	if d, _ := timed(body); d > 500*time.Millisecond {
		t.Fatalf("no limit, yet up and down took %v", d)
	}
	th.SetLimit(16)
	if d, _ := timed(body); d < 3500*time.Millisecond { // 96 KB both ways, one budget
		t.Fatalf("upload and download of 48 KB each at 16 KB/s took %v", d)
	}
}

// A request whose context ends stops waiting for the budget.
func TestThrottleStopsWithTheRequest(t *testing.T) {
	th := NewThrottle(1)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	r := th.reader(ctx, io.NopCloser(strings.NewReader(strings.Repeat("y", 8<<10))))
	start := time.Now()
	_, err := io.ReadAll(r)
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("err %v after %v", err, time.Since(start))
	}
}

// The WebDAV client's transfers go through the throttle it is given.
func TestWebDAVUsesTheThrottle(t *testing.T) {
	content := strings.Repeat("z", 48<<10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, content)
	}))
	defer srv.Close()
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg.Update(func(c *config.Config) { c.ServerURL, c.DeviceToken = srv.URL, "nos_dt_x" })
	dav := NewWebDAVClient(cfg)
	dav.UseThrottle(NewThrottle(16))
	start := time.Now()
	local := filepath.Join(t.TempDir(), "f.bin")
	if err := dav.Download(context.Background(), "s", "f.bin", local); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 1500*time.Millisecond {
		t.Fatalf("48 KB at 16 KB/s took %v", took)
	}
	if b, _ := os.ReadFile(local); len(b) != len(content) {
		t.Fatalf("downloaded %d bytes", len(b))
	}
}
