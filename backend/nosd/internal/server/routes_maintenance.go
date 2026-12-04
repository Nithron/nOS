package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/pkg/agentclient"

	"nos/backend/nosd/pkg/httpx"
)

// registerMaintenance serves the support bundle and pool snapshots.
func (d *routeDeps) registerMaintenance(pr chi.Router) {
	cfg := d.cfg
	adminRequired := d.adminRequired
	// Support bundle: settings and the audit log, for administrators only
	// (pre-v1 #26).
	pr.With(adminRequired).Get("/api/v1/support/bundle", handleSupportBundle(cfg))

	// Firewall legacy routes removed; use /api/v1/net/firewall/*

	// No GET /pools/{id}/snapshots: it ran btrfs as nos (which can't) on the
	// pool's id as if it were a path, and answered [] (pre-v1 #30). The web
	// lists snapshots through /api/v1/backup/snapshots, via the agent.

	// A read-only snapshot of a subvolume of this pool (the pool's data
	// subvolume by default), through nos-agent's snapshot operation. It used
	// to ignore the pool id and the body and pass any path to the agent.
	pr.With(adminRequired).Post("/api/v1/pools/{id}/snapshots", func(w http.ResponseWriter, r *http.Request) {
		var body poolSnapshotRequest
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

// poolSnapshotRequest names the subvolume to snapshot (the pool's data
// subvolume when empty) and the snapshot's reason.
type poolSnapshotRequest struct {
	Subvol string `json:"subvol"`
	Name   string `json:"name"`
}
