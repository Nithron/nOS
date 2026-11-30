package ratelimit

import (
	"path/filepath"
	"testing"
	"time"
)

// The router counts and main flushes at shutdown: one store per file, so the
// flush saves the live counts (pre-v1 #32: main's own store, loaded at
// startup, was saved over them).
func TestOpenSharesOneStorePerFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ratelimit.json")
	router, mainStore := Open(path), Open(path)
	if router != mainStore {
		t.Fatal("two stores for one file")
	}
	router.Fail("login:ip:192.0.2.1", time.Hour)
	if err := mainStore.Flush(); err != nil {
		t.Fatal(err)
	}
	// After a restart, the failure is still counted.
	again := New(path)
	if blocked, _ := again.Blocked("login:ip:192.0.2.1", 1, time.Hour); !blocked {
		t.Fatal("the count was lost across a restart")
	}
	if Open(filepath.Join(t.TempDir(), "other.json")) == router {
		t.Fatal("another file shares the store")
	}
}
