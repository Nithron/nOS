package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nos/backend/nosd/internal/config"
	"nos/backend/nosd/internal/shares"
	nosync "nos/backend/nosd/pkg/sync"
)

type conflictEnv struct {
	loginEnv
	docs, ro     string // the shares' folders
	token        string
	deviceID     string
	otherToken   string // a second device of the same user
	sessionCalls func(method, path, body string) *httptest.ResponseRecorder
}

// newConflictEnv: alice owns "docs" and may only read "ro", and has two
// sync devices.
func newConflictEnv(t *testing.T) *conflictEnv {
	t.Helper()
	dir := t.TempDir()
	docs, ro := filepath.Join(dir, "docs"), filepath.Join(dir, "ro")
	for _, d := range []string{docs, ro} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	e := &conflictEnv{loginEnv: newLoginEnv(t, false), docs: docs, ro: ro}
	// nosd reads shares.json next to the users file; the router is made
	// again to load these.
	list := map[string]any{"version": 2, "shares": []shares.Share{
		{ID: "sh-docs", Name: "docs", Path: docs, Owners: []string{shares.UserPrefix + "alice"}},
		{ID: "sh-ro", Name: "ro", Path: ro, Readers: []string{shares.UserPrefix + "alice"}},
	}}
	b, _ := json.Marshal(list)
	if err := os.WriteFile(filepath.Join(filepath.Dir(e.users), "shares.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	e.r = NewRouter(config.FromEnv())
	admin, csrf := e.signIn(t)
	register := func(name string) (string, string) {
		res := e.call(http.MethodPost, "/api/v1/sync/devices/register", `{"device_name":"`+name+`","device_type":"linux"}`, admin, csrf)
		var reg struct {
			DeviceToken string `json:"device_token"`
			DeviceID    string `json:"device_id"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &reg); err != nil || reg.DeviceToken == "" {
			t.Fatalf("register: %d %s", res.Code, res.Body.String())
		}
		return reg.DeviceToken, reg.DeviceID
	}
	e.token, e.deviceID = register("laptop")
	e.otherToken, _ = register("phone")
	e.sessionCalls = func(method, path, body string) *httptest.ResponseRecorder {
		return e.call(method, path, body, admin, csrf)
	}
	return e
}

func (e *conflictEnv) device(token, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	e.r.ServeHTTP(rr, req)
	return rr
}

func writeTestFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// report sends the laptop's report of a conflict on name in docs, its copy
// "name (Conflict).txt"; the copy is on nOS when withCopy.
func (e *conflictEnv) report(t *testing.T, name string, withCopy bool) nosync.SyncConflict {
	t.Helper()
	writeTestFile(t, filepath.Join(e.docs, name+".txt"), "nOS's "+name)
	mine := "the laptop's " + name
	if withCopy {
		writeTestFile(t, filepath.Join(e.docs, name+" (Conflict).txt"), mine)
	}
	local := sha256.Sum256([]byte(mine))
	body := `{"share_id":"sh-docs","path":"` + name + `.txt","copy_path":"` + name + ` (Conflict).txt",` +
		`"local_version":{"hash":"` + hex.EncodeToString(local[:]) + `","size":` + fmt.Sprint(len(mine)) + `},"remote_version":{"hash":"bb","size":5}}`
	rr := e.device(e.token, http.MethodPost, "/api/v1/sync/conflicts", body)
	if rr.Code != http.StatusCreated {
		t.Fatalf("report %s: %d %s", name, rr.Code, rr.Body.String())
	}
	var c nosync.SyncConflict
	if err := json.Unmarshal(rr.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func (e *conflictEnv) resolve(id, resolution string) *httptest.ResponseRecorder {
	return e.sessionCalls(http.MethodPut, "/api/v1/sync/conflicts/"+id, `{"resolution":"`+resolution+`"}`)
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return "<" + err.Error() + ">"
	}
	return string(b)
}

// A device's report is recorded, and both its devices and the web
// interface list it (pre-v1 #82: nothing ever recorded one, so the lists
// were always empty). nOS fills in the versions from its own files.
func TestConflictReportIsListed(t *testing.T) {
	e := newConflictEnv(t)
	c := e.report(t, "plan", true)
	want := sha256.Sum256([]byte("nOS's plan"))
	if c.DeviceID != e.deviceID || c.Path != "plan.txt" || c.CopyPath != "plan (Conflict).txt" ||
		c.RemoteVersion.Hash != hex.EncodeToString(want[:]) || c.LocalVersion.Size != int64(len("the laptop's plan")) || c.Resolved {
		t.Fatalf("recorded: %+v", c)
	}
	// A second report of the same file updates the open one.
	if again := e.report(t, "plan", true); again.ID != c.ID {
		t.Fatalf("a second report made another conflict: %s, %s", c.ID, again.ID)
	}
	for who, rr := range map[string]*httptest.ResponseRecorder{
		"the device":        e.device(e.token, http.MethodGet, "/api/v1/sync/conflicts", ""),
		"the web interface": e.sessionCalls(http.MethodGet, "/api/v1/sync/conflicts", ""),
	} {
		var list []nosync.SyncConflict
		if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].ID != c.ID {
			t.Errorf("%s lists: %d %s", who, rr.Code, rr.Body.String())
		}
	}
	// The other device sees its own conflicts only.
	if body := e.device(e.otherToken, http.MethodGet, "/api/v1/sync/conflicts", "").Body.String(); strings.TrimSpace(body) != "[]" {
		t.Errorf("the phone lists: %s", body)
	}
	// The activity list has it.
	if body := e.device(e.token, http.MethodGet, "/api/v1/sync/activity/recent", "").Body.String(); !strings.Contains(body, `"conflict"`) {
		t.Errorf("activity: %s", body)
	}
}

func TestConflictReportIsChecked(t *testing.T) {
	e := newConflictEnv(t)
	for name, body := range map[string]string{
		"no copy":          `{"share_id":"sh-docs","path":"a.txt"}`,
		"copy is the file": `{"share_id":"sh-docs","path":"a.txt","copy_path":"a.txt"}`,
		"outside":          `{"share_id":"sh-docs","path":"../a.txt","copy_path":"b.txt"}`,
		"the share itself": `{"share_id":"sh-docs","path":"/","copy_path":"b.txt"}`,
	} {
		if rr := e.device(e.token, http.MethodPost, "/api/v1/sync/conflicts", body); rr.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rr.Code, rr.Body.String())
		}
	}
	if rr := e.device(e.token, http.MethodPost, "/api/v1/sync/conflicts", `{"share_id":"nope","path":"a.txt","copy_path":"b.txt"}`); rr.Code != http.StatusNotFound {
		t.Errorf("unknown share: %d", rr.Code)
	}
	// The web interface doesn't report conflicts; only a device does.
	if rr := e.sessionCalls(http.MethodPost, "/api/v1/sync/conflicts", `{"share_id":"sh-docs","path":"a.txt","copy_path":"b.txt"}`); rr.Code != http.StatusForbidden {
		t.Errorf("session report: %d %s", rr.Code, rr.Body.String())
	}
}

// Each choice acts on the files on nOS (it only set a flag before).
func TestConflictResolutionsChangeTheFiles(t *testing.T) {
	e := newConflictEnv(t)
	file := func(n string) string { return filepath.Join(e.docs, n+".txt") }
	copyOf := func(n string) string { return filepath.Join(e.docs, n+" (Conflict).txt") }

	// keep_remote: the copy goes, nOS's file stays.
	c := e.report(t, "remote", true)
	if rr := e.resolve(c.ID, "keep_remote"); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"resolved":true`) {
		t.Fatalf("keep_remote: %d %s", rr.Code, rr.Body.String())
	}
	if readTestFile(t, file("remote")) != "nOS's remote" || !os.IsNotExist(statErr(copyOf("remote"))) {
		t.Errorf("keep_remote left %q and the copy %v", readTestFile(t, file("remote")), statErr(copyOf("remote")))
	}

	// keep_local: the copy's content goes into the same file (its inode,
	// so its owner and ACLs stay), and the copy goes.
	c = e.report(t, "local", true)
	before, _ := os.Stat(file("local"))
	if rr := e.resolve(c.ID, "keep_local"); rr.Code != http.StatusOK {
		t.Fatalf("keep_local: %d %s", rr.Code, rr.Body.String())
	}
	after, _ := os.Stat(file("local"))
	if readTestFile(t, file("local")) != "the laptop's local" || !os.IsNotExist(statErr(copyOf("local"))) || !os.SameFile(before, after) {
		t.Errorf("keep_local: %q, copy %v, same file %v", readTestFile(t, file("local")), statErr(copyOf("local")), os.SameFile(before, after))
	}

	// keep_both: nothing changes.
	c = e.report(t, "both", true)
	if rr := e.resolve(c.ID, "keep_both"); rr.Code != http.StatusOK {
		t.Fatalf("keep_both: %d %s", rr.Code, rr.Body.String())
	}
	if readTestFile(t, file("both")) != "nOS's both" || readTestFile(t, copyOf("both")) != "the laptop's both" {
		t.Errorf("keep_both changed the files")
	}

	// Resolving again changes nothing more.
	if rr := e.resolve(c.ID, "keep_remote"); rr.Code != http.StatusOK || readTestFile(t, copyOf("both")) != "the laptop's both" {
		t.Errorf("a second resolution: %d, copy %q", rr.Code, readTestFile(t, copyOf("both")))
	}
	if rr := e.resolve(c.ID, "merge"); rr.Code != http.StatusBadRequest {
		t.Errorf("merge: %d", rr.Code)
	}
}

// keep_local never overwrites a version nobody compared.
func TestKeepLocalRefusesAChangedFile(t *testing.T) {
	e := newConflictEnv(t)
	c := e.report(t, "plan", true)
	writeTestFile(t, filepath.Join(e.docs, "plan.txt"), "a third version")
	rr := e.resolve(c.ID, "keep_local")
	if rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), "conflict.changed") {
		t.Fatalf("changed file: %d %s", rr.Code, rr.Body.String())
	}
	if readTestFile(t, filepath.Join(e.docs, "plan.txt")) != "a third version" || readTestFile(t, filepath.Join(e.docs, "plan (Conflict).txt")) != "the laptop's plan" {
		t.Error("a refused keep_local changed the files")
	}

	// A copy not on nOS (not uploaded yet) can't be kept.
	c = e.report(t, "early", false)
	if rr := e.resolve(c.ID, "keep_local"); rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), "conflict.copy_missing") {
		t.Fatalf("copy missing: %d %s", rr.Code, rr.Body.String())
	}
}

