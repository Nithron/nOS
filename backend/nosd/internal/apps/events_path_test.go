package apps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nos/backend/nosd/pkg/apps"
)

// App events go to the configured event log, the one the dashboard reads
// (pre-v1 #29).
func TestEventsGoToTheConfiguredLog(t *testing.T) {
	dir := t.TempDir()
	events := filepath.Join(dir, "var", "events.jsonl")
	m, err := NewManager(&Config{StateFile: filepath.Join(dir, "etc", "apps.json"), EventsPath: events})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.eventLogger.LogEvent(apps.Event{ID: "x", Type: "app.start", AppID: "whoami"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(events)
	if err != nil || !strings.Contains(string(b), `"app_id":"whoami"`) {
		t.Fatalf("event log: %v %s", err, b)
	}
	if _, err := os.Stat(filepath.Join(dir, "etc", "events.jsonl")); err == nil {
		t.Fatal("an event log was written beside the state file too")
	}
}
