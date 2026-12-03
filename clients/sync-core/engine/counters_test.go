package engine

import (
	"testing"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/db"
	"nos/clients/sync-core/watcher"
)

// "Waiting to upload" is what the queue holds: a file changed twice is one
// upload, and once it is sent nothing waits (pre-v1 #86: the counter went
// up for each event and down only on some paths, so it only grew).
func TestPendingUploadsFollowTheQueue(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{files: map[string]string{}}
	withServer(t, r, f)
	e := r.e
	p := r.write("a.txt", "one")
	e.queueLocalChange("s", "a.txt", p, watcher.OpCreate)
	e.queueLocalChange("s", "a.txt", p, watcher.OpWrite)
	if n := e.GetProgress().PendingUploads; n != 1 {
		t.Fatalf("queued once, changed twice: %d waiting", n)
	}
	e.processLocalOperations("s", "docs", nil)
	if n := e.GetProgress().PendingUploads; n != 0 || f.files["a.txt"] != "one" {
		t.Fatalf("after sending: %d waiting, server %q", n, f.files["a.txt"])
	}
}

// The share statistics count what is waiting, what failed and the open
// conflicts (they were always 0: no file was ever given those states).
func TestShareStatsCountTheQueueAndConflicts(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	withServer(t, r, &fakeNos{files: map[string]string{}})
	e := r.e
	e.shares = []api.SyncShare{{ID: "s", Name: "docs"}}
	for _, p := range []string{"a", "b", "c"} {
		if err := e.database.EnqueueOperation("s", p, "upload", 0); err != nil {
			t.Fatal(err)
		}
	}
	ops, err := e.database.DequeueOperations("s", 1)
	if err != nil || len(ops) != 1 {
		t.Fatal(ops, err)
	}
	if _, err := e.database.FailOperation(ops[0], "status 500", 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := e.database.AddConflict(&db.Conflict{ShareID: "s", Path: "d", Kind: db.ConflictBothKept}); err != nil {
		t.Fatal(err)
	}
	st := e.GetStats()["s"]
	if st == nil || st.PendingUploadFiles != 2 || st.ErrorFiles != 1 || st.ConflictFiles != 1 {
		t.Fatalf("stats: %+v", st)
	}
}
