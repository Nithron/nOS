package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"nos/backend/nosd/internal/shares"
)

// The snapshot dialogs offer the shares whose folder is a Btrfs subvolume,
// by name, with the path the snapshot API takes (pre-v1 #95: they offered
// "@", "@home", "@var" and "@log", which nos-agent refuses).
func TestSnapshotTargets(t *testing.T) {
	dir := t.TempDir()
	store, err := shares.NewStore(filepath.Join(dir, "shares.json"))
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{}
	for _, name := range []string{"photos", "Docs", "plain"} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o750); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Create(shares.Share{Name: name, Path: p}); err != nil {
			t.Fatal(err)
		}
		paths[name] = p
	}
	old := isSubvolume
	t.Cleanup(func() { isSubvolume = old })
	isSubvolume = func(p string) bool { return p != paths["plain"] }

	got := snapshotTargets(store)
	b, _ := json.Marshal(got)
	if len(got) != 2 || got[0].Name != "Docs" || got[1].Name != "photos" ||
		got[0].Path != paths["Docs"] || got[0].Kind != "share" {
		t.Fatalf("targets: %s", b)
	}
	if out := snapshotTargets(nil); out == nil || len(out) != 0 {
		t.Fatalf("no store: %v", out)
	}
}

// On this machine a temporary folder is no subvolume (unless it is on
// Btrfs and a subvolume's root, which a fresh one isn't).
func TestBtrfsSubvolumeOfAPlainFolder(t *testing.T) {
	if btrfsSubvolume(filepath.Join(t.TempDir(), "x")) {
		t.Fatal("a missing folder is a subvolume")
	}
}

// On a Btrfs machine (this test's host may be one): a subvolume's root is
// one, a folder inside it isn't.
func TestBtrfsSubvolumeOnBtrfs(t *testing.T) {
	if !btrfsSubvolume("/") {
		t.Skip("/ is not a Btrfs subvolume here")
	}
	if btrfsSubvolume("/etc") {
		t.Fatal("/etc, a plain folder, counts as a subvolume")
	}
}
