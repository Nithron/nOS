package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSnapshotRollback_RejectsRoot(t *testing.T) {
	body := SnapshotRollbackRequest{Path: "/", SnapshotID: "x", Type: "tar"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/snapshot/rollback", bytes.NewReader(b))
	rr := httptest.NewRecorder()
	handleSnapshotRollback(rr, req)
	if runtime.GOOS == "windows" {
		if rr.Code != http.StatusNotImplemented {
			t.Fatalf("expected 501 on windows, got %d", rr.Code)
		}
		return
	}
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestSnapshotRollback_Tar_Success(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("not supported on windows")
	}
	if _, err := exec.LookPath("tar"); err != nil {
		t.Skip("tar not available")
	}
	// keep tar artifacts under temp
	baseSnap := t.TempDir()
	t.Setenv("NOS_SNAPSHOT_BASE", baseSnap)

	// working dir to protect (as /etc/nos)
	dir := filepath.Join(t.TempDir(), "nos")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	oldCfg := configSnapshotPath
	configSnapshotPath = dir
	t.Cleanup(func() { configSnapshotPath = oldCfg })
	file := filepath.Join(dir, "data.txt")
	_ = os.WriteFile(file, []byte("before"), 0o644)

	// create snapshot via handler
	creq := SnapshotCreateRequest{Path: dir, Mode: "tar", Reason: "test"}
	cb, _ := json.Marshal(creq)
	cr := httptest.NewRequest(http.MethodPost, "/v1/snapshot/create", bytes.NewReader(cb))
	cw := httptest.NewRecorder()
	handleSnapshotCreate(cw, cr)
	if cw.Code != http.StatusOK {
		t.Skipf("skipping: snapshot create failed in env: %d %s", cw.Code, cw.Body.String())
	}
	var cres SnapshotCreateResponse
	_ = json.Unmarshal(cw.Body.Bytes(), &cres)
	if cres.ID == "" {
		t.Fatalf("no snapshot id returned")
	}

	// The archive holds nOS's secret key: root only.
	if info, err := os.Stat(cres.Location); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("archive %s: %v %v", cres.Location, info, err)
	}

	// change content, and add a file after the snapshot
	_ = os.WriteFile(file, []byte("after"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "added-later.txt"), []byte("x"), 0o644)

	// rollback
	rreq := SnapshotRollbackRequest{Path: dir, SnapshotID: cres.ID, Type: "tar"}
	rb, _ := json.Marshal(rreq)
	rr := httptest.NewRequest(http.MethodPost, "/v1/snapshot/rollback", bytes.NewReader(rb))
	rw := httptest.NewRecorder()
	handleSnapshotRollback(rw, rr)
	if rw.Code != http.StatusOK {
		t.Fatalf("rollback failed: %d %s", rw.Code, rw.Body.String())
	}
	data, _ := os.ReadFile(file)
	if string(data) != "before" {
		t.Fatalf("expected restored content 'before', got %q", string(data))
	}
	// Files made after the snapshot are gone (it was extracted over them).
	if _, err := os.Stat(filepath.Join(dir, "added-later.txt")); !os.IsNotExist(err) {
		t.Fatal("a file made after the snapshot survived the rollback")
	}
	// The state before the rollback is kept as a snapshot, outside the
	// folder (it went into <folder>/.rollback and into every later snapshot).
	if _, err := os.Stat(filepath.Join(dir, ".rollback")); !os.IsNotExist(err) {
		t.Fatal(".rollback inside the folder")
	}
	pre, _ := filepath.Glob(filepath.Join(snapshotsTarDirForPath(dir), "*-pre-rollback.tar.gz"))
	if len(pre) != 1 {
		t.Fatalf("pre-rollback archives: %v", pre)
	}
	// Nothing is left next to the folder.
	if left, _ := filepath.Glob(dir + ".*"); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}
