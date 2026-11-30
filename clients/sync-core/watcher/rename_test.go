package watcher

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// A rename is reported as a rename of the old name and a create of the new
// one: what the engine relies on to delete the old name from the server
// (pre-v1 #66).
func TestRenameReportsOldAndNewNames(t *testing.T) {
	root := t.TempDir()
	oldPath, newPath := filepath.Join(root, "old.txt"), filepath.Join(root, "new.txt")
	if err := os.WriteFile(oldPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := New(DefaultConfig(root), zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Stop() }()
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	seen := map[string]Operation{}
	deadline := time.After(10 * time.Second)
	for len(seen) < 2 {
		select {
		case ev := <-w.Events():
			seen[ev.Path] = ev.Op
		case <-deadline:
			t.Fatalf("events seen: %v", seen)
		}
	}
	if seen[oldPath] != OpRename || seen[newPath] != OpCreate {
		t.Fatalf("events: %v, want old.txt renamed and new.txt created", seen)
	}
}
