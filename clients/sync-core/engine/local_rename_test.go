package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"nos/clients/sync-core/watcher"
)

// fsnotify reports a rename on the old name; the new name comes as a
// create. The old name goes from the server too (pre-v1 #66: it was queued
// as an upload, which found nothing, so the old file stayed on the server
// beside the new one).
func TestLocalRenameDeletesTheOldName(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	oldPath := r.synced("Reports/old.txt", "a")
	newPath := filepath.Join(filepath.Dir(oldPath), "new.txt")
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	r.e.queueLocalChange("s", "Reports/old.txt", oldPath, watcher.OpRename)
	r.e.queueLocalChange("s", "Reports/new.txt", newPath, watcher.OpCreate)
	if got, want := r.queued(), []string{"delete_remote Reports/old.txt", "upload Reports/new.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("queued %v, want %v", got, want)
	}
	// A rename reported on a name that is there (renamed back, or a system
	// that reports it so) uploads it.
	r.e.queueLocalChange("s", "Reports/new.txt", newPath, watcher.OpRename)
	if got, want := r.queued(), []string{"upload Reports/new.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rename of an existing name: %v, want %v", got, want)
	}
}
