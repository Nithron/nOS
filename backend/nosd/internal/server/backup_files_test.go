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
