package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type SnapshotCreateRequest struct {
	Path   string `json:"path"`
	Mode   string `json:"mode"` // btrfs|tar (auto picks btrfs for a pool subvolume)
	Reason string `json:"reason"`
}

type SnapshotCreateResponse struct {
	OK       bool   `json:"ok"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Location string `json:"location"`
}

// snapshotTimeout bounds one snapshot or restore command (a tar of a large
// configuration, a btrfs snapshot of a busy subvolume).
const snapshotTimeout = 10 * time.Minute

// snapshotCommand runs a command for a snapshot operation; tests replace it.
var snapshotCommand = func(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C", "LC_ALL=C"}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func handleSnapshotCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req SnapshotCreateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	mode := strings.ToLower(req.Mode)
	if mode == "" || mode == "auto" {
		mode = "btrfs"
		if req.Path == configSnapshotPath {
			mode = "tar"
		}
	}
	if err := snapshotTarget(req.Path, mode); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if fi, err := os.Stat(req.Path); err != nil || !fi.IsDir() {
		writeErr(w, http.StatusBadRequest, "path must exist and be a directory")
		return
	}
	if req.Reason == "" {
		req.Reason = "manual"
	}
	id := time.Now().UTC().Format("20060102-150405") + "-" + slugify(req.Reason)
	ctx, cancel := context.WithTimeout(r.Context(), snapshotTimeout)
	defer cancel()

	var dst string
	var err error
	if mode == "btrfs" {
		dst, err = createBtrfsSnapshot(ctx, req.Path, id)
	} else {
		dst, err = createTarSnapshot(ctx, req.Path, id)
	}
	if err != nil {
		logAuthPriv(fmt.Sprintf("snapshot %s of %s failed: %v", mode, req.Path, err))
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	logAuthPriv(fmt.Sprintf("snapshot created type=%s path=%s dst=%s id=%s", mode, req.Path, dst, id))
	writeJSON(w, http.StatusOK, SnapshotCreateResponse{OK: true, ID: id, Type: mode, Location: dst})
}

// createBtrfsSnapshot makes a read-only snapshot of a pool subvolume in its
// .snapshots folder.
func createBtrfsSnapshot(ctx context.Context, path, id string) (string, error) {
	snapDir := filepath.Join(path, ".snapshots")
	if err := os.Mkdir(snapDir, 0o755); err != nil && !os.IsExist(err) {
		return "", fmt.Errorf("make .snapshots: %w", err)
	}
	if info, err := os.Lstat(snapDir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", snapDir)
	}
	dst := filepath.Join(snapDir, id)
	if out, err := snapshotCommand(ctx, "btrfs", "subvolume", "snapshot", "-r", path, dst); err != nil {
		return "", fmt.Errorf("btrfs snapshot: %s", truncate(out, 300))
	}
	return dst, nil
}

// createTarSnapshot archives nOS's configuration into the agent's own
// snapshot folder, readable by root only (it holds the secret key).
func createTarSnapshot(ctx context.Context, path, id string) (string, error) {
	base := snapshotsTarDirForPath(path)
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", fmt.Errorf("make the snapshot folder: %w", err)
	}
	dst := filepath.Join(base, id+".tar.gz")
	if err := tarFolder(ctx, path, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// tarFolder archives the contents of dir into archive (0600), with extended
// attributes and ACLs when tar supports them.
func tarFolder(ctx context.Context, dir, archive string) error {
	args := []string{"-czf", archive, "-C", dir, "."}
	if out, err := snapshotCommand(ctx, "tar", append([]string{"--xattrs", "--acls"}, args...)...); err != nil {
		if out2, err2 := snapshotCommand(ctx, "tar", args...); err2 != nil {
			_ = os.Remove(archive)
			return fmt.Errorf("tar: %s | %s", truncate(out, 200), truncate(out2, 200))
		}
	}
	return os.Chmod(archive, 0o600)
}

func slugify(s string) string {
	s = strings.ToLower(s)
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			out = append(out, r)
		} else {
			out = append(out, '-')
		}
	}
	res := strings.Trim(strings.ReplaceAll(string(out), "--", "-"), "-")
	if res == "" {
		res = "snap"
	}
	if len(res) > 48 {
		res = strings.Trim(res[:48], "-")
	}
	return res
}
