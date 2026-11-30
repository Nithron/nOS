package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func noExcludes(string) bool { return false }

// At start (and on resume), changes made while the app wasn't watching are
// queued: new and edited files go up, files deleted here are deleted on the
// server (pre-v1 #67: nothing looked, so they never synced).
func TestStartupScanQueuesWhatChangedWhileClosed(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	r.synced("same.txt", "unchanged")
	r.synced("edited.txt", "before")
	touched := r.synced("touched.txt", "same bytes")
	gone := r.synced("Docs/gone.txt", "bye")
	r.write("edited.txt", "after, longer")
	r.write("Docs/new.txt", "new")
	r.write("skip.tmp", "excluded")
	_ = os.Remove(gone)
	later := time.Now().Add(time.Hour)
	_ = os.Chtimes(touched, later, later) // newer time, same content: not sent

	r.e.scanShare("s", r.share, func(p string) bool { return strings.HasSuffix(p, ".tmp") })
	want := []string{"delete_remote Docs/gone.txt", "upload Docs/new.txt", "upload edited.txt"}
	if got := r.queued(); !reflect.DeepEqual(got, want) {
		t.Fatalf("queued %v, want %v", got, want)
	}
}

// A folder that is missing or empty while the database knows files in it
// is more likely an unmounted drive than everything deleted: nothing is
// deleted on the server.
func TestStartupScanDeletesNothingFromAMissingOrEmptyFolder(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	a := r.synced("a.txt", "a")
	b := r.synced("Docs/b.txt", "b")
	_ = os.Remove(a)
	_ = os.Remove(b)
	r.e.scanShare("s", r.share, noExcludes)
	if got := r.queued(); len(got) != 0 {
		t.Fatalf("an emptied folder queued %v", got)
	}
	r.e.scanShare("s", filepath.Join(r.share, "not-mounted"), noExcludes)
	if got := r.queued(); len(got) != 0 {
		t.Fatalf("a missing folder queued %v", got)
	}
}
