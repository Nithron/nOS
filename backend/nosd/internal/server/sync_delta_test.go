package server

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestApplyDelta(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(target, []byte("hello brave world"), 0o640); err != nil {
		t.Fatal(err)
	}
	want := []byte("hello new world!")
	sum := sha256.Sum256(want)
	ops := []DeltaOp{{Offset: 0, Size: 6}, {Data: []byte("new")}, {Offset: 11, Size: 6}, {Data: []byte("!")}}
	n, err := applyDelta(target, ops, sum[:])
	if err != nil || n != int64(len(want)) {
		t.Fatalf("apply: %d %v", n, err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != string(want) {
		t.Fatalf("got %q", got)
	}
	if fi, _ := os.Stat(target); fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}

	// A result that doesn't hash right changes nothing.
	wrong := sha256.Sum256([]byte("something else"))
	if _, err := applyDelta(target, []DeltaOp{{Data: []byte("x")}}, wrong[:]); !errors.Is(err, errDeltaMismatch) {
		t.Fatalf("mismatch: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != string(want) {
		t.Fatalf("file changed on a mismatch: %q", got)
	}
	// Copies outside the current file are refused.
	for _, bad := range [][]DeltaOp{{{Offset: 10, Size: 100}}, {{Offset: -1, Size: 2}}, {{Offset: 0, Size: 0}}} {
		if _, err := applyDelta(target, bad, sum[:]); err == nil || errors.Is(err, errDeltaMismatch) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	// No temporary files are left behind.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("left behind: %v", entries)
	}
	if _, err := applyDelta(filepath.Join(dir, "missing"), ops, sum[:]); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing base: %v", err)
	}
}

// The result is written into the file itself: it keeps its inode, so its
// owner, group and POSIX ACLs, which nosd (running as nos) could not set on
// a new file (pre-v1 #36: a new file renamed over it became nos:nos).
func TestApplyDeltaKeepsTheFile(t *testing.T) {
	target := filepath.Join(t.TempDir(), "doc.txt")
	if err := os.WriteFile(target, []byte("0123456789abcdefghij"), 0o640); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(target)
	want := []byte("abcdefXY") // shorter than the old file
	sum := sha256.Sum256(want)
	if _, err := applyDelta(target, []DeltaOp{{Offset: 10, Size: 6}, {Data: []byte("XY")}}, sum[:]); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(target)
	if !os.SameFile(before, after) {
		t.Error("the file was replaced by a new one")
	}
	if after.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, want 0640", after.Mode().Perm())
	}
	if got, _ := os.ReadFile(target); string(got) != string(want) {
		t.Errorf("content %q, want %q", got, want)
	}
}

// A delta can't make a file bigger than the old one plus the new bytes it
// carries: copying the same range again and again would fill the disk from a
// small request (pre-v1 #36). The client then uploads the whole file.
func TestApplyDeltaCapsTheResult(t *testing.T) {
	target := filepath.Join(t.TempDir(), "big.bin")
	base := []byte("0123456789")
	if err := os.WriteFile(target, base, 0o644); err != nil {
		t.Fatal(err)
	}
	ops := []DeltaOp{{Offset: 0, Size: 10}, {Offset: 0, Size: 10}, {Data: []byte("x")}}
	sum := sha256.Sum256([]byte("01234567890123456789x"))
	if _, err := applyDelta(target, ops, sum[:]); !errors.Is(err, errDeltaTooLarge) {
		t.Fatalf("err %v, want errDeltaTooLarge", err)
	}
	if got, _ := os.ReadFile(target); string(got) != string(base) {
		t.Errorf("the file changed: %q", got)
	}
	// Up to the old size plus the new bytes is fine.
	ok := []DeltaOp{{Offset: 5, Size: 5}, {Offset: 0, Size: 5}, {Data: []byte("x")}}
	sum = sha256.Sum256([]byte("5678901234x"))
	if _, err := applyDelta(target, ok, sum[:]); err != nil {
		t.Fatal(err)
	}
}

// A delta names the server version it was made against; if the file changed
// since, it is refused (412) and the client keeps its version as a conflict
// copy (pre-v1 #70: it was applied over the other device's change).
func TestDeltaBaseMustBeTheServersVersion(t *testing.T) {
	target := filepath.Join(t.TempDir(), "doc.txt")
	if err := os.WriteFile(target, []byte("server v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	v2 := sha256.Sum256([]byte("server v2"))
	v1 := sha256.Sum256([]byte("server v1"))
	if !deltaBaseMatches(sha256File, target, "") {
		t.Error("no base named: refused")
	}
	if !deltaBaseMatches(sha256File, target, fmt.Sprintf("%x", v2)) {
		t.Error("the current version: refused")
	}
	if deltaBaseMatches(sha256File, target, fmt.Sprintf("%x", v1)) {
		t.Error("an older version: accepted")
	}
}

// A delta is checked and applied under the file's write lock, the one
// WebDAV's checked writes take (pre-v1 found 139): it waits for a write in
// progress, and then sees that write's version, not the one it read before.
func TestDeltaWaitsForTheFilesWriteLock(t *testing.T) {
	share := t.TempDir()
	target := filepath.Join(share, "doc.txt")
	if err := os.WriteFile(target, []byte("server v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	v1 := sha256.Sum256([]byte("server v1"))
	want := sha256.Sum256([]byte("server v1, edited"))
	req := DeltaUploadRequest{
		Path:       "doc.txt",
		BaseSHA256: fmt.Sprintf("%x", v1),
		Ops:        []DeltaOp{{Offset: 0, Size: 9}, {Data: []byte(", edited")}},
	}
	locks := &pathLocks{}
	release := locks.lock(target) // a checked PUT in progress
	done := make(chan error, 1)
	go func() {
		_, err := applyDeltaLocked(locks, sha256File, share, target, req, want[:])
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the delta didn't wait for the write in progress: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	// The PUT writes another version, then lets go.
	if err := os.WriteFile(target, []byte("other device"), 0o644); err != nil {
		t.Fatal(err)
	}
	release()
	if err := <-done; !errors.Is(err, errDeltaBaseChanged) {
		t.Fatalf("applied over the other write: %v", err)
	}
	if b, _ := os.ReadFile(target); string(b) != "other device" {
		t.Fatalf("file: %q", b)
	}

	// Nothing in the way: applied.
	if err := os.WriteFile(target, []byte("server v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := applyDeltaLocked(locks, sha256File, share, target, req, want[:]); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "server v1, edited" {
		t.Fatalf("file: %q", b)
	}
}
