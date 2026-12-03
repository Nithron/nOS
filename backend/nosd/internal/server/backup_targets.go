package server

// What a snapshot can be of (pre-v1 #95). The snapshot and schedule dialogs
// offered "@", "@home", "@var" and "@log", names from another system's
// layout: nos-agent snapshots a pool subvolume below /srv or /mnt by its
// path, so each of them was refused. The shares are what people keep, and on
// Btrfs each share's folder is a subvolume (D-11): those are the targets.

import (
	"net/http"
	"slices"
	"strings"

	"nos/backend/nosd/internal/shares"
)

// SnapshotTarget is something a snapshot can be of.
type SnapshotTarget struct {
	Name string `json:"name"` // the share's name
	Path string `json:"path"` // what the snapshot APIs take as a subvolume
	Kind string `json:"kind"` // "share"
}

// isSubvolume reports whether path is the root of a Btrfs subvolume; tests
// replace it.
var isSubvolume = btrfsSubvolume

// snapshotTargets lists the shares whose folder is a Btrfs subvolume, by
// name.
func snapshotTargets(store *shares.Store) []SnapshotTarget {
	out := []SnapshotTarget{}
	if store == nil {
		return out
	}
	for _, sh := range store.List() {
		if sh.Path != "" && isSubvolume(sh.Path) {
			out = append(out, SnapshotTarget{Name: sh.Name, Path: sh.Path, Kind: "share"})
		}
	}
	slices.SortFunc(out, func(a, b SnapshotTarget) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// ListTargets handles GET /api/v1/backup/targets.
func (h *BackupHandler) ListTargets(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, snapshotTargets(h.shares))
}
