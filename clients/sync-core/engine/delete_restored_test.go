package engine

import (
	"context"
	"path/filepath"
	"testing"

	"nos/clients/sync-core/config"
	"nos/clients/sync-core/db"
)

// A delete whose file is back by the time it runs isn't sent: the file was
// restored, and its upload is queued (pre-v1 #65). The engine here has no
// WebDAV client; sending the delete would panic.
func TestDeleteOfARestoredFileIsNotSent(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	r.e.cfg = &config.Config{SyncFolder: filepath.Dir(r.share)}
	r.synced("restored.txt", "back again")
	op := db.QueueOperation{ShareID: "s", Path: "restored.txt", Operation: "delete_remote"}
	if err := r.e.processOperation(context.Background(), "s", "docs", op); err != nil {
		t.Fatal(err)
	}
	if !exists(r.share + "/restored.txt") {
		t.Fatal("the local file went")
	}
}
