package backup

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

type fakeAgent struct {
	mu             sync.Mutex
	sent           []SendRequest
	deleted        []string
	statuses       []SendStatus
	nested         []string
	remote         []RemoteSnapshot
	received       []ReceiveRequest
	rsent          []RcloneSendRequest
	streams        []RcloneStream
	rreceived      []RcloneReceiveRequest
	listErr        error
	deletedRemotes []string
}

func (f *fakeAgent) CreateSnapshot(subvolume, tag string) (SnapshotInfo, error) {
	return SnapshotInfo{ID: "20261126-120000-" + tag, Path: subvolume + "/.snapshots/20261126-120000-" + tag, Subvolume: subvolume, CreatedAt: time.Now()}, nil
}
func (f *fakeAgent) DeleteSnapshot(s *Snapshot) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, s.AgentID)
	return nil
}
func (f *fakeAgent) RollbackSnapshot(*Snapshot, []string) (string, error) {
	return "20261126-120500-pre-rollback", nil
}
func (f *fakeAgent) NestedSubvolumes(string) ([]string, error)          { return f.nested, nil }
func (f *fakeAgent) ListRemote(RemoteRequest) ([]RemoteSnapshot, error) { return f.remote, nil }
func (f *fakeAgent) RcloneSetup(*Destination) (string, error)           { return "# recovery", nil }
func (f *fakeAgent) RcloneSend(req RcloneSendRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rsent = append(f.rsent, req)
	return nil
}
func (f *fakeAgent) RcloneList(string) ([]RcloneStream, error) { return f.streams, f.listErr }
func (f *fakeAgent) RcloneDelete(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedRemotes = append(f.deletedRemotes, name)
	return nil
}
func (f *fakeAgent) RcloneReceive(req RcloneReceiveRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rreceived = append(f.rreceived, req)
	return nil
}
func (f *fakeAgent) Receive(req ReceiveRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.received = append(f.received, req)
	return nil
}
func (f *fakeAgent) Send(req SendRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, req)
	return nil
}
func (f *fakeAgent) SendStatus(string) (SendStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.statuses[0]
	if len(f.statuses) > 1 {
		f.statuses = f.statuses[1:]
	}
	return st, nil
}

