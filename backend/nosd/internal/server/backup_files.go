package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/pkg/agentclient"
	"nos/backend/nosd/pkg/httpx"
)

// Files in a local snapshot (pre-v1 F-10): browse one, and restore chosen
// files and folders from it into a new folder of its share ("Restored from
// snapshot <time>"; nos-agent, snapshot_files.go). Admins only, like every
// backup route.

type snapshotFilesAnswer struct {
	Entries []struct {
		Name  string    `json:"name"`
		Dir   bool      `json:"dir"`
		Link  bool      `json:"link,omitempty"`
		Size  int64     `json:"size"`
		MTime time.Time `json:"mtime"`
	} `json:"entries"`
	Truncated bool `json:"truncated"`
}

// ListSnapshotFiles handles GET /backup/snapshots/{id}/files?path=.
func (h *BackupHandler) ListSnapshotFiles(w http.ResponseWriter, r *http.Request) {
	snap, ok := h.scheduler.FindSnapshot(chi.URLParam(r, "id"))
	if !ok {
		httpx.WriteTypedError(w, http.StatusNotFound, "snapshot.not_found", "Snapshot not found", 0)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var out snapshotFilesAnswer
	q := url.Values{"snapshot": {snap.Path}, "path": {r.URL.Query().Get("path")}}
	if err := h.agent.GetJSON(ctx, "/v1/snapshot/files?"+q.Encode(), &out); err != nil {
		writeSnapshotFilesErr(w, err)
		return
	}
	respondJSON(w, http.StatusOK, out)
}

// RestoreSnapshotFiles handles POST /backup/snapshots/{id}/restore
// {"paths": [...]}: the paths go into a new folder of the share.
func (h *BackupHandler) RestoreSnapshotFiles(w http.ResponseWriter, r *http.Request) {
	snap, ok := h.scheduler.FindSnapshot(chi.URLParam(r, "id"))
	if !ok {
		httpx.WriteTypedError(w, http.StatusNotFound, "snapshot.not_found", "Snapshot not found", 0)
		return
	}
	var body struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil || len(body.Paths) == 0 {
		httpx.WriteTypedError(w, http.StatusBadRequest, "restore.invalid", "Pick the files or folders to restore", 0)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 65*time.Minute)
	defer cancel()
	var out struct {
		Folder   string `json:"folder"`
		Restored int    `json:"restored"`
	}
	if err := h.agent.PostJSON(ctx, "/v1/snapshot/files", map[string]any{"snapshot": snap.Path, "paths": body.Paths}, &out); err != nil {
		writeSnapshotFilesErr(w, err)
		return
	}
	h.logger.Info().Str("snapshot", snap.ID).Int("paths", out.Restored).Str("folder", out.Folder).Msg("files restored from a snapshot")
	respondJSON(w, http.StatusOK, out)
}

func writeSnapshotFilesErr(w http.ResponseWriter, err error) {
	var he *agentclient.HTTPError
	if errors.As(err, &he) && he.Status == http.StatusBadRequest {
		httpx.WriteTypedError(w, http.StatusBadRequest, "snapshot.files_invalid", agentErrorMessage(err), 0)
		return
	}
	httpx.WriteTypedError(w, http.StatusBadGateway, "agent.failed", agentErrorMessage(err), 0)
}

// FetchRestorePoint handles POST /backup/restore/fetch {destination_id,
// share, name, subvolume}: a destination's snapshot comes back as a local
// snapshot of the share (a job), which the restore dialog then opens.
func (h *BackupHandler) FetchRestorePoint(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DestinationID string `json:"destination_id"`
		Share         string `json:"share"`
		Name          string `json:"name"`
		Subvolume     string `json:"subvolume"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil || body.DestinationID == "" || body.Name == "" || body.Subvolume == "" {
		httpx.WriteTypedError(w, http.StatusBadRequest, "restore.invalid", "Name the destination, the snapshot and the share", 0)
		return
	}
	job, err := h.restorer.Fetch(body.DestinationID, body.Share, body.Name, body.Subvolume)
	if err != nil {
		httpx.WriteTypedError(w, http.StatusBadRequest, "restore.invalid", err.Error(), 0)
		return
	}
	respondJSON(w, http.StatusAccepted, job)
}
