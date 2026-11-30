package engine

import (
	"os"
	"path/filepath"
	"testing"

	"nos/clients/sync-core/db"
)

// What needs the user (pre-v1 #79): files that didn't sync after their
// retries and open conflicts, with the share's name; a retry makes a failed
// file due again, a dismissed conflict leaves the list.
func TestProblemsRetryAndDismiss(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	withServer(t, r, &fakeNos{})
	d := r.e.database
	_ = d.EnqueueOperation("s", "big.iso", "upload", 1)
	ops, _ := d.DequeueOperations("s", 10)
	if _, err := d.FailOperation(ops[0], "upload failed with status 507: no space left", 0, 0); err != nil {
		t.Fatal(err)
	}
	_ = d.AddConflict(&db.Conflict{ShareID: "s", Path: "Readme.md", Kind: db.ConflictCaseClash})
	_ = d.AddConflict(&db.Conflict{ShareID: "gone", Path: "x.txt", Kind: db.ConflictNotResolved})

	p, err := r.e.Problems()
	if err != nil || len(p.Failed) != 1 || len(p.Conflicts) != 2 {
		t.Fatalf("problems %+v %v", p, err)
	}
	if f := p.Failed[0]; f.ShareName != "docs" || f.Path != "big.iso" || f.Operation != "upload" || f.Error != "upload failed with status 507: no space left" ||
		f.Reason != "nOS has no space left on this share." {
		t.Fatalf("failed %+v", f)
	}
	names := map[string]string{}
	for _, c := range p.Conflicts {
		names[c.Path] = c.ShareName
	}
	if names["Readme.md"] != "docs" || names["x.txt"] != "gone" { // a share no longer synced: its id
		t.Fatalf("share names %v", names)
	}

	if err := r.e.RetryFailed(p.Failed[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := r.e.DismissConflict(p.Conflicts[0].ID); err != nil {
		t.Fatal(err)
	}
	if p, _ := r.e.Problems(); len(p.Failed) != 0 || len(p.Conflicts) != 1 {
		t.Fatalf("after retry and dismiss: %+v", p)
	}
}

// A conflict's files are shown in their folder; a path from the database
// that leaves the share isn't.
func TestConflictFolder(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	withServer(t, r, &fakeNos{})
	r.write("Docs/a.txt", "x")
	got, err := r.e.LocalPath("s", "Docs/a.txt")
	if err != nil || got != filepath.Join(r.share, "Docs", "a.txt") {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.LocalPath("s", "../../etc/passwd"); err == nil {
		t.Fatal("a path outside the share")
	}
	if _, err := r.e.LocalPath("nope", "a.txt"); err == nil {
		t.Fatal("an unknown share")
	}
}
