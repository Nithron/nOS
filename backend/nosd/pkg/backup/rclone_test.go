package backup

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// An rclone destination (F-10 part c): set up through nos-agent with no
// secret kept here; snapshots go as streams, increments until nine follow
// one another, then a whole one; a snapshot comes back through its chain.
func TestRcloneDestination(t *testing.T) {
	dir := t.TempDir()
	agent := &fakeAgent{statuses: []SendStatus{{State: "succeeded"}}}
	s := NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), agent)
	r := NewReplicator(zerolog.Nop(), filepath.Join(dir, "dest.json"), filepath.Join(dir, "keys"), s.GetJobManager())
	r.Connect(agent, s.ListSnapshots)
	r.SetMarker(s.MarkReplicated)
	r.SetStreamMarker(s.MarkStream)
	r.pollEvery = time.Millisecond
	d := &Destination{Name: "cloud", Type: "rclone", Backend: "s3", RemotePath: "nos-backups/office", Params: map[string]string{"secret_access_key": "s3cret"}, Enabled: true}
	if err := r.CreateDestination(d); err != nil {
		t.Fatal(err)
	}
	if d.Recovery == "" || d.RemoteName == "" {
		t.Fatalf("created: %+v", d)
	}
	stored := r.ListDestinations()[0]
	if stored.Params != nil || stored.Recovery != "" || stored.Provider != "" || stored.RecoveryGivenAt == nil {
		t.Fatalf("a secret kept here, or no date: %+v", stored)
	}
	// Nothing goes there until the recovery text is said to be saved.
	if _, err := r.Replicate(stored.ID, "x", ""); !errors.Is(err, ErrRecoveryNotConfirmed) {
		t.Fatalf("sent before the recovery was saved: %v", err)
	}
	if _, err := r.ConfirmRecovery(stored.ID); err != nil {
		t.Fatal(err)
	}
	// A change keeps what names the remote and the confirmation.
	if err := r.UpdateDestination(stored.ID, &Destination{Name: "cloud 2", Type: "rclone", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.GetDestination(stored.ID); got.RemoteName != d.RemoteName || got.RemotePath != "nos-backups/office" || !got.RecoveryConfirmed || got.Name != "cloud 2" {
		t.Fatalf("after a change: %+v", got)
	}
	if err := r.UpdateDestination(stored.ID, &Destination{Name: "x", Type: "local", Path: "/mnt/x", Enabled: true}); err == nil {
		t.Fatal("a cloud destination became a local one")
	}
	stored, _ = r.GetDestination(stored.ID)
	t0 := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	var ids []string
	for i := 0; i < 11; i++ {
		name := fmt.Sprintf("2026120%d-18000%d-daily", 1, i%10)
		if i >= 10 {
			name = "20261202-180010-daily"
		}
		ids = append(ids, s.AddSnapshot("/srv/pool/family", name, t0.Add(time.Duration(i)*time.Hour), "daily").ID)
	}
	for i, id := range ids {
		job, _ := r.Replicate(stored.ID, id, "")
		if j := waitJob(t, s.GetJobManager(), job.ID); j.State != JobStateSucceeded {
			t.Fatalf("send %d: %+v", i, j)
		}
	}
	for i, req := range agent.rsent {
		whole := req.Parent == ""
		if want := i == 0 || i == 10; whole != want {
			t.Errorf("send %d whole=%v, want %v", i, whole, want)
		}
		if req.Share != "family" || req.Remote != d.RemoteName {
			t.Errorf("send %d: %+v", i, req)
		}
	}

	rs := NewRestorer(zerolog.Nop(), agent, s.GetJobManager(), s, r)
	rs.poll = time.Millisecond
	agent.streams = []RcloneStream{
		{Share: "family", Name: "20261201-180000-daily", File: "20261201-180000-daily.full.btrfs"},
		{Share: "family", Name: "20261201-180001-daily", File: "20261201-180001-daily.from-20261201-180000-daily.btrfs", Parent: "20261201-180000-daily"},
		{Share: "family", Name: "20261201-180002-daily", File: "20261201-180002-daily.from-20261201-180001-daily.btrfs", Parent: "20261201-180001-daily"},
	}
	job, err := rs.Fetch(stored.ID, "family", "20261201-180002-daily", "/srv/pool/other")
	if err == nil {
		t.Fatalf("fetched into another share: %+v", job)
	}
	job, err = rs.Fetch(stored.ID, "family", "20261201-180002-daily", "/srv/pool/family")
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, s.GetJobManager(), job.ID); j.State != JobStateSucceeded {
		t.Fatalf("fetch: %+v", j)
	}
	got := agent.rreceived[0].Files
	if len(got) != 3 || got[0] != "20261201-180000-daily.full.btrfs" || got[2] != "20261201-180002-daily.from-20261201-180001-daily.btrfs" {
		t.Fatalf("chain: %v", got)
	}
	if _, err := streamChain(agent.streams[1:], "family", "20261201-180002-daily"); err == nil {
		t.Fatal("a chain without its whole stream")
	}
}

