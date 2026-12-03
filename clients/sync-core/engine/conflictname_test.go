package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A second conflict on a file within the same second gets its own copy
// (pre-v1 #90: the same name, so the second copy replaced the first).
func TestConflictCopiesDoNotCollide(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 3, 18, 5, 0, 0, time.Local)
	first := freeConflictName(dir, "notes/plan.txt", at)
	if first != "notes/plan (Conflict 2026-12-03 18-05-00).txt" {
		t.Fatalf("first: %q", first)
	}
	if err := os.MkdirAll(filepath.Join(dir, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(first)), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := freeConflictName(dir, "notes/plan.txt", at)
	if second != "notes/plan (Conflict 2026-12-03 18-05-00 2).txt" {
		t.Fatalf("second: %q", second)
	}
}
