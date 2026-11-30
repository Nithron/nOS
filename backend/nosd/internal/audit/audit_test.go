package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, l *Log, action, user string, status int) {
	t.Helper()
	if err := l.Write(Entry{Actor: Actor{Username: user, Via: "session"}, Action: action, Status: status}); err != nil {
		t.Fatal(err)
	}
}

func TestChainHoldsAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	l := New(dir)
	write(t, l, "POST /api/v1/shares", "alice", 201)
	write(t, l, "DELETE /api/v1/users/{id}", "alice", 204)
	// A new process continues the chain.
	l2 := New(dir)
	write(t, l2, "auth.login", "bob", 401)
	if b, n, err := l2.Verify(); err != nil || b != nil || n != 3 {
		t.Fatalf("verify: %+v %d %v", b, n, err)
	}
	got, _ := l2.Find(Query{})
	if len(got) != 3 || got[0].Seq != 3 || got[0].Outcome != "failed" || got[2].Outcome != "ok" {
		t.Fatalf("entries: %+v", got)
	}
	if fi, _ := os.Stat(filepath.Join(dir, current)); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
}

func TestAnEditOrADeletionShows(t *testing.T) {
	dir := t.TempDir()
	l := New(dir)
	for i := 0; i < 4; i++ {
		write(t, l, "POST /api/v1/shares", "alice", 201)
	}
	path := filepath.Join(dir, current)
	orig, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(orig)), "\n")

	// An edit: alice becomes mallory in entry 2.
	edited := append([]string{}, lines...)
	edited[1] = strings.Replace(edited[1], "alice", "mallory", 1)
	_ = os.WriteFile(path, []byte(strings.Join(edited, "\n")+"\n"), 0o600)
	if b, _, _ := New(dir).Verify(); b == nil || b.Seq != 2 || !strings.Contains(b.Reason, "changed") {
		t.Fatalf("edit not found: %+v", b)
	}

	// A deletion: entry 3 is gone.
	deleted := append(append([]string{}, lines[:2]...), lines[3:]...)
	_ = os.WriteFile(path, []byte(strings.Join(deleted, "\n")+"\n"), 0o600)
	if b, _, _ := New(dir).Verify(); b == nil || b.Seq != 4 {
		t.Fatalf("deletion not found: %+v", b)
	}
}

func TestRotationKeepsTheChainAndRetentionPrunes(t *testing.T) {
	dir := t.TempDir()
	l := New(dir)
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return at }
	big := strings.Repeat("x", 2000)
	const n = 4500 // > 8 MB
	for i := 0; i < n; i++ {
		if err := l.Write(Entry{Actor: Actor{Via: "session"}, Action: "x", Detail: big, Status: 200}); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := l.files()
	if len(files) < 2 {
		t.Fatalf("not rotated: %v", files)
	}
	if b, got, _ := l.Verify(); b != nil || got != n {
		t.Fatalf("chain across files: %+v %d", b, got)
	}
	// A year and more later, after a restart, the old file goes.
	l = New(dir)
	l.now = func() time.Time { return at.AddDate(1, 1, 0) }
	_ = l.Write(Entry{Actor: Actor{Via: "session"}, Action: "y", Status: 200})
	got, _ := l.Find(Query{Text: "x"})
	if len(got) >= n {
		t.Fatalf("nothing pruned: %d old entries left", len(got))
	}
	if b, _, _ := l.Verify(); b != nil {
		t.Fatalf("chain after pruning: %+v", b)
	}
}

func TestFindFiltersAndPages(t *testing.T) {
	l := New(t.TempDir())
	write(t, l, "POST /api/v1/shares", "alice", 201)
	write(t, l, "auth.login", "bob", 401)
	write(t, l, "POST /api/v1/pools", "alice", 200)
	if got, _ := l.Find(Query{Text: "BOB"}); len(got) != 1 || got[0].Action != "auth.login" {
		t.Fatalf("text: %+v", got)
	}
	if got, _ := l.Find(Query{Before: 3, Limit: 1}); len(got) != 1 || got[0].Seq != 2 {
		t.Fatalf("paging: %+v", got)
	}
	if err := l.SetRetention(7); err == nil {
		t.Fatal("a retention under 30 days was accepted")
	}
}
