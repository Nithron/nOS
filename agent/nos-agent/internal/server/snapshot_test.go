package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSnapshotCreate_RejectsInvalid(t *testing.T) {
	body := SnapshotCreateRequest{Path: "relative/not/allowed", Mode: "auto"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/snapshot/create", bytes.NewReader(b))
	rr := httptest.NewRecorder()
	handleSnapshotCreate(rr, req)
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

func TestSnapshotList_RejectsInvalid(t *testing.T) {
	body := SnapshotListRequest{Path: "relative"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/snapshot/list", bytes.NewReader(b))
	rr := httptest.NewRecorder()
	handleSnapshotList(rr, req)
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

func TestSnapshotCreate_Tar_Success(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("not supported on windows")
	}
	// if tar missing in environment, skip
	if _, err := os.Stat("/bin/tar"); os.IsNotExist(err) {
		t.Skip("tar not available")
	}
	base := t.TempDir()
	t.Setenv("NOS_SNAPSHOT_BASE", t.TempDir())
	oldCfg := configSnapshotPath
	configSnapshotPath = base
	t.Cleanup(func() { configSnapshotPath = oldCfg })
	// create sample file
	_ = os.WriteFile(filepath.Join(base, "file.txt"), []byte("hello"), 0o644)
	body := SnapshotCreateRequest{Path: base, Mode: "tar", Reason: "test"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/snapshot/create", bytes.NewReader(b))
	rr := httptest.NewRecorder()
	handleSnapshotCreate(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rr.Code, rr.Body.String())
	}
}