// keep_local takes the device's version only once all of it is on nOS: a
// copy still uploading (another hash than the device reported) stays, and
// so does the file.
func TestKeepLocalWaitsForTheWholeCopy(t *testing.T) {
	e := newConflictEnv(t)
	c := e.report(t, "big", true)
	copyPath := filepath.Join(e.docs, "big (Conflict).txt")
	writeTestFile(t, copyPath, "the lap") // part of it
	rr := e.resolve(c.ID, "keep_local")
	if rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), "conflict.copy_incomplete") {
		t.Fatalf("partial copy: %d %s", rr.Code, rr.Body.String())
	}
	if readTestFile(t, filepath.Join(e.docs, "big.txt")) != "nOS's big" || readTestFile(t, copyPath) != "the lap" {
		t.Fatal("a refused keep_local changed the files")
	}
	writeTestFile(t, copyPath, "the laptop's big") // the rest arrived
	if rr := e.resolve(c.ID, "keep_local"); rr.Code != http.StatusOK || readTestFile(t, filepath.Join(e.docs, "big.txt")) != "the laptop's big" {
		t.Fatalf("whole copy: %d %s", rr.Code, rr.Body.String())
	}
}

// A symbolic link is never followed: not as the copy (whose target would be
// copied into the file and then kept), not as the file (whose target would
// be overwritten).
func TestKeepLocalFollowsNoLinks(t *testing.T) {
	e := newConflictEnv(t)
	other := filepath.Join(e.docs, "other.txt")
	writeTestFile(t, other, "someone else's file")

	c := e.report(t, "linked", true)
	copyPath := filepath.Join(e.docs, "linked (Conflict).txt")
	if err := os.Remove(copyPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, copyPath); err != nil {
		t.Fatal(err)
	}
	if rr := e.resolve(c.ID, "keep_local"); rr.Code != http.StatusConflict {
		t.Fatalf("linked copy: %d %s", rr.Code, rr.Body.String())
	}
	if readTestFile(t, filepath.Join(e.docs, "linked.txt")) != "nOS's linked" {
		t.Error("a linked copy's target went into the file")
	}

	c = e.report(t, "target", true)
	file := filepath.Join(e.docs, "target.txt")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, file); err != nil {
		t.Fatal(err)
	}
	if rr := e.resolve(c.ID, "keep_local"); rr.Code != http.StatusConflict {
		t.Fatalf("linked file: %d %s", rr.Code, rr.Body.String())
	}
	if readTestFile(t, other) != "someone else's file" {
		t.Error("the link's target was overwritten")
	}
}

