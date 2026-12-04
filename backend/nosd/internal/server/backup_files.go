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
	"nos/backend/nosd/pkg/backup"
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
	var body snapshotRestoreRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil || len(body.Paths) == 0 {
		httpx.WriteTypedError(w, http.StatusBadRequest, "restore.invalid", "Pick the files or folders to restore", 0)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 65*time.Minute)
	defer cancel()
	var out snapshotRestoreResult
	if err := h.agent.PostJSON(ctx, "/v1/snapshot/files", map[string]any{"snapshot": snap.Path, "paths": body.Paths}, &out); err != nil {
		writeSnapshotFilesErr(w, err)
		return
	}
	h.logger.Info().Str("snapshot", snap.ID).Int("paths", out.Restored).Str("folder", out.Folder).Msg("files restored from a snapshot")
	respondJSON(w, http.StatusOK, out)
}

// snapshotRestoreRequest is the paths in a snapshot to restore.
type snapshotRestoreRequest struct {
	Paths []string `json:"paths"`
}

// snapshotRestoreResult is the share folder the files were restored into,
// and how many paths were.
type snapshotRestoreResult struct {
	Folder   string `json:"folder"`
	Restored int    `json:"restored"`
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
	var body restoreFetchRequest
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

// restoreFetchRequest names a destination's snapshot to bring back, and
// the share (by subvolume) it is of.
type restoreFetchRequest struct {
	DestinationID string `json:"destination_id"`
	Share         string `json:"share"`
	Name          string `json:"name"`
	Subvolume     string `json:"subvolume"`
}

// destinationSnapshotList is a destination's snapshots and when they were
// read.
type destinationSnapshotList struct {
	Snapshots []destinationSnapshot `json:"snapshots"`
	AsOf      time.Time             `json:"as_of"`
}

// destinationSnapshot is a snapshot on a destination, as the web shows it.
type destinationSnapshot struct {
	Share string    `json:"share"` // the share's folder there
	Name  string    `json:"name"`
	Time  time.Time `json:"time"`
	// On this NAS: the share's subvolume and name, and the local snapshot
	// of the same name (it is here too), when there are.
	Subvolume string `json:"subvolume,omitempty"`
	ShareName string `json:"share_name,omitempty"`
	LocalID   string `json:"local_id,omitempty"`
}

// ListDestinationSnapshots handles GET /backup/destinations/{id}/snapshots:
// the destination's own snapshots, asked there now (F-10).
func (h *BackupHandler) ListDestinationSnapshots(w http.ResponseWriter, r *http.Request) {
	dest, list, err := h.restorer.DestinationSnapshots(chi.URLParam(r, "id"))
	if dest == nil {
		httpx.WriteTypedError(w, http.StatusNotFound, "destination.not_found", "Destination not found", 0)
		return
	}
	if err != nil {
		httpx.WriteTypedError(w, http.StatusBadGateway, "destination.unreachable", agentErrorMessage(err), 0)
		return
	}
	var targets []SnapshotTarget
	if h.shares != nil {
		targets = snapshotTargets(h.shares)
	}
	out := withHere(list, targets, h.scheduler.ListSnapshots())
	respondJSON(w, http.StatusOK, destinationSnapshotList{Snapshots: out, AsOf: time.Now().UTC()})
}

// withHere adds to a destination's snapshots their share on this NAS and
// the local snapshot of the same name, when there are.
func withHere(list []backup.RemoteSnapshot, targets []SnapshotTarget, snaps []*backup.Snapshot) []destinationSnapshot {
	type share struct{ path, name string }
	here := map[string]share{} // folder there -> share here
	for _, t := range targets {
		here[backup.ShareFolder(t.Path)] = share{t.Path, t.Name}
	}
	local := map[string]string{} // subvolume + "/" + name -> local id
	for _, s := range snaps {
		local[s.Subvolume+"/"+s.AgentID] = s.ID
	}
	out := make([]destinationSnapshot, 0, len(list))
	for _, rs := range list {
		d := destinationSnapshot{Share: rs.Share, Name: rs.Name, Time: backup.SnapshotTime(rs.Name)}
		if sh, ok := here[rs.Share]; ok {
			d.Subvolume, d.ShareName, d.LocalID = sh.path, sh.name, local[sh.path+"/"+rs.Name]
		}
		out = append(out, d)
	}
	return out
}
