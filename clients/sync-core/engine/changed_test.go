package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
	"nos/clients/sync-core/db"
)

func sum(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

// fakeNos keeps one share's files and enforces X-Nos-If-Hash and
// If-None-Match as nosd does.
type fakeNos struct {
	mu      sync.Mutex
	files   map[string]string
	deletes int
	reports []api.ConflictReport
	shares  []api.SyncShare
}

func (f *fakeNos) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/api/v1/sync/conflicts" && r.Method == http.MethodPost {
		var rep api.ConflictReport
		_ = json.NewDecoder(r.Body).Decode(&rep)
		f.reports = append(f.reports, rep)
		w.WriteHeader(http.StatusCreated)
		return
	}
	if r.URL.Path == "/api/v1/sync/shares" {
		_ = json.NewEncoder(w).Encode(map[string]any{"shares": f.shares})
		return
	}
	if r.URL.Path == "/api/v1/sync/files/s/metadata" {
		p := r.URL.Query().Get("path")
		_ = json.NewEncoder(w).Encode(api.FileChange{Path: p, Size: int64(len(f.files[p])), Hash: sum(f.files[p])})
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/dav/s/")
	content, exists := f.files[p]
	if want := r.Header.Get("X-Nos-If-Hash"); want != "" && (!exists || sum(content) != want) {
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}
	if r.Header.Get("If-None-Match") == "*" && exists {
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}
	switch r.Method {
	case http.MethodGet:
		_, _ = io.WriteString(w, content)
	case http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		f.files[p] = string(b)
		w.WriteHeader(http.StatusCreated)
	case http.MethodDelete:
		delete(f.files, p)
		f.deletes++
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func withServer(t *testing.T, r remoteDeleteEnv, f *fakeNos) {
	t.Helper()
	withServerURL(t, r, newTestServer(t, f))
}

// newTestServer serves h and answers its URL.
func newTestServer(t *testing.T, h http.Handler) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

// withServerURL points the engine at a test server.
func withServerURL(t *testing.T, r remoteDeleteEnv, url string) {
	t.Helper()
	srv := struct{ URL string }{url}
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg.Update(func(c *config.Config) {
		c.ServerURL, c.DeviceToken, c.SyncFolder = srv.URL, "nos_dt_x", filepath.Dir(r.share)
	})
	r.e.cfg, r.e.ctx = cfg, context.Background()
	r.e.webdav, r.e.apiClient = api.NewWebDAVClient(cfg), api.NewClient(cfg)
	r.e.shares = []api.SyncShare{{ID: "s", Name: "docs"}}
}

// Another device changed the file since this one last synced it: the
// upload is refused, the other device's version comes down, and this
// device's edit is kept as a conflict copy, queued to go up (pre-v1 #70:
// the upload went over the other change).
func TestUploadOverAnotherDevicesChangeKeepsBoth(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{files: map[string]string{"doc.txt": "theirs"}}
	withServer(t, r, f)
	local := r.synced("doc.txt", "base") // what both had
	r.write("doc.txt", "mine")
	if err := r.e.uploadFile(context.Background(), "s", "docs", "doc.txt", local); err != nil {
		t.Fatal(err)
	}
	if f.files["doc.txt"] != "theirs" {
		t.Fatalf("the server's copy became %q", f.files["doc.txt"])
	}
	if b, _ := os.ReadFile(local); string(b) != "theirs" {
		t.Fatalf("local doc.txt is %q, want the server's version", b)
	}
	copies, _ := filepath.Glob(filepath.Join(r.share, "doc (Conflict *).txt"))
	if len(copies) != 1 {
		t.Fatalf("conflict copies: %v", copies)
	}
	if b, _ := os.ReadFile(copies[0]); string(b) != "mine" {
		t.Fatalf("the conflict copy holds %q", b)
	}
	queued := r.queued()
	if len(queued) != 1 || !strings.HasPrefix(queued[0], "upload doc (Conflict ") {
		t.Fatalf("queued %v, want the conflict copy's upload", queued)
	}
	// The desktop app shows it: both kept, and where the copy is (pre-v1 #79).
	open, err := r.e.Problems()
	if err != nil || len(open.Conflicts) != 1 {
		t.Fatalf("problems %+v %v", open, err)
	}
	c := open.Conflicts[0]
	if c.Kind != db.ConflictBothKept || c.Path != "doc.txt" || c.ShareName != "docs" || filepath.Join(r.share, filepath.FromSlash(c.CopyPath)) != copies[0] {
		t.Fatalf("conflict %+v, copy %s", c, copies[0])
	}
	// nOS hears of it, so the other devices and the web interface list it
	// (pre-v1 #82).
	if len(f.reports) != 1 {
		t.Fatalf("reports: %+v", f.reports)
	}
	rep := f.reports[0]
	if rep.ShareID != "s" || rep.Path != "doc.txt" || rep.CopyPath != c.CopyPath ||
		rep.LocalVersion.Hash != sum("mine") || rep.LocalVersion.Size != 4 || rep.RemoteVersion.Hash != sum("theirs") {
		t.Fatalf("report %+v", rep)
	}

	// The share's folder missing (a drive not mounted) settles nothing.
	moved := r.share + ".away"
	if err := os.Rename(r.share, moved); err != nil {
		t.Fatal(err)
	}
	if open, err := r.e.Problems(); err != nil || len(open.Conflicts) != 1 {
		t.Fatalf("with the folder missing: %+v %v", open, err)
	}
	if err := os.Rename(moved, r.share); err != nil {
		t.Fatal(err)
	}
	// Resolved elsewhere: nOS deletes the copy and this device follows, so
	// the conflict leaves this device's list too.
	if err := os.Remove(copies[0]); err != nil {
		t.Fatal(err)
	}
	if open, err := r.e.Problems(); err != nil || len(open.Conflicts) != 0 {
		t.Fatalf("after the copy went: %+v %v", open, err)
	}
}

// The same content on both sides isn't a conflict: it's recorded as synced.
func TestUploadOfTheSameContentIsNoConflict(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{files: map[string]string{"same.txt": "identical"}}
	withServer(t, r, f)
	local := r.write("same.txt", "identical") // unknown to the database: sent as new
	if err := r.e.uploadFile(context.Background(), "s", "docs", "same.txt", local); err != nil {
		t.Fatal(err)
	}
	if copies, _ := filepath.Glob(filepath.Join(r.share, "same (Conflict *).txt")); len(copies) != 0 {
		t.Fatalf("conflict copy for identical content: %v", copies)
	}
	if e, _ := r.e.database.GetFile("s", "same.txt"); e == nil || e.RemoteHash != sum("identical") {
		t.Fatalf("not recorded as synced: %+v", e)
	}
}

// A delete of a file another device changed since is not sent.
func TestDeleteOfAChangedFileIsRefused(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{files: map[string]string{"old.txt": "edited elsewhere"}}
	withServer(t, r, f)
	local := r.synced("old.txt", "as synced")
	_ = os.Remove(local)
	op := db.QueueOperation{ShareID: "s", Path: "old.txt", Operation: "delete_remote"}
	if err := r.e.processOperation(context.Background(), "s", "docs", op); err != nil {
		t.Fatal(err)
	}
	if f.deletes != 0 || f.files["old.txt"] != "edited elsewhere" {
		t.Fatalf("deleted on the server: %d, %v", f.deletes, f.files)
	}
}