// A destination that can't be reached is refused at once, and its remote
// goes again; an empty or missing folder is fine.
func TestRcloneDestinationChecked(t *testing.T) {
	dir := t.TempDir()
	agent := &fakeAgent{listErr: errors.New(`agent http 502: {"error":"rclone lsf: AccessDenied: Access Denied"}`)}
	s := NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), agent)
	r := NewReplicator(zerolog.Nop(), filepath.Join(dir, "dest.json"), filepath.Join(dir, "keys"), s.GetJobManager())
	r.Connect(agent, s.ListSnapshots)
	err := r.CreateDestination(&Destination{Name: "cloud", Type: "rclone", Backend: "s3", RemotePath: "b/x", Enabled: true})
	if err == nil || !strings.Contains(err.Error(), "Access Denied") || len(agent.deletedRemotes) != 1 || len(r.ListDestinations()) != 0 {
		t.Fatalf("bad key: %v %v %d", err, agent.deletedRemotes, len(r.ListDestinations()))
	}
	agent.listErr = errors.New(`agent http 502: {"error":"rclone lsf: directory not found"}`)
	if err := r.CreateDestination(&Destination{Name: "cloud", Type: "rclone", Backend: "s3", RemotePath: "b/x", Enabled: true}); err != nil {
		t.Fatalf("a missing folder: %v", err)
	}
}

func TestRcloneFailureKind(t *testing.T) {
	for msg, want := range map[string]string{
		"rclone lsf: AccessDenied: Access Denied. status code: 403":                      "credentials",
		"rclone lsf: InvalidAccessKeyId: The access key ID you provided does not exist":  "credentials",
		"couldn't connect SSH: ssh: handshake failed: ssh: unable to authenticate":       "credentials",
		`Get "https://dav.example.com/": dial tcp: lookup dav.example.com: no such host`: "endpoint",
		"dial tcp 127.0.0.1:9100: connect: connection refused":                           "endpoint",
		"the SFTP server's host key could not be read from 10.0.0.9 port 22":             "endpoint",
		"directory is not empty": "",
	} {
		if got := rcloneFailureKind(msg); got != want {
			t.Errorf("%q: %q, want %q", msg, got, want)
		}
	}
	if h, p := rcloneDisplay("webdav", map[string]string{"url": "https://cloud.example.com/remote.php/dav/files/alex", "vendor": "nextcloud"}); h != "cloud.example.com" || p != "nextcloud" {
		t.Fatalf("webdav: %s %s", h, p)
	}
}

func TestRcloneDestinationDeleted(t *testing.T) {
	dir := t.TempDir()
	agent := &fakeAgent{}
	s := NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), agent)
	r := NewReplicator(zerolog.Nop(), filepath.Join(dir, "dest.json"), filepath.Join(dir, "keys"), s.GetJobManager())
	r.Connect(agent, s.ListSnapshots)
	d := &Destination{Name: "cloud", Type: "rclone", Backend: "b2", RemotePath: "bucket/nos", Enabled: true}
	if err := r.CreateDestination(d); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteDestination(d.ID); err != nil || len(agent.deletedRemotes) != 1 || agent.deletedRemotes[0] != d.RemoteName {
		t.Fatalf("%v %v", err, agent.deletedRemotes)
	}
}
