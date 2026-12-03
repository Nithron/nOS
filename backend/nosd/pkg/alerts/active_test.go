package alerts

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

type sent struct {
	mu   sync.Mutex
	msgs []NotificationMessage
	fail int // fail this many sends first
}

func (s *sent) send(_ *NotificationChannel, m NotificationMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail > 0 {
		s.fail--
		return errors.New("smtp: connection refused")
	}
	s.msgs = append(s.msgs, m)
	return nil
}

func (s *sent) titles() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var t []string
	for _, m := range s.msgs {
		t = append(t, m.Title)
	}
	return t
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal(what)
}

func newTestEngine(t *testing.T, dir string) (*Engine, *sent) {
	t.Helper()
	e := NewEngine(zerolog.Nop(), dir, nil, nil)
	s := &sent{}
	e.send = s.send
	_ = e.loadConfig() // as Start does
	e.mu.Lock()
	e.loadStateLocked()
	e.mu.Unlock()
	return e, s
}

func addChannel(t *testing.T, e *Engine, name string) string {
	t.Helper()
	ch := &NotificationChannel{Name: name, Type: "webhook", Enabled: true, Config: map[string]interface{}{"url": "http://127.0.0.1:1/"}}
	if err := e.CreateChannel(ch); err != nil {
		t.Fatal(err)
	}
	return ch.ID
}

// An alert notifies when it opens, when it gets worse and when it is
// resolved; not while it stays the same. It survives a restart.
func TestRaiseAndResolve(t *testing.T) {
	dir := t.TempDir()
	e, s := newTestEngine(t, dir)
	addChannel(t, e, "hook")

	e.Raise(KindPoolSpace, "tank", SeverityWarning, "Pool tank is 87 % full", "87 % used")
	e.Raise(KindPoolSpace, "tank", SeverityWarning, "Pool tank is 88 % full", "88 % used")
	waitFor(t, "the first notice", func() bool { return len(s.titles()) == 1 })
	e.Raise(KindPoolSpace, "tank", SeverityCritical, "Pool tank is 96 % full", "96 % used")
	waitFor(t, "the worse notice", func() bool { return len(s.titles()) == 2 })
	if a := e.ActiveAlerts(); len(a) != 1 || a[0].Severity != SeverityCritical || a[0].Detail != "96 % used" {
		t.Fatalf("active: %+v", a)
	}

	// A restart keeps the open alert, and raising it again stays quiet.
	e2, s2 := newTestEngine(t, dir)
	e2.channels = e.channels
	if a := e2.ActiveAlerts(); len(a) != 1 {
		t.Fatalf("after a restart: %+v", a)
	}
	e2.Raise(KindPoolSpace, "tank", SeverityCritical, "Pool tank is 96 % full", "96 % used")
	e2.Resolve(KindPoolSpace, "tank", "80 % used")
	e2.Resolve(KindPoolSpace, "tank", "80 % used")
	waitFor(t, "the resolution", func() bool { return len(s2.titles()) == 1 })
	time.Sleep(20 * time.Millisecond)
	if got := s2.titles(); len(got) != 1 || got[0] != "Resolved: Pool tank is 96 % full" {
		t.Fatalf("after a restart: %v", got)
	}
	if len(e2.ActiveAlerts()) != 0 || len(e2.OpenKeys(KindPoolSpace)) != 0 {
		t.Fatal("still open")
	}
	evs := e2.ListEvents(10)
	if len(evs) < 3 || evs[0].State != "resolved" || evs[0].Kind != KindPoolSpace || evs[0].Key != "tank" {
		t.Fatalf("events: %+v", evs)
	}
}

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	e, s := newTestEngine(t, dir)
	addChannel(t, e, "hook")
	e.Raise(KindSigninsFailed, "203.0.113.9", SeverityWarning, "Failed sign-ins", "")
	set := DefaultSettings()
	set.Off = []string{KindSigninsFailed}
	if err := e.SetSettings(set); err != nil {
		t.Fatal(err)
	}
	if len(e.ActiveAlerts()) != 0 {
		t.Fatal("a kind turned off kept its open alert")
	}
	e.Raise(KindSigninsFailed, "203.0.113.9", SeverityWarning, "Failed sign-ins", "")
	if len(e.ActiveAlerts()) != 0 {
		t.Fatal("a kind turned off was raised")
	}
	waitFor(t, "the first notice only", func() bool { return len(s.titles()) == 1 })
	e2, _ := newTestEngine(t, dir)
	if got := e2.GetSettings(); len(got.Off) != 1 || got.SpaceWarning != 85 {
		t.Fatalf("settings after a restart: %+v", got)
	}
	for _, bad := range []Settings{
		{SpaceWarning: 90, SpaceCritical: 80, SigninFailures: 10, SigninWindow: 15},
		{SpaceWarning: 85, SpaceCritical: 95, SigninFailures: 1, SigninWindow: 15},
		{Off: []string{"cpu"}, SpaceWarning: 85, SpaceCritical: 95, SigninFailures: 10, SigninWindow: 15},
	} {
		if e.SetSettings(bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

// A failed send is tried again; the channel keeps its last result.
func TestQueueRetries(t *testing.T) {
	e, s := newTestEngine(t, t.TempDir())
	e.retryDelays = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	id := addChannel(t, e, "hook")
	s.fail = 2
	e.Raise(KindBackupFailed, "nightly", SeverityCritical, "Backup failed", "")
	waitFor(t, "the third try", func() bool { return len(s.titles()) == 1 })
	waitFor(t, "the result kept", func() bool {
		c, _ := e.GetChannel(id)
		return c.LastUsed != nil && c.LastError == ""
	})
	s.fail = 10
	e.Raise(KindBackupFailed, "weekly", SeverityCritical, "Backup failed", "")
	waitFor(t, "the error kept", func() bool {
		c, _ := e.GetChannel(id)
		return c.LastError == "smtp: connection refused"
	})
}

func TestQuietHoursHoldAndRateLimit(t *testing.T) {
	loc := time.FixedZone("x", 0)
	qh := &QuietHours{Enabled: true, StartTime: "22:00", EndTime: "07:00"}
	for at, want := range map[string]string{
		"2026-12-03T23:30:00Z": "2026-12-04T07:00:00Z",
		"2026-12-04T06:59:00Z": "2026-12-04T07:00:00Z",
		"2026-12-04T12:00:00Z": "",
	} {
		now, _ := time.ParseInLocation(time.RFC3339, at, loc)
		until, quiet := quietUntil(qh, now.In(loc))
		got := ""
		if quiet {
			got = until.UTC().Format(time.RFC3339)
		}
		if got != want {
			t.Errorf("%s: %q, want %q", at, got, want)
		}
	}
	e, _ := newTestEngine(t, t.TempDir())
	ch := &NotificationChannel{ID: "c", RateLimit: 2}
	now := time.Now()
	if !e.allowSend(ch, now) || !e.allowSend(ch, now.Add(time.Minute)) || e.allowSend(ch, now.Add(2*time.Minute)) {
		t.Fatal("two an hour")
	}
	if !e.allowSend(ch, now.Add(61*time.Minute)) {
		t.Fatal("the hour passed")
	}
}
