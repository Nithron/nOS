package server

import "net/http"

// Snapshots are Btrfs subvolumes; on Windows there are none.
func handleSnapshotFiles(w http.ResponseWriter, _ *http.Request) {
	writeErr(w, http.StatusNotImplemented, "snapshots are not available on this system")
}

func handleSnapshotNested(w http.ResponseWriter, _ *http.Request) {
	writeErr(w, http.StatusNotImplemented, "snapshots are not available on this system")
}
