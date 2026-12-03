//go:build !windows

package server

import (
	"os"
	"path/filepath"
	"testing"
)

// fakeSnapshot makes <tmp>/share/.snapshots/20261203-180000-manual with
// docs/a.txt, photos/2026/p.jpg, a link to /etc and a link folder.
func fakeSnapshot(t *testing.T) (share, snap string) {
	t.Helper()
	share = filepath.Join(t.TempDir(), "share")
	snap = filepath.Join(share, ".snapshots", "20261203-180000-manual")
	for _, d := range []string{"docs", "photos/2026"} {
		if err := os.MkdirAll(filepath.Join(snap, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(share, 0o775|os.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	for p, c := range map[string]string{"docs/a.txt": "version from the snapshot", "photos/2026/p.jpg": "jpeg"} {
		if err := os.WriteFile(filepath.Join(snap, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Symlink("/etc", filepath.Join(snap, "etc-link"))
	_ = os.Symlink("/etc", filepath.Join(snap, "docs", "inner-link"))
	return share, snap
}

func TestListSnapshotDir(t *testing.T) {
	_, snap := fakeSnapshot(t)
	es, err := listSnapshotDir(snap, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 3 || es[0].Name != "docs" || !es[0].Dir || es[1].Name != "photos" || es[2].Name != "etc-link" || !es[2].Link || es[2].Dir {
		t.Fatalf("root: %+v", es)
	}
	if es, err := listSnapshotDir(snap, "photos/2026"); err != nil || len(es) != 1 || es[0].Name != "p.jpg" || es[0].Size != 4 {
		t.Fatalf("photos/2026: %+v %v", es, err)
	}
	for _, bad := range []string{"../..", "docs/../../x", "etc-link", "docs/inner-link"} {
		if _, err := listSnapshotDir(snap, bad); err == nil {
			t.Errorf("%q: listed", bad)
		}
	}
	for _, bad := range []string{"/etc", filepath.Join(snap, "..", "..", ".snapshots", "x"), filepath.Dir(snap) + "/x/../20261203-180000-manual"} {
		if _, err := listSnapshotDir(bad, ""); err == nil {
			t.Errorf("snapshot %q: listed", bad)
		}
	}
}

func TestRestoreFromSnapshotIntoANewFolder(t *testing.T) {
	share, snap := fakeSnapshot(t)
	// The share's current file isn't touched.
	if err := os.MkdirAll(filepath.Join(share, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(share, "docs", "a.txt"), []byte("current"), 0o644); err != nil {
		t.Fatal(err)
	}
	folder, err := restoreFromSnapshot(snap, []string{"docs/a.txt", "photos", "etc-link"})
	if err != nil {
		t.Fatal(err)
	}
	if folder != "Restored from snapshot 2026-12-03 18-00-00 UTC" {
		t.Fatalf("folder %q", folder)
	}
	dest := filepath.Join(share, folder)
	if b, _ := os.ReadFile(filepath.Join(dest, "docs", "a.txt")); string(b) != "version from the snapshot" {
		t.Fatalf("restored a.txt: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "photos", "2026", "p.jpg")); string(b) != "jpeg" {
		t.Fatalf("restored folder: %q", b)
	}
	if target, err := os.Readlink(filepath.Join(dest, "etc-link")); err != nil || target != "/etc" {
		t.Fatalf("a link is restored as a link: %q %v", target, err)
	}
	if b, _ := os.ReadFile(filepath.Join(share, "docs", "a.txt")); string(b) != "current" {
		t.Fatalf("the share's file was changed: %q", b)
	}
	// The folders made here take the share's mode; the top one too.
	for _, d := range []string{dest, filepath.Join(dest, "docs")} {
		if fi, _ := os.Stat(d); fi.Mode().Perm() != 0o775 || fi.Mode()&os.ModeSetgid == 0 {
			t.Errorf("%s: mode %v", d, fi.Mode().Perm())
		}
	}
	// Again: a new folder, nothing replaced.
	if again, err := restoreFromSnapshot(snap, []string{"docs/a.txt"}); err != nil || again != folder+" (2)" {
		t.Fatalf("second restore: %q %v", again, err)
	}
	// All or nothing: a copy that fails after another one worked leaves no
	// folder behind (an unreadable file; as root it would be readable).
	if os.Geteuid() != 0 {
		unreadable := filepath.Join(snap, "photos", "2026", "p.jpg")
		if err := os.Chmod(unreadable, 0); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Chmod(unreadable, 0o644) }()
		if _, err := restoreFromSnapshot(snap, []string{"docs/a.txt", "photos"}); err == nil {
			t.Fatal("an unreadable file: restored")
		}
		if _, err := os.Stat(filepath.Join(share, folder+" (3)")); !os.IsNotExist(err) {
			t.Fatalf("a failed restore left its folder: %v", err)
		}
	}
	for _, bad := range [][]string{{""}, {"/"}, {"../x"}, {"docs/inner-link/passwd"}, {}} {
		if _, err := restoreFromSnapshot(snap, bad); err == nil {
			t.Errorf("%q: restored", bad)
		}
	}
}
