package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"nos/backend/nosd/pkg/agentclient"
	"nos/backend/nosd/pkg/backup"
)

// noSnapshots: the scheduler's agent, unused here.
type noSnapshots struct{ backup.AgentClient }

// fakeFilesAgent answers nos-agent's /v1/snapshot/files.
type fakeFilesAgent struct {
	gets  []string
	posts []map[string]any
}

func (f *fakeFilesAgent) GetJSON(_ context.Context, path string, out any) error {
	f.gets = append(f.gets, path)
	if strings.Contains(path, "path=..") {
		return &agentclient.HTTPError{Status: 400, Body: `{"error":"invalid path in the snapshot"}`}
	}
	return json.Unmarshal([]byte(`{"entries":[{"name":"docs","dir":true,"size":0,"mtime":"2026-12-03T18:00:00Z"}],"truncated":false}`), out)
}

func (f *fakeFilesAgent) PostJSON(_ context.Context, path string, body any, out any) error {
	b, _ := json.Marshal(body)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	f.posts = append(f.posts, m)
	return json.Unmarshal([]byte(`{"folder":"Restored from snapshot 2026-12-03 18-00-00","restored":1}`), out)
}

func TestSnapshotFilesRoutes(t *testing.T) {
	dir := t.TempDir()
	state := `{"schedules":{},"snapshots":{"/srv/pool/docs":[{"id":"snap-1","subvolume":"/srv/pool/docs","path":"/srv/pool/docs/.snapshots/20261203-180000-manual","created_at":"2026-12-03T18:00:00Z"}]}}`
	if err := os.WriteFile(filepath.Join(dir, "schedules.json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	sched := backup.NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), noSnapshots{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := sched.Start(ctx); err != nil {
		t.Fatal(err)
	}
	agent := &fakeFilesAgent{}
	h := NewBackupHandler(zerolog.Nop(), sched, nil, nil)
	h.agent = agent
	r := chi.NewRouter()
	r.Mount("/backup", h.Routes())
	do := func(method, path, body string) *httptest.ResponseRecorder {
		res := httptest.NewRecorder()
		r.ServeHTTP(res, httptest.NewRequest(method, path, strings.NewReader(body)))
		return res
	}

	res := do("GET", "/backup/snapshots/snap-1/files?path=docs", "")
	if res.Code != 200 || !strings.Contains(res.Body.String(), `"name":"docs"`) {
		t.Fatalf("list: %d %s", res.Code, res.Body)
	}
	if len(agent.gets) != 1 || !strings.Contains(agent.gets[0], "snapshot=%2Fsrv%2Fpool%2Fdocs%2F.snapshots%2F20261203-180000-manual") || !strings.Contains(agent.gets[0], "path=docs") {
		t.Fatalf("agent asked %v", agent.gets)
	}
	if res := do("GET", "/backup/snapshots/snap-1/files?path=..", ""); res.Code != 400 {
		t.Fatalf("a refused path: %d", res.Code)
	}
	if res := do("GET", "/backup/snapshots/nope/files", ""); res.Code != 404 {
		t.Fatalf("unknown snapshot: %d", res.Code)
	}

	res = do("POST", "/backup/snapshots/snap-1/restore", `{"paths":["docs/a.txt"]}`)
	if res.Code != 200 || !strings.Contains(res.Body.String(), "Restored from snapshot") {
		t.Fatalf("restore: %d %s", res.Code, res.Body)
	}
	if p := agent.posts[0]; p["snapshot"] != "/srv/pool/docs/.snapshots/20261203-180000-manual" || len(p["paths"].([]any)) != 1 {
		t.Fatalf("agent got %v", p)
	}
	if res := do("POST", "/backup/snapshots/snap-1/restore", `{"paths":[]}`); res.Code != http.StatusBadRequest {
		t.Fatalf("nothing picked: %d", res.Code)
	}
}

// remoteLister lists a destination's snapshots.
type remoteLister struct {
	noSnapshots
	list []backup.RemoteSnapshot
}

func (f remoteLister) ListRemote(backup.RemoteRequest) ([]backup.RemoteSnapshot, error) {
	return f.list, nil
}

// A destination's own snapshots, with what is here too (F-10 part b).
func TestDestinationSnapshotsRoute(t *testing.T) {
	dir := t.TempDir()
	agent := remoteLister{list: []backup.RemoteSnapshot{
		{Share: "family", Name: "20261203-180000-daily"}, {Share: "family", Name: "20261202-180000-daily"}, {Share: "gone", Name: "20261201-090000-manual"},
	}}
	state := `{"schedules":{},"snapshots":{"/srv/pool/family":[{"id":"snap-1","agent_id":"20261203-180000-daily","subvolume":"/srv/pool/family","path":"/srv/pool/family/.snapshots/20261203-180000-daily","created_at":"2026-12-03T18:00:00Z"}]}}`
	if err := os.WriteFile(filepath.Join(dir, "schedules.json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	sched := backup.NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), agent)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := sched.Start(ctx); err != nil {
		t.Fatal(err)
	}
	repl := backup.NewReplicator(zerolog.Nop(), filepath.Join(dir, "d.json"), t.TempDir(), sched.GetJobManager())
	if err := repl.CreateDestination(&backup.Destination{Name: "usb", Type: "local", Path: "/mnt/usb/backups", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	dest := repl.ListDestinations()[0]
	h := NewBackupHandler(zerolog.Nop(), sched, repl, backup.NewRestorer(zerolog.Nop(), agent, sched.GetJobManager(), sched, repl))
	// The share "family" is here (a subvolume, as snapshot targets need);
	// the test reads the mapping from the local snapshots' subvolume.
	h.shares = nil
	r := chi.NewRouter()
	r.Mount("/backup", h.Routes())
	res := httptest.NewRecorder()
	r.ServeHTTP(res, httptest.NewRequest("GET", "/backup/destinations/"+dest.ID+"/snapshots", nil))
	if res.Code != 200 {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	var out struct {
		Snapshots []destinationSnapshot `json:"snapshots"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil || len(out.Snapshots) != 3 {
		t.Fatalf("%v %s", err, res.Body)
	}
	if s := out.Snapshots[0]; s.Time.IsZero() || s.Name != "20261203-180000-daily" {
		t.Fatalf("first: %+v", s)
	}
	res = httptest.NewRecorder()
	r.ServeHTTP(res, httptest.NewRequest("GET", "/backup/destinations/nope/snapshots", nil))
	if res.Code != 404 {
		t.Fatalf("unknown destination: %d", res.Code)
	}
}

func TestWithHere(t *testing.T) {
	list := []backup.RemoteSnapshot{{Share: "family", Name: "20261203-180000-daily"}, {Share: "family", Name: "20261202-180000-daily"}, {Share: "gone", Name: "20261201-090000-manual"}}
	targets := []SnapshotTarget{{Name: "Family", Path: "/srv/pool/family", Kind: "share"}}
	snaps := []*backup.Snapshot{{ID: "snap-1", AgentID: "20261203-180000-daily", Subvolume: "/srv/pool/family"}}
	got := withHere(list, targets, snaps)
	if got[0].ShareName != "Family" || got[0].LocalID != "snap-1" || got[0].Subvolume != "/srv/pool/family" {
		t.Fatalf("here too: %+v", got[0])
	}
	if got[1].ShareName != "Family" || got[1].LocalID != "" {
		t.Fatalf("only there: %+v", got[1])
	}
	if got[2].ShareName != "" || got[2].Subvolume != "" {
		t.Fatalf("not on this NAS: %+v", got[2])
	}
	if !got[2].Time.Equal(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("time: %v", got[2].Time)
	}
}

// PATCH changes only what it sends (pre-v1 found 141): the on/off switch
// sends {"enabled": false}, and a destination can be set on its own.
func TestScheduleUpdateIsAPatch(t *testing.T) {
	dir := t.TempDir()
	sched := backup.NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), noSnapshots{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := sched.Start(ctx); err != nil {
		t.Fatal(err)
	}
	h := NewBackupHandler(zerolog.Nop(), sched, nil, nil)
	r := chi.NewRouter()
	r.Mount("/backup", h.Routes())
	do := func(method, path, body string) *httptest.ResponseRecorder {
		res := httptest.NewRecorder()
		r.ServeHTTP(res, httptest.NewRequest(method, path, strings.NewReader(body)))
		return res
	}
	res := do("POST", "/backup/schedules/", `{"name":"nightly","enabled":true,"subvolumes":["/srv/pool/family"],"frequency":{"type":"daily","hour":2,"minute":0},"retention":{"min_keep":3}}`)
	if res.Code >= 300 {
		t.Fatalf("create: %d %s", res.Code, res.Body)
	}
	var created backup.Schedule
	_ = json.Unmarshal(res.Body.Bytes(), &created)
	if res := do("PATCH", "/backup/schedules/"+created.ID, `{"enabled":false}`); res.Code != 200 {
		t.Fatalf("switch off: %d %s", res.Code, res.Body)
	}
	if res := do("PATCH", "/backup/schedules/"+created.ID, `{"destination_id":"dest-1"}`); res.Code != 200 {
		t.Fatalf("destination: %d %s", res.Code, res.Body)
	}
	got, _ := sched.GetSchedule(created.ID)
	if got.Enabled || got.Name != "nightly" || len(got.Subvolumes) != 1 || got.Retention.MinKeep != 3 || got.DestinationID != "dest-1" {
		t.Fatalf("after the patches: %+v", got)
	}
	if res := do("PATCH", "/backup/schedules/nope", `{"enabled":false}`); res.Code != 404 {
		t.Fatalf("unknown schedule: %d", res.Code)
	}
}
