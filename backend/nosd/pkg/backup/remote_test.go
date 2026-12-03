package backup

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

func TestShareFolder(t *testing.T) {
	for in, want := range map[string]string{
		"/srv/pool/family": "family", "/srv/pool/My Photos": "My-Photos", "/srv/pool/.hidden": "s.hidden", "/": "-",
	} {
		if got := ShareFolder(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Replication (F-10 part b): into the share's folder on the destination,
// incremental from the newest snapshot already there, whole once more if
// that fails, and recorded; retention keeps that parent.
func TestReplicationIsIncrementalAndRecorded(t *testing.T) {
	dir := t.TempDir()
	agent := &fakeAgent{statuses: []SendStatus{{State: "succeeded"}}}
	s := NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), agent)
	r := NewReplicator(zerolog.Nop(), filepath.Join(dir, "dest.json"), filepath.Join(dir, "keys"), s.GetJobManager())
	r.Connect(agent, s.ListSnapshots)
	r.SetMarker(s.MarkReplicated)
	r.pollEvery = time.Millisecond
	if err := r.CreateDestination(&Destination{Name: "nas2", Type: "ssh", Host: "backup.lan", User: "nos", Path: "/backups", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	dest := r.ListDestinations()[0]
	t0 := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	a := s.AddSnapshot("/srv/pool/family", "20261201-180000-daily", t0, "daily")
	b := s.AddSnapshot("/srv/pool/family", "20261202-180000-daily", t0.Add(24*time.Hour), "daily")

	job, _ := r.Replicate(dest.ID, a.ID, "")
	if j := waitJob(t, s.GetJobManager(), job.ID); j.State != JobStateSucceeded || j.Incremental || j.WholeReason != "no earlier snapshot of this share was there" {
		t.Fatalf("first: %+v", j)
	}
	if got := agent.sent[0]; got.Path != "/backups/family" || got.Parent != "" {
		t.Fatalf("first send: %+v", got)
	}
	job, _ = r.Replicate(dest.ID, b.ID, "")
	if j := waitJob(t, s.GetJobManager(), job.ID); j.State != JobStateSucceeded || !j.Incremental || j.BaseSnapshot != a.ID {
		t.Fatalf("second: %+v", j)
	}
	if got := agent.sent[1]; got.Parent != a.Path {
		t.Fatalf("second send isn't incremental: %+v", got)
	}
	for _, sn := range s.ListSnapshots() {
		if !hasDest(sn, dest.ID) {
			t.Fatalf("not recorded: %+v", sn)
		}
	}
	// The parent stays through retention (min_keep 1 would drop it).
	snaps := s.ListSnapshots()
	keep := keepByRetention(snaps, RetentionPolicy{MinKeep: 1}, time.UTC)
	for id := range replicaParents(snaps) {
		keep[id] = true
	}
	if !keep[b.ID] || len(keep) != 1 {
		t.Fatalf("kept %v (the newest on the destination is %s)", keep, b.ID)
	}

	// An incremental send that fails is sent whole once more.
	c := s.AddSnapshot("/srv/pool/family", "20261203-180000-daily", t0.Add(48*time.Hour), "daily")
	agent.statuses = []SendStatus{{State: "failed", ExitStatus: 1}, {State: "succeeded"}}
	job, _ = r.Replicate(dest.ID, c.ID, "")
	if j := waitJob(t, s.GetJobManager(), job.ID); j.State != JobStateSucceeded || j.Incremental || j.WholeReason != "the earlier snapshot was no longer there" {
		t.Fatalf("fallback: %+v", j)
	}
	if n := len(agent.sent); agent.sent[n-2].Parent == "" || agent.sent[n-1].Parent != "" {
		t.Fatalf("fallback sends: %+v", agent.sent[n-2:])
	}
}

// Restore points are the destination's own snapshots (item 34), and one
// comes back as a local snapshot of its share.
func TestRemotePointsAndFetch(t *testing.T) {
	dir := t.TempDir()
	agent := &fakeAgent{statuses: []SendStatus{{State: "succeeded"}},
		remote: []RemoteSnapshot{{"family", "20261202-180000-daily"}, {"family", "20261201-180000-daily"}}}
	s := NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), agent)
	r := NewReplicator(zerolog.Nop(), filepath.Join(dir, "dest.json"), filepath.Join(dir, "keys"), s.GetJobManager())
	if err := r.CreateDestination(&Destination{Name: "usb", Type: "local", Path: "/mnt/usb/backups", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	dest := r.ListDestinations()[0]
	s.AddSnapshot("/srv/pool/family", "20261203-180000-daily", time.Now(), "daily")
	rs := NewRestorer(zerolog.Nop(), agent, s.GetJobManager(), s, r)
	rs.poll = time.Millisecond

	points, errs := rs.ListRemotePoints()
	if len(errs) != 0 || len(points) != 2 || points[0].Name != "20261202-180000-daily" || points[0].Subvolume != "/srv/pool/family" ||
		points[0].DestinationID != dest.ID || !points[0].Timestamp.Equal(time.Date(2026, 12, 2, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("points: %+v %v", points, errs)
	}
	job, err := rs.Fetch(dest.ID, "family", "20261201-180000-daily", "/srv/pool/family")
	if err != nil {
		t.Fatal(err)
	}
	j := waitJob(t, s.GetJobManager(), job.ID)
	if j.State != JobStateSucceeded || len(agent.received) != 1 || agent.received[0].Into != "/srv/pool/family" || agent.received[0].Path != "/mnt/usb/backups" {
		t.Fatalf("fetch: %+v %+v", j, agent.received)
	}
	got, ok := s.FindSnapshot(j.SnapshotID)
	if !ok || got.Path != "/srv/pool/family/.snapshots/20261201-180000-daily" {
		t.Fatalf("the fetched snapshot isn't listed: %+v", got)
	}
	if _, err := rs.Fetch(dest.ID, "media", "20261201-180000-daily", "/srv/pool/family"); err == nil {
		t.Fatal("another share's snapshot fetched into family")
	}
}
