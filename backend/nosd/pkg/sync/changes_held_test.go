package sync

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
)

// Files the server can't list right now (unreadable, in a folder it can't
// read, over the size limit, newly excluded) are not deleted: they were
// reported as deletions, every client deleted its copy, and the clients then
// deleted the server's real file over WebDAV.
func TestChangesDoNotReportUnlistedFilesAsDeleted(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads files whatever their mode")
	}
	share := t.TempDir()
	cfg := DefaultChangeTrackerConfig()
	ct := NewChangeTracker(zerolog.Nop(), cfg)
	write := func(rel, content string) string {
		p := filepath.Join(share, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	unreadable := write("unreadable.txt", "x")
	write("locked/inside.txt", "y")
	big := write("grows.bin", "small")
	write("notes.draft", "z")
	gone := write("deleted.txt", "d")
	write("kept.txt", "k")

	first, err := ct.Changes(share, nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Now: one file unreadable, one folder unreadable, one file too large,
	// *.draft excluded, one file really deleted.
	// changed, so its cached hash doesn't count, then unreadable
	if err := os.WriteFile(unreadable, []byte("x, edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unreadable, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(share, "locked"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(share, "locked"), 0o755) })
	if err := os.WriteFile(big, make([]byte, 64), 0o644); err != nil {
		t.Fatal(err)
	}
	ct.maxFileSize = 32
	ct.excludePatterns = append(ct.excludePatterns, "*.draft")
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}

	second, err := ct.Changes(share, first.Next, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := changeTypes(second)
	for _, p := range []string{"unreadable.txt", "locked", "locked/inside.txt", "grows.bin", "notes.draft"} {
		if got[p] == ChangeTypeDelete {
			t.Errorf("%s reported deleted, but it is still there", p)
		}
	}
	if got["deleted.txt"] != ChangeTypeDelete {
		t.Errorf("a real deletion isn't reported: %v", got)
	}
	// The next cursor still knows them, so they aren't reported deleted (or
	// new) next time either.
	for _, p := range []string{"unreadable.txt", "locked/inside.txt", "grows.bin", "notes.draft"} {
		if _, ok := second.Next[p]; !ok {
			t.Errorf("%s dropped from the next cursor", p)
		}
	}
	if _, ok := second.Next["deleted.txt"]; ok {
		t.Error("a deleted file is still in the next cursor")
	}
}
