//go:build linux

package sync

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Opening a share's file resolves every part of the path inside the share
// at the moment of opening (pre-v1 found 136: a link swapped in after the
// check was followed out of the share).
func TestOpenInShare(t *testing.T) {
	dir := t.TempDir()
	share := filepath.Join(dir, "share")
	secret := filepath.Join(dir, "secret.txt")
	if err := os.MkdirAll(filepath.Join(share, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secret, []byte("nosd's"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(share, "docs", "a.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := OpenInShare(share, "docs/a.txt", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("a plain file: %v", err)
	}
	f.Close()

	// A link inside the share to a file in the share is fine.
	if err := os.Symlink("a.txt", filepath.Join(share, "docs", "same.txt")); err != nil {
		t.Fatal(err)
	}
	if f, err := OpenInShare(share, "docs/same.txt", os.O_RDONLY, 0); err != nil {
		t.Fatalf("a link inside the share: %v", err)
	} else {
		f.Close()
	}

	// The last part swapped for a link out of the share.
	if err := os.Symlink(secret, filepath.Join(share, "docs", "out.txt")); err != nil {
		t.Fatal(err)
	}
	// (ResolveInShare refuses this one by itself; OpenInShare must too.)
	if _, err := OpenInShare(share, "docs/out.txt", os.O_RDONLY, 0); err == nil {
		t.Fatal("a link out of the share was opened")
	}

	// A folder on the path swapped for a link out, after the check: the
	// open itself must refuse it.
	outDir := filepath.Join(dir, "elsewhere")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "b.txt"), []byte("not the share's"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outDir, filepath.Join(share, "sub")); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenInShare(share, "sub/b.txt", os.O_RDWR, 0); err == nil {
		t.Fatal("a folder link out of the share was followed")
	}
	if _, err := OpenInShare(share, "../secret.txt", os.O_RDONLY, 0); err == nil {
		t.Fatal(`".." left the share`)
	}

	// The check passed, then the folder became a link out: the open itself
	// (openat2, RESOLVE_BENEATH) refuses it.
	if _, err := openBeneath(share, "sub/b.txt", filepath.Join(share, "sub/b.txt"), os.O_RDWR, 0); !errors.Is(err, ErrOutsideShare) {
		t.Fatalf("after the check, a folder link out: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(outDir, "b.txt")); string(b) != "not the share's" {
		t.Fatal("the file outside was changed")
	}
}
