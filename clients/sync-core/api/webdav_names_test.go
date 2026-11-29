package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"nos/clients/sync-core/config"
)

// Names with #, ?, %, spaces and other characters reach the server as the
// same names. They used to be put into the URL as they were: "Invoice #12.pdf"
// and "Invoice #13.pdf" were both written to "Invoice " on the server, "?"
// cut the path the same way, and "100%.txt" never synced.
func TestWebDAVKeepsFileNames(t *testing.T) {
	var mu sync.Mutex
	got := map[string]string{} // path the server saw -> method
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got[r.URL.Path] = r.Method
		mu.Unlock()
		_, _ = io.Copy(io.Discard, r.Body)
		switch r.Method {
		case http.MethodPut:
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
	dav := NewWebDAVClient(cfg)
	src := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	names := []string{
		"Invoice #12.pdf", "Invoice #13.pdf", "what?.txt", "100%.txt", "a%41.txt",
		"dir with space/naïve café.md", "plus+and&amp;=.txt", "semi;colon.txt",
	}
	for _, n := range names {
		if err := dav.Upload(context.Background(), "s1", src, n); err != nil {
			t.Fatalf("upload %q: %v", n, err)
		}
	}
	if err := dav.Delete(context.Background(), "s1", "Invoice #12.pdf"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	for _, n := range names {
		if _, ok := got["/dav/s1/"+n]; !ok {
			t.Errorf("the server never saw %q; it saw %v", n, keys(got))
		}
	}
	if got["/dav/s1/Invoice #12.pdf"] != http.MethodDelete {
		t.Errorf("the delete went to the wrong file: %v", got)
	}
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
