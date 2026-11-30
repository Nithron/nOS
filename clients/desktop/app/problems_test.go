package app

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nos/clients/sync-core/db"
)

// The activity list reaches the window with the names it reads (pre-v1 #79:
// db.Activity had no JSON names, so every row came as "Failed" with no
// path).
func TestActivityJSONNames(t *testing.T) {
	b, err := json.Marshal(activityResponses([]db.Activity{{ID: 7, ShareID: "s", Path: "a.txt", Action: "upload", Status: "success", BytesTransferred: 3, CreatedAt: time.Unix(0, 0)}}))
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := json.Marshal(activityResponses([]db.Activity{{Action: "upload", Status: "error", Message: "upload failed with status 507: x"}}))
	if !strings.Contains(string(b2), `"reason":"nOS has no space left on this share."`) {
		t.Fatalf("a failed row without its plain reason: %s", b2)
	}
	for _, want := range []string{`"id":7`, `"path":"a.txt"`, `"status":"success"`, `"action":"upload"`, `"bytes_transferred":3`, `"created_at":`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("%s has no %s", b, want)
		}
	}
}

// "Show in folder" opens the folder that holds the file, and on macOS
// selects it; the path is one argument, never a shell's.
func TestRevealCommand(t *testing.T) {
	file := filepath.Join("sync", "docs", "My Files", "a b.txt")
	dir := filepath.Dir(file)
	cases := []struct {
		goos string
		want []string
	}{
		{"windows", []string{"explorer", dir}},
		{"darwin", []string{"open", "-R", file}},
		{"linux", []string{"xdg-open", dir}},
	}
	for _, c := range cases {
		name, args := revealCommand(c.goos, file, true)
		if got := append([]string{name}, args...); strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: %q, want %q", c.goos, got, c.want)
		}
	}
	// A file that isn't here (a case clash): its folder.
	if name, args := revealCommand("darwin", file, false); name != "open" || len(args) != 1 || args[0] != dir {
		t.Errorf("darwin, missing file: %s %q", name, args)
	}
}
