package db

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func openTestDB(t *testing.T) *Database {
	t.Helper()
	d, err := OpenPath(filepath.Join(t.TempDir(), "sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func pending(t *testing.T, d *Database, share string) map[string]string {
	t.Helper()
	ops, err := d.DequeueOperations(share, 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, op := range ops {
		if _, dup := out[op.Path]; dup {
			t.Fatalf("two operations for %s: %+v", op.Path, ops)
		}
		out[op.Path] = op.Operation
	}
	return out
}

// One pending operation per path, the last one queued (pre-v1 #65: a file
// deleted then restored had a delete and an upload queued; the upload ran
// first and the delete then removed the restored file from the server).
func TestQueueKeepsTheLastOperationPerPath(t *testing.T) {
	d := openTestDB(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(d.EnqueueOperation("s", "restored.txt", "delete_remote", 0))
	must(d.EnqueueOperation("s", "restored.txt", "upload", 1))
	must(d.EnqueueOperation("s", "gone.txt", "upload", 1))
	must(d.EnqueueOperation("s", "gone.txt", "delete_remote", 0))
	got := pending(t, d, "s")
	if got["restored.txt"] != "upload" || got["gone.txt"] != "delete_remote" || len(got) != 2 {
		t.Fatalf("pending %v", got)
	}

	// A failed delete is retried only if nothing newer was queued for the
	// path while it ran.
	must(d.EnqueueOperation("s", "busy.txt", "upload", 1))
	must(d.RequeueOperation("s", "busy.txt", "delete_remote", "offline", 1, 0))
	must(d.RequeueOperation("s", "lone.txt", "delete_remote", "offline", 1, 0))
	time.Sleep(1100 * time.Millisecond) // scheduled_at has second precision
	got = pending(t, d, "s")
	if got["busy.txt"] != "upload" || got["lone.txt"] != "delete_remote" {
		t.Fatalf("after requeue %v", got)
	}
}

// A database from before keeps the newest pending operation of each path.
func TestQueueMigratesToOneOperationPerPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync.db")
	old, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE sync_queue (id INTEGER PRIMARY KEY AUTOINCREMENT, share_id TEXT NOT NULL, path TEXT NOT NULL,
			operation TEXT NOT NULL, priority INTEGER NOT NULL DEFAULT 0, retry_count INTEGER NOT NULL DEFAULT 0,
			last_error TEXT, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, scheduled_at DATETIME,
			UNIQUE(share_id, path, operation))`,
		`INSERT INTO sync_queue (share_id, path, operation, priority, scheduled_at) VALUES ('s', 'a.txt', 'delete_remote', 0, datetime('now', '-60 seconds'))`,
		`INSERT INTO sync_queue (share_id, path, operation, priority, scheduled_at) VALUES ('s', 'a.txt', 'upload', 1, datetime('now', '-10 seconds'))`,
		`INSERT INTO sync_queue (share_id, path, operation, priority, scheduled_at) VALUES ('s', 'b.txt', 'upload', 1, datetime('now', '-30 seconds'))`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	d, err := OpenPath(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	got := pending(t, d, "s")
	if got["a.txt"] != "upload" || got["b.txt"] != "upload" || len(got) != 2 {
		t.Fatalf("migrated %v", got)
	}
	if err := d.EnqueueOperation("s", "b.txt", "delete_remote", 0); err != nil {
		t.Fatal(err)
	}
	if got := pending(t, d, "s"); got["b.txt"] != "delete_remote" || len(got) != 1 {
		t.Fatalf("after migration, last wins: %v", got)
	}
}
