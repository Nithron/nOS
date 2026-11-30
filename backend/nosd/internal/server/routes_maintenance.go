package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/internal/pools"
	"nos/backend/nosd/pkg/agentclient"

	// "nos/backend/nosd/pkg/firewall"
	"nos/backend/nosd/pkg/httpx"
)

// registerMaintenance serves the support bundle and pool snapshots.
func (d *routeDeps) registerMaintenance(pr chi.Router) {
	cfg := d.cfg
	adminRequired := d.adminRequired
	// Support bundle
	pr.Get("/api/v1/support/bundle", handleSupportBundle(cfg))

	// Firewall legacy routes removed; use /api/v1/net/firewall/*

	// Snapshots
	pr.Get("/api/v1/pools/{id}/snapshots", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		list, _ := pools.ListSnapshots(r.Context(), id)
		writeJSON(w, list)
	})

	// Back-compat: verify-totp path expected by FE
	pr.Post("/api/v1/auth/verify-totp", func(w http.ResponseWriter, r *http.Request) {
		// Delegate to /api/v1/auth/totp/verify handler
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/api/v1/auth/totp/verify"
		pr.ServeHTTP(w, r2)
	})

	// A read-only snapshot of a subvolume of this pool (the pool's data
	// subvolume by default), through nos-agent's snapshot operation. It used
	// to ignore the pool id and the body and pass any path to the agent.
	pr.With(adminRequired).Post("/api/v1/pools/{id}/snapshots", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Subvol string `json:"subvol"`
			Name   string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			httpx.WriteTypedError(w, http.StatusBadRequest, "snapshot.invalid", "The request could not be read", 0)
			return
		}
		mount, err := findPoolMountByID(r, chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteTypedError(w, http.StatusNotFound, "pool.not_found", "Pool not found", 0)
			return
		}
		subvol := filepath.Clean(strings.TrimSpace(body.Subvol))
		if body.Subvol == "" {
			subvol = filepath.Join(mount, "data")
		}
		if subvol != mount && !strings.HasPrefix(subvol, mount+"/") {
			httpx.WriteTypedError(w, http.StatusBadRequest, "snapshot.invalid", "The subvolume must be in this pool", 0)
			return
		}
		var resp map[string]any
		err = agentclient.New(cfg.AgentSocket()).PostJSON(r.Context(), "/v1/snapshot/create",
			map[string]any{"path": subvol, "mode": "btrfs", "reason": body.Name}, &resp)
		if err != nil {
			httpx.WriteTypedError(w, http.StatusBadGateway, "snapshot.failed", "Could not take the snapshot: "+err.Error(), 0)
			return
		}
		writeJSON(w, resp)
	})
}
