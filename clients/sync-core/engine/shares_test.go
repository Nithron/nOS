package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/watcher"
)

// The share list is followed while the engine runs (pre-v1 #85: it was
// read once, at start): a new share starts syncing, a renamed one keeps its
// folder under the new name, a changed exclude list restarts its watcher,
// and one no longer listed stops, its files staying.
func TestSharesAreFollowed(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{files: map[string]string{}}
	withServer(t, r, f)
	e := r.e
	e.watchers = map[string]*watcher.Watcher{}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); e.stopShare("s"); e.stopShare("n") })
	e.ctx = ctx
	root := filepath.Dir(r.share)
	watched := func(id string) *watcher.Watcher {
		e.watchersMu.Lock()
		defer e.watchersMu.Unlock()
		return e.watchers[id]
	}

	// At start: "docs" only.
	e.startShare(e.shares[0])
	f.shares = []api.SyncShare{{ID: "s", Name: "docs"}, {ID: "n", Name: "photos"}}
	if err := e.refreshShares(); err != nil {
		t.Fatal(err)
	}
	if watched("n") == nil {
		t.Fatal("the new share isn't watched")
	}
	if fi, err := os.Stat(filepath.Join(root, "photos")); err != nil || !fi.IsDir() {
		t.Fatalf("the new share's folder: %v", err)
	}

	// Renamed: the folder moves with its files.
	r.write("a.txt", "kept")
	f.shares = []api.SyncShare{{ID: "s", Name: "papers"}, {ID: "n", Name: "photos"}}
	if err := e.refreshShares(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "papers", "a.txt")); err != nil || string(b) != "kept" {
		t.Fatalf("after the rename: %q %v", b, err)
	}
	if w := watched("s"); w == nil || w.Root() != filepath.Join(root, "papers") {
		t.Fatalf("the renamed share's watcher: %v", w)
	}

	// The exclude list changed: a new watcher with it.
	before := watched("s")
	f.shares = []api.SyncShare{{ID: "s", Name: "papers", ExcludePatterns: []string{"*.log"}}, {ID: "n", Name: "photos"}}
	if err := e.refreshShares(); err != nil {
		t.Fatal(err)
	}
	if w := watched("s"); w == nil || w == before || !w.Excluded(filepath.Join(root, "papers", "x.log")) {
		t.Fatal("the watcher wasn't started again with the new list")
	}

	// No longer listed: not watched, files stay.
	f.shares = []api.SyncShare{{ID: "n", Name: "photos"}}
	if err := e.refreshShares(); err != nil {
		t.Fatal(err)
	}
	if watched("s") != nil {
		t.Fatal("a share no longer listed is still watched")
	}
	if _, err := os.Stat(filepath.Join(root, "papers", "a.txt")); err != nil {
		t.Fatal("its files were removed")
	}
}

// A local change in a share the user may only read isn't sent: it fails at
// once, with a reason, and isn't retried (it was sent, refused with 403
// and retried).
func TestReadOnlyShareChangesStayHere(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{files: map[string]string{}}
	withServer(t, r, f)
	e := r.e
	e.shares = []api.SyncShare{{ID: "s", Name: "docs", ReadOnly: true}}
	r.write("mine.txt", "edit")
	if err := e.database.EnqueueOperation("s", "mine.txt", "upload", 0); err != nil {
		t.Fatal(err)
	}
	e.processLocalOperations("s", "docs", nil)
	if _, sent := f.files["mine.txt"]; sent {
		t.Fatal("the change was sent")
	}
	failed, err := e.database.AllFailedOperations()
	if err != nil || len(failed) != 1 || failed[0].RetryCount != 0 {
		t.Fatalf("failed operations: %+v %v", failed, err)
	}
	if got := PlainReason("upload", failed[0].LastError); !strings.Contains(got, "only read this share") {
		t.Fatalf("reason: %q", got)
	}
}
