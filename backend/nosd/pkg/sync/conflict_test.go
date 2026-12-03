package sync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConflictStoreCapsADevice(t *testing.T) {
	s, err := NewConflictStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i := range maxOpenPerDevice {
		if _, _, err := s.Report(ConflictReport{ShareID: "s", DeviceID: "d", Path: fmt.Sprint(i), CopyPath: "c"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Report(ConflictReport{ShareID: "s", DeviceID: "d", Path: "one more", CopyPath: "c"}); !errors.Is(err, ErrTooManyConflicts) {
		t.Fatalf("over the cap: %v", err)
	}
	// An open one is still updated, and another device isn't affected.
	if _, created, err := s.Report(ConflictReport{ShareID: "s", DeviceID: "d", Path: "0", CopyPath: "c2"}); err != nil || created {
		t.Fatalf("update: %v %v", created, err)
	}
	if _, _, err := s.Report(ConflictReport{ShareID: "s", DeviceID: "e", Path: "x", CopyPath: "c"}); err != nil {
		t.Fatal(err)
	}
}

// A resolution that deleted the copy itself can race a sweep that saw the
// copy go; the resolution's own record wins.
func TestResolutionReplacesACopyRemovedClosure(t *testing.T) {
	dir := t.TempDir()
	s, err := NewConflictStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := s.Report(ConflictReport{ShareID: "s", DeviceID: "d", Path: "a", CopyPath: "a (Conflict)", CopySeen: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Sweep(func(*SyncConflict) (bool, bool) { return false, true }); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetConflict(c.ID); !got.Resolved || got.ResolvedBy != ResolvedByCopyRemoved {
		t.Fatalf("swept: %+v", got)
	}
	got, err := s.ResolveConflict(c.ID, ResolutionKeepLocal, "user:u")
	if err != nil || got.Resolution != ResolutionKeepLocal || got.ResolvedBy != "user:u" {
		t.Fatalf("resolution: %+v %v", got, err)
	}
	// A real resolution isn't replaced.
	if again, _ := s.ResolveConflict(c.ID, ResolutionKeepBoth, "user:v"); again.Resolution != ResolutionKeepLocal {
		t.Fatalf("replaced: %+v", again)
	}
	// It is kept on disk, privately, and loads back.
	if fi, err := os.Stat(filepath.Join(dir, "conflicts", "conflicts.json")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v %v", fi, err)
	}
	s2, err := NewConflictStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s2.GetConflict(c.ID); got.Resolution != ResolutionKeepLocal {
		t.Fatalf("reloaded: %+v", got)
	}
	// Resolved ones go after 30 days.
	s2.now = func() time.Time { return time.Now().Add(resolvedKeep + time.Hour) }
	if err := s2.Sweep(func(*SyncConflict) (bool, bool) { return true, true }); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.GetConflict(c.ID); err == nil {
		t.Fatal("an old resolved conflict was kept")
	}
}
