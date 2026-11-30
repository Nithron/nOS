package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// The dashboard reads the events the apps manager writes, from the one
// path both use, and says what happened (pre-v1 #29: it read another file,
// and app events have no message field).
func TestRecentEventsFromTheAppLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	lines := `{"id":"a","type":"app.install.complete","app_id":"whoami","timestamp":"2026-11-30T10:00:00Z"}
{"id":"b","type":"app.rollback","app_id":"whoami","timestamp":"2026-11-30T10:05:00Z"}
{"id":"c","category":"system","message":"Pool pool1 created","level":"info","timestamp":"2026-11-30T10:06:00Z"}
`
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	old := EventsPath
	EventsPath = path
	t.Cleanup(func() { EventsPath = old })

	got := getRecentEvents(context.Background())
	if len(got) != 3 {
		t.Fatalf("events: %+v", got)
	}
	// Newest first.
	if got[0].Message != "Pool pool1 created" || got[0].Type != "system" {
		t.Errorf("a line with its own message: %+v", got[0])
	}
	if got[1].Message != "whoami: rolled back" || got[1].Type != "apps" || got[1].Severity != "warning" {
		t.Errorf("rollback: %+v", got[1])
	}
	if got[2].Message != "whoami: installed" || got[2].Severity != "info" || got[2].Timestamp != "2026-11-30T10:00:00Z" {
		t.Errorf("install: %+v", got[2])
	}

	EventsPath = filepath.Join(t.TempDir(), "none.jsonl")
	if got := getRecentEvents(context.Background()); len(got) != 0 {
		t.Errorf("no log, no events: %+v", got)
	}
}
