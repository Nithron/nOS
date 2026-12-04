package watcher

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"nos/clients/sync-core/selection"
)

// With only some folders chosen (F-13), the share's own folder is still
// watched: a file at its top and one in a chosen folder are seen, one in a
// folder left out is not. (Skip got "." for the share itself and left the
// whole share unwatched.)
func TestSkipWatchesTheChosenFolders(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"chosen", "other"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg := DefaultConfig(root)
	cfg.Skip = func(rel string, isDir bool) bool { return !selection.InScope([]string{"chosen"}, rel, isDir) }
	w, err := New(cfg, zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Stop() }()

	write := func(rel string) string {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("other/left.txt")
	want := map[string]bool{write("top.txt"): true, write("chosen/in.txt"): true}
	deadline := time.After(10 * time.Second)
	for len(want) > 0 {
		select {
		case ev := <-w.Events():
			if filepath.Base(filepath.Dir(ev.Path)) == "other" {
				t.Fatalf("a folder left out was watched: %s", ev.Path)
			}
			delete(want, ev.Path)
		case <-deadline:
			t.Fatalf("not seen: %v", want)
		}
	}
}