func waitJob(t *testing.T, jm *JobManager, id string) *BackupJob {
	t.Helper()
	for i := 0; i < 500; i++ {
		if j, ok := jm.GetJob(id); ok && (j.State == JobStateSucceeded || j.State == JobStateFailed) {
			return j
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return nil
}

func TestSnapshotThenReplicate(t *testing.T) {
	dir := t.TempDir()
	agent := &fakeAgent{statuses: []SendStatus{{State: "running", Log: []string{"At subvol x"}}, {State: "succeeded", Log: []string{"At subvol x"}}}}
	s := NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), agent)
	r := NewReplicator(zerolog.Nop(), filepath.Join(dir, "dest.json"), filepath.Join(dir, "keys"), s.GetJobManager())
	r.Connect(agent, s.ListSnapshots)
	r.pollEvery = time.Millisecond

	job, err := s.CreateSnapshot([]string{"/srv/shares/media"}, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, s.GetJobManager(), job.ID); j.State != JobStateSucceeded {
		t.Fatalf("snapshot job: %+v", j)
	}
	snaps := s.ListSnapshots()
	if len(snaps) != 1 || snaps[0].Path != "/srv/shares/media/.snapshots/20261126-120000-manual" || snaps[0].AgentID == "" {
		t.Fatalf("snapshots: %+v", snaps)
	}

	if err := r.CreateDestination(&Destination{Name: "nas2", Type: "ssh", Host: "backup.lan", User: "nos", Path: "/backups", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	dest := r.ListDestinations()[0]
	rjob, err := r.Replicate(dest.ID, snaps[0].ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, s.GetJobManager(), rjob.ID); j.State != JobStateSucceeded {
		t.Fatalf("replication: %+v", j)
	}
	if len(agent.sent) != 1 || agent.sent[0].Snapshot != snaps[0].Path || agent.sent[0].Target != "ssh" || agent.sent[0].Port != 22 {
		t.Fatalf("sent: %+v", agent.sent)
	}

	if err := s.DeleteSnapshot(snaps[0].ID); err != nil || len(agent.deleted) != 1 {
		t.Fatalf("delete: %v %v", err, agent.deleted)
	}
}

func TestDestinationValidation(t *testing.T) {
	r := NewReplicator(zerolog.Nop(), filepath.Join(t.TempDir(), "d.json"), t.TempDir(), NewJobManager(zerolog.Nop()))
	for _, d := range []Destination{
		{Name: "x", Type: "ssh", Host: "h", User: "u", Path: "/x; rm -rf /"},
		{Name: "x", Type: "ssh", Host: "-oProxyCommand=evil", User: "u", Path: "/x"},
		{Name: "x", Type: "local", Path: "../etc"},
		{Name: "x", Type: "rclone", RemoteName: "r", RemotePath: "p"},
	} {
		d := d
		if err := r.CreateDestination(&d); err == nil {
			t.Errorf("accepted %+v", d)
		}
	}
}

func TestHooksRefused(t *testing.T) {
	s := NewScheduler(zerolog.Nop(), filepath.Join(t.TempDir(), "s.json"), &fakeAgent{})
	err := s.CreateSchedule(&Schedule{Name: "x", Subvolumes: []string{"/srv/shares/a"}, Frequency: ScheduleFrequency{Type: "daily"}, PreHooks: []string{"rm -rf /"}})
	if err == nil {
		t.Fatal("a schedule with hooks was accepted")
	}
}

// Every frequency gives an expression the scheduler takes (it took six fields
// only, and every expression is five: creating an enabled schedule failed).
func TestEnabledSchedulesAreScheduled(t *testing.T) {
	s := NewScheduler(zerolog.Nop(), filepath.Join(t.TempDir(), "s.json"), &fakeAgent{})
	for _, f := range []ScheduleFrequency{
		{Type: "hourly", Minute: 5},
		{Type: "daily", Hour: 3},
		{Type: "weekly", Hour: 2, Weekday: 0},
		{Type: "monthly", Hour: 1, Day: 1},
		{Type: "cron", Cron: "30 4 * * *"},
		{Type: "cron", Cron: "*/10 * * * * *"},
	} {
		sch := &Schedule{Name: "x", Enabled: true, Subvolumes: []string{"/srv/shares/a"}, Frequency: f}
		if err := s.CreateSchedule(sch); err != nil {
			t.Errorf("%+v: %v", f, err)
			continue
		}
		if sch.NextRun == nil || !sch.NextRun.After(time.Now()) || sch.NextRun.After(time.Now().Add(32*24*time.Hour)) {
			t.Errorf("%+v: next run %v", f, sch.NextRun)
		}
	}
	if err := s.CreateSchedule(&Schedule{Name: "x", Enabled: true, Subvolumes: []string{"/srv/shares/a"}, Frequency: ScheduleFrequency{Type: "cron", Cron: "not cron"}}); err == nil {
		t.Error("a bad expression was accepted")
	}
}

// A pasted key gets its final newline (OpenSSH can't read one without it).
func TestPrivateKeysAreNormalized(t *testing.T) {
	body := "-----BEGIN OPENSSH PRIVATE KEY-----\r\nb3BlbnNzaC1rZXktdjEAAAAA\r\n-----END OPENSSH PRIVATE KEY-----"
	got, err := normalizePrivateKey("  " + body + "  ")
	if err != nil || got != "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAA\n-----END OPENSSH PRIVATE KEY-----\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, bad := range []string{"", "ssh-ed25519 AAAA… a public key", "-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA"} {
		if _, err := normalizePrivateKey(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
