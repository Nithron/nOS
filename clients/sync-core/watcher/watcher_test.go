package watcher

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// A file written right after its folders are made is seen (the folders are
// watched only once they exist, so it would be missed otherwise).
func TestNewFolderContentsAreSeen(t *testing.T) {
	root := t.TempDir()
	w, err := New(DefaultConfig(root), zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Stop() }()

	file := filepath.Join(root, "notes", "2026", "todo.txt")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(10 * time.Second)
	for {
		select {
		case ev := <-w.Events():
			if ev.Path == file {
				return
			}
		case <-deadline:
			t.Fatal("no event for a file written right after its folders were made")
		}
	}
}

// A debounce timer that fires after Stop drops its event (it sent on the
// closed channel and the program panicked: seen in CI).
func TestStopWithPendingEvents(t *testing.T) {
	for i := 0; i < 50; i++ {
		cfg := DefaultConfig(t.TempDir())
		cfg.DebounceTime = time.Millisecond
		w, err := New(cfg, zerolog.Nop())
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Start(); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < 20; j++ {
			w.debounce(Event{Path: filepath.Join(cfg.RootPath, "f", string(rune('a'+j))), Op: OpWrite, Timestamp: time.Now()})
		}
		_ = w.Stop()
		w.debounce(Event{Path: "late", Op: OpWrite}) // after Stop: ignored
		time.Sleep(3 * time.Millisecond)             // any timer left fires now
	}
}
