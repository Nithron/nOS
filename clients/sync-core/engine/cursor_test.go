package engine

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
)

// pages is a fake server: the changes after each cursor.
type pages map[string]*api.ChangesResponse

func (p pages) fetch(cursor string) (*api.ChangesResponse, error) {
	if r, ok := p[cursor]; ok {
		return r, nil
	}
	return &api.ChangesResponse{Cursor: cursor}, nil
}

// The cursor doesn't move past a page whose change failed: the page is
// fetched again next time (pre-v1 #69: it moved on, the change was never
// applied, and a later local edit overwrote the server's newer version).
// Local changes to that path wait meanwhile.
func TestCursorStaysBeforeAFailedChange(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	server := pages{
		"":   {Changes: []api.FileChange{{Path: "a.txt"}, {Path: "b.txt"}}, Cursor: "c1", HasMore: true},
		"c1": {Changes: []api.FileChange{{Path: "c.txt"}}, Cursor: "c2"},
	}
	var applied []string
	failing := map[string]bool{"b.txt": true}
	apply := func(c api.FileChange) error {
		applied = append(applied, c.Path)
		if failing[c.Path] {
			return errors.New("connection reset")
		}
		return nil
	}

	held, _ := r.e.pullRemoteChanges("s", server.fetch, apply)
	if cur, _ := r.e.database.GetCursor("s"); cur != "" {
		t.Fatalf("cursor moved to %q past a failed change", cur)
	}
	if !reflect.DeepEqual(applied, []string{"a.txt", "b.txt"}) || !held["b.txt"] {
		t.Fatalf("applied %v, held %v", applied, held)
	}

	// Next round it works: the cursor moves through both pages.
	failing = map[string]bool{}
	applied = nil
	held, _ = r.e.pullRemoteChanges("s", server.fetch, apply)
	if cur, _ := r.e.database.GetCursor("s"); cur != "c2" || len(held) != 0 {
		t.Fatalf("cursor %q, held %v", cur, held)
	}
	if !reflect.DeepEqual(applied, []string{"a.txt", "b.txt", "c.txt"}) {
		t.Fatalf("applied %v", applied)
	}
}

// A change that keeps failing doesn't stop every later one: after a few
// rounds the cursor moves on, and the failure is logged.
func TestCursorMovesOnAfterRepeatedFailures(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	server := pages{"": {Changes: []api.FileChange{{Path: "broken.txt"}}, Cursor: "c1"}}
	apply := func(api.FileChange) error { return errors.New("disk full") }
	for round := 1; round <= maxRemoteChangeTries; round++ {
		r.e.pullRemoteChanges("s", server.fetch, apply)
		cur, _ := r.e.database.GetCursor("s")
		if (cur == "c1") != (round == maxRemoteChangeTries) {
			t.Fatalf("round %d: cursor %q", round, cur)
		}
	}
}

// A local change to a path whose server change didn't apply waits in the
// queue: it isn't sent this round (no WebDAV client here: sending panics).
func TestLocalChangeWaitsForItsServerChange(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	r.e.cfg = &config.Config{SyncFolder: filepath.Dir(r.share), MaxConcurrent: 2}
	r.e.ctx = context.Background()
	r.write("b.txt", "edited here")
	if err := r.e.database.EnqueueOperation("s", "b.txt", "upload", 1); err != nil {
		t.Fatal(err)
	}
	r.e.processLocalOperations("s", "docs", map[string]bool{"b.txt": true})
	if got := r.queued(); !reflect.DeepEqual(got, []string{"upload b.txt"}) {
		t.Fatalf("queued %v, want the upload still waiting", got)
	}
}
