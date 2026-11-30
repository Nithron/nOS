package watcher

import (
	"path/filepath"
	"testing"
)

// The sync's paths use "/" on every system: they go into the queue, the
// database and the server's URLs. On Windows filepath.Rel gave "Docs\a.txt",
// a file named that in the share's root (pre-v1 #64).
func TestRelativePathsUseSlashes(t *testing.T) {
	root := t.TempDir()
	w := &Watcher{rootPath: root}
	abs := filepath.Join(root, "Docs", "Reports", "a.txt")
	rel, err := w.GetRelativePath(abs)
	if err != nil || rel != "Docs/Reports/a.txt" {
		t.Fatalf("GetRelativePath = %q, %v; want Docs/Reports/a.txt", rel, err)
	}
	if got := w.GetAbsolutePath("Docs/Reports/a.txt"); got != abs {
		t.Fatalf("GetAbsolutePath = %q, want %q", got, abs)
	}
}
