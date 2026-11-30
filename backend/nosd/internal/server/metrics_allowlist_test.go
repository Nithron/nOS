package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/internal/config"
)

// Both metrics endpoints answer only the allowlisted addresses (pre-v1 #37:
// /metrics/all skipped the check).
func TestMetricsAllowlistCoversBothEndpoints(t *testing.T) {
	cfg := config.Defaults()
	cfg.MetricsEnabled = true
	cfg.MetricsAllowlist = []string{"192.0.2.10", "198.51.100."}
	cfg.PprofEnabled = true
	t.Setenv("NOS_AGENT_SOCKET", t.TempDir()+"/none.sock")
	r := chi.NewRouter()
	(&routeDeps{cfg: cfg}).registerObservability(r)
	for _, path := range []string{"/metrics", "/metrics/all"} {
		for _, c := range []struct {
			from    string
			allowed bool
		}{
			{"203.0.113.7:5000", false},
			{"192.0.2.10:5000", true},
			{"198.51.100.20:5000", true},
		} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.RemoteAddr = c.from
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			if (res.Code != http.StatusForbidden) != c.allowed {
				t.Errorf("%s from %s: %d, allowed %v", path, c.from, res.Code, c.allowed)
			}
		}
	}
	// pprof keeps its own rule (localhost), not the metrics allowlist.
	req := httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code == http.StatusForbidden {
		t.Error("pprof from localhost was refused by the metrics allowlist")
	}
}