// A conflict reported while nOS had no file under the name: keep_local
// writes over nothing that appeared since.
func TestKeepLocalWithNoRecordedVersion(t *testing.T) {
	e := newConflictEnv(t)
	writeTestFile(t, filepath.Join(e.docs, "new (Conflict).txt"), "mine")
	rr := e.device(e.token, http.MethodPost, "/api/v1/sync/conflicts", `{"share_id":"sh-docs","path":"new.txt","copy_path":"new (Conflict).txt"}`)
	var c nosync.SyncConflict
	if err := json.Unmarshal(rr.Body.Bytes(), &c); rr.Code != http.StatusCreated || err != nil {
		t.Fatalf("report: %d %s", rr.Code, rr.Body.String())
	}
	writeTestFile(t, filepath.Join(e.docs, "new.txt"), "arrived since")
	if rr := e.resolve(c.ID, "keep_local"); rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), "conflict.changed") {
		t.Fatalf("a file that appeared: %d %s", rr.Code, rr.Body.String())
	}
	if readTestFile(t, filepath.Join(e.docs, "new.txt")) != "arrived since" {
		t.Error("it was overwritten")
	}
}

// Someone who may only read the share can't change its files.
func TestResolveNeedsWriteAccess(t *testing.T) {
	e := newConflictEnv(t)
	writeTestFile(t, filepath.Join(e.ro, "a.txt"), "nOS's")
	writeTestFile(t, filepath.Join(e.ro, "a (Conflict).txt"), "mine")
	rr := e.device(e.token, http.MethodPost, "/api/v1/sync/conflicts", `{"share_id":"sh-ro","path":"a.txt","copy_path":"a (Conflict).txt"}`)
	var c nosync.SyncConflict
	if err := json.Unmarshal(rr.Body.Bytes(), &c); rr.Code != http.StatusCreated || err != nil {
		t.Fatalf("report: %d %s", rr.Code, rr.Body.String())
	}
	if rr := e.resolve(c.ID, "keep_remote"); rr.Code != http.StatusForbidden {
		t.Fatalf("read-only resolve: %d %s", rr.Code, rr.Body.String())
	}
	if readTestFile(t, filepath.Join(e.ro, "a (Conflict).txt")) != "mine" {
		t.Error("the copy was deleted")
	}
}

// A conflict whose copy someone deleted closes by itself; one whose copy
// hasn't arrived yet stays open.
func TestConflictClosesWhenTheCopyIsDeleted(t *testing.T) {
	e := newConflictEnv(t)
	seen := e.report(t, "seen", true)
	early := e.report(t, "early", false)
	if err := os.Remove(filepath.Join(e.docs, "seen (Conflict).txt")); err != nil {
		t.Fatal(err)
	}
	var list []nosync.SyncConflict
	_ = json.Unmarshal(e.sessionCalls(http.MethodGet, "/api/v1/sync/conflicts", "").Body.Bytes(), &list)
	got := map[string]nosync.SyncConflict{}
	for _, c := range list {
		got[c.ID] = c
	}
	if c := got[seen.ID]; !c.Resolved || c.Resolution != nosync.ResolutionKeepRemote || c.ResolvedBy != nosync.ResolvedByCopyRemoved {
		t.Errorf("deleted copy: %+v", c)
	}
	if c := got[early.ID]; c.Resolved {
		t.Errorf("a copy on its way closed: %+v", c)
	}
}

func statErr(path string) error {
	_, err := os.Stat(path)
	return err
}
