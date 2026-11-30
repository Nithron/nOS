package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"nos/clients/sync-core/config"
)

// A share's exclude list and size limit reach the client (pre-v1 #81: they
// weren't decoded).
func TestShareFieldsDecode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"shares":[{"share_id":"s","share_name":"docs","sync_enabled":true,"exclude_patterns":[".git","*.tmp"],"max_sync_size":53687091200}],"count":1}`)
	}))
	defer srv.Close()
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg.Update(func(c *config.Config) { c.ServerURL, c.DeviceToken = srv.URL, "nos_dt_x" })
	shares, err := NewClient(cfg).ListShares(context.Background())
	if err != nil || len(shares) != 1 {
		t.Fatalf("%+v %v", shares, err)
	}
	if s := shares[0]; len(s.ExcludePatterns) != 2 || s.ExcludePatterns[0] != ".git" || s.MaxSyncSize != 50<<30 {
		t.Fatalf("decoded %+v", s)
	}
}
