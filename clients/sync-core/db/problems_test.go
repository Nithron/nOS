package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// The desktop app lists what needs the user (pre-v1 #79): open conflicts of
// every share, one per path (the latest), with what was done and where the
// conflict copy is; a dismissed one leaves the list.
func TestOpenConflicts(t *testing.T) {
	d := openTestDB(t)
	add := func(c Conflict) {
		t.Helper()
		if err := d.AddConflict(&c); err != nil {
			t.Fatal(err)
		}
	}
	add(Conflict{ShareID: "s1", Path: "a.txt", Kind: ConflictNotResolved})
	add(Conflict{ShareID: "s1", Path: "a.txt", Kind: ConflictBothKept, CopyPath: "a (Conflict).txt"})
	add(Conflict{ShareID: "s2", Path: "b.txt", Kind: ConflictCaseClash})

	open, err := d.OpenConflicts()
	if err != nil || len(open) != 2 {
		t.Fatalf("open conflicts: %+v %v", open, err)
	}
	byPath := map[string]Conflict{}
	for _, c := range open {
		byPath[c.Path] = c
	}
	if a := byPath["a.txt"]; a.Kind != ConflictBothKept || a.CopyPath != "a (Conflict).txt" || a.ShareID != "s1" {
		t.Fatalf("a.txt: %+v", a)
	}
	if err := d.ResolveConflict(byPath["b.txt"].ID, "dismissed"); err != nil {
		t.Fatal(err)
	}
	if open, _ := d.OpenConflicts(); len(open) != 1 || open[0].Path != "a.txt" {
		t.Fatalf("after dismissing b.txt: %+v", open)
	}
	// A new conflict on a dismissed path is a new entry.
	add(Conflict{ShareID: "s2", Path: "b.txt", Kind: ConflictCaseClash})
	if open, _ := d.OpenConflicts(); len(open) != 2 {
		t.Fatalf("b.txt again: %+v", open)
	}
}

// A database from before keeps its conflicts and gains the new columns.
func TestConflictColumnsAdded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync.db")
	raw, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE conflicts (id INTEGER PRIMARY KEY AUTOINCREMENT, share_id TEXT NOT NULL,
		path TEXT NOT NULL, local_hash TEXT, remote_hash TEXT, local_mod_time DATETIME, remote_mod_time DATETIME,
		resolution TEXT, resolved_at DATETIME, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
		INSERT INTO conflicts (share_id, path) VALUES ('s1', 'old.txt');`); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	d, err := OpenPath(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	open, err := d.OpenConflicts()
	if err != nil || len(open) != 1 || open[0].Path != "old.txt" || open[0].Kind != "" {
		t.Fatalf("%+v %v", open, err)
	}
}

// Failed operations of every share are listed, and a retry makes one due
// again with its retries back to zero.
func TestRetryFailed(t *testing.T) {
	d := openTestDB(t)
	fail := func(share, path string) {
		t.Helper()
		if err := d.EnqueueOperation(share, path, "upload", 1); err != nil {
			t.Fatal(err)
		}
		ops, _ := d.DequeueOperations(share, 10)
		for _, op := range ops {
			if op.Path == path {
				if _, err := d.FailOperation(op, "HTTP 507", 0, 0); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	fail("s1", "a.txt")
	fail("s2", "b.txt")
	failed, err := d.AllFailedOperations()
	if err != nil || len(failed) != 2 || failed[0].LastError != "HTTP 507" {
		t.Fatalf("failed: %+v %v", failed, err)
	}
	if err := d.RetryFailed(failed[0].ID); err != nil {
		t.Fatal(err)
	}
	if left, _ := d.AllFailedOperations(); len(left) != 1 {
		t.Fatalf("after one retry: %+v", left)
	}
	if ops := pending(t, d, failed[0].ShareID); ops[failed[0].Path] != "upload" {
		t.Fatalf("retried operation not due: %v", ops)
	}
	if n, err := d.RetryAllFailed(); err != nil || n != 1 {
		t.Fatalf("retry all: %d %v", n, err)
	}
	if left, _ := d.AllFailedOperations(); len(left) != 0 {
		t.Fatalf("after retry all: %+v", left)
	}
}
