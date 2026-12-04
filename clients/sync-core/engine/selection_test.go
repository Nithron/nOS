package engine

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
)

// davNos answers PROPFIND from fakeNos's files, one level at a time.
type davNos struct {
	*fakeNos
	base string
}

func (d *davNos) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "PROPFIND" {
		d.fakeNos.ServeHTTP(w, r)
		return
	}
	dir := strings.Trim(strings.TrimPrefix(r.URL.Path, "/dav/s"), "/")
	d.mu.Lock()
	seen := map[string]bool{}
	var items []string
	for p, content := range d.files {
		rest := p
		if dir != "" {
			if !strings.HasPrefix(p, dir+"/") {
				continue
			}
			rest = strings.TrimPrefix(p, dir+"/")
		}
		name, _, isDir := strings.Cut(rest, "/")
		if seen[name] {
			continue
		}
		seen[name] = true
		href := d.base + "/dav/s/" + strings.TrimPrefix(dir+"/"+name, "/")
		if isDir {
			items = append(items, fmt.Sprintf("<D:response><D:href>%s/</D:href><D:resourcetype><D:collection/></D:resourcetype></D:response>", href))
		} else {
			items = append(items, fmt.Sprintf("<D:response><D:href>%s</D:href><D:getcontentlength>%d</D:getcontentlength></D:response>", href, len(content)))
		}
	}
	d.mu.Unlock()
	sort.Strings(items)
	self := fmt.Sprintf("<D:response><D:href>%s/dav/s/%s</D:href></D:response>", d.base, dir)
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><D:multistatus xmlns:D="DAV:">%s%s</D:multistatus>`, self, strings.Join(items, ""))
}

func choose(t *testing.T, cfg *config.Config, folders []string, resync []string) {
	t.Helper()
	if err := cfg.SetShare("s", false, folders, resync); err != nil {
		t.Fatal(err)
	}
}

// A folder left out: its database entries are forgotten, what was queued
// for it is dropped, its server changes don't come down, and nothing about
// it is deleted on either side (F-13).
func TestLeftOutFolderIsLeftAlone(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{files: map[string]string{"Music/old.mp3": "song", "Music/x.mp3": "x"}}
	withServer(t, r, f)
	r.synced("Music/old.mp3", "song")
	r.synced("Work/a.txt", "a")
	_ = os.Remove(filepath.Join(r.share, "Music", "old.mp3")) // gone here, as if deleted
	r.write("Music/new.mp3", "new")
	choose(t, r.e.cfg, []string{"Work"}, nil)

	r.e.forgetOutOfScope("s")
	if e, _ := r.e.database.GetFile("s", "Music/old.mp3"); e != nil {
		t.Fatal("a left-out file is still in the database")
	}
	if e, _ := r.e.database.GetFile("s", "Work/a.txt"); e == nil {
		t.Fatal("a chosen file was forgotten")
	}
	for _, op := range []struct{ path, kind string }{{"Music/old.mp3", "delete_remote"}, {"Music/new.mp3", "upload"}} {
		if err := r.e.database.EnqueueOperation("s", op.path, op.kind, 0); err != nil {
			t.Fatal(err)
		}
	}
	ops, _ := r.e.database.DequeueOperations("s", 10)
	for _, op := range ops {
		if err := r.e.processOperation(context.Background(), "s", "docs", op); err != nil {
			t.Fatalf("%s: %v", op.Path, err)
		}
	}
	if f.deletes != 0 || f.files["Music/old.mp3"] != "song" || f.files["Music/new.mp3"] != "" {
		t.Fatalf("sent for a left-out folder: deletes %d, files %v", f.deletes, f.files)
	}
	if err := r.e.processRemoteChange("s", "docs", api.FileChange{Path: "Music/x.mp3", Type: api.ChangeCreate, Size: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.share, "Music", "x.mp3")); !os.IsNotExist(err) {
		t.Fatal("a left-out folder's change came down")
	}
	if b, _ := os.ReadFile(filepath.Join(r.share, "Music", "new.mp3")); string(b) != "new" {
		t.Fatal("the file here was touched")
	}
}

// A folder chosen again comes down from the server, its sub-folders too;
// what isn't chosen doesn't, and nothing is deleted (F-13).
func TestChosenFolderComesDown(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{files: map[string]string{"Photos/2024/a.jpg": "aa", "Photos/b.jpg": "bb", "Music/c.mp3": "cc", "readme.txt": "hi"}}
	srv := &davNos{fakeNos: f}
	ts := newTestServer(t, srv)
	srv.base = ts
	withServerURL(t, r, ts)
	choose(t, r.e.cfg, []string{"Photos"}, []string{"Photos"})

	r.e.bringDown("s", "docs")
	for rel, want := range map[string]string{"Photos/2024/a.jpg": "aa", "Photos/b.jpg": "bb"} {
		if b, err := os.ReadFile(filepath.Join(r.share, filepath.FromSlash(rel))); err != nil || string(b) != want {
			t.Errorf("%s: %q %v", rel, b, err)
		}
	}
	if _, err := os.Stat(filepath.Join(r.share, "Music")); !os.IsNotExist(err) {
		t.Fatal("a folder not chosen came down")
	}
	if len(r.e.cfg.GetResync("s")) != 0 {
		t.Fatalf("still to bring down: %v", r.e.cfg.GetResync("s"))
	}
	if f.deletes != 0 {
		t.Fatalf("deletes: %d", f.deletes)
	}
}

func TestShareTurnedOff(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	withServer(t, r, &fakeNos{files: map[string]string{}})
	if !r.e.isShareEnabled("s") {
		t.Fatal("on by default")
	}
	if err := r.e.cfg.SetShare("s", true, nil, nil); err != nil {
		t.Fatal(err)
	}
	if r.e.isShareEnabled("s") {
		t.Fatal("still on")
	}
	if err := r.e.cfg.SetShare("s", false, nil, []string{""}); err != nil {
		t.Fatal(err)
	}
	if !r.e.isShareEnabled("s") || len(r.e.cfg.GetResync("s")) != 1 {
		t.Fatalf("turned on again: %v", r.e.cfg.GetResync("s"))
	}
}
