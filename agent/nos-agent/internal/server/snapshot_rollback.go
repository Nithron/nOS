package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type SnapshotRollbackRequest struct {
	Path         string   `json:"path"`
	SnapshotID   string   `json:"snapshot_id"`
	Type         string   `json:"type"` // btrfs|tar
	StopServices []string `json:"stop_services"`
}

// handleSnapshotRollback puts a folder back as it was in a snapshot. The
// current state is kept as a snapshot first ("pre-rollback"). The restored
// copy is built next to the folder and swapped in, so files made after the
// snapshot don't survive (a tar was extracted over the folder) and a btrfs
// subvolume isn't deleted while it still holds its own snapshots (it never
// worked: the delete failed with the nested .snapshots).
func handleSnapshotRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req SnapshotRollbackRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	typ := strings.ToLower(req.Type)
	if err := snapshotTarget(req.Path, typ); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !reSnapshotID.MatchString(req.SnapshotID) {
		writeErr(w, http.StatusBadRequest, "invalid snapshot id")
		return
	}
	if err := checkStopServices(req.StopServices); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if fi, err := os.Lstat(req.Path); err != nil || !fi.IsDir() {
		writeErr(w, http.StatusBadRequest, "path must exist and be a directory")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), snapshotTimeout)
	defer cancel()

	stopped := stopUnits(ctx, req.StopServices)
	defer startUnits(stopped)

	ts := time.Now().UTC().Format("20060102-150405")
	var err error
	if typ == "btrfs" {
		err = rollbackBtrfs(ctx, req.Path, req.SnapshotID, ts)
	} else {
		err = rollbackTar(ctx, req.Path, req.SnapshotID, ts)
	}
	if err != nil {
		logAuthPriv(fmt.Sprintf("rollback %s of %s to %s failed: %v", typ, req.Path, req.SnapshotID, err))
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	logAuthPriv(fmt.Sprintf("rollback %s of %s to %s", typ, req.Path, req.SnapshotID))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pre_rollback": ts + "-pre-rollback"})
}

// rollbackTar restores nOS's configuration from an archive: the current
// state is archived first, the archive is extracted into a new folder next to
// it, and the two are swapped.
func rollbackTar(ctx context.Context, path, id, ts string) error {
	base := snapshotsTarDirForPath(path)
	archive := filepath.Join(base, id+".tar.gz")
	if _, err := os.Stat(archive); err != nil {
		return errors.New("snapshot archive not found")
	}
	if err := tarFolder(ctx, path, filepath.Join(base, ts+"-pre-rollback.tar.gz")); err != nil {
		return fmt.Errorf("keep the current state: %w", err)
	}
	restored := path + ".restore-" + ts
	if err := os.Mkdir(restored, 0o700); err != nil {
		return err
	}
	extract := []string{"-xzf", archive, "-C", restored}
	if _, err := snapshotCommand(ctx, "tar", append([]string{"--xattrs", "--acls"}, extract...)...); err != nil {
		if out, err := snapshotCommand(ctx, "tar", extract...); err != nil {
			_ = os.RemoveAll(restored)
			return fmt.Errorf("extract: %s", truncate(out, 300))
		}
	}
	return swapFolders(path, restored, path+".old-"+ts, func(old string) error { return os.RemoveAll(old) })
}

// rollbackBtrfs restores a pool subvolume from one of its read-only
// snapshots, in place: the current state becomes a snapshot too, the
// subvolume's contents (all but .snapshots) are removed, and the snapshot's
// are copied back with reflinks (on btrfs the copy shares the snapshot's data
// blocks, so it takes no time or space). The subvolume itself, its snapshots
// and anything mounted on it stay as they are. (Swapping in a new subvolume
// can't keep the snapshots: btrfs won't move a read-only snapshot, and the
// old code deleted the subvolume while it still held them, which failed.)
func rollbackBtrfs(ctx context.Context, path, id, ts string) error {
	snaps := filepath.Join(path, ".snapshots")
	src := filepath.Join(snaps, id)
	if info, err := os.Lstat(src); err != nil || !info.IsDir() {
		return errors.New("snapshot not found")
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	// Nothing is removed if a subvolume other than .snapshots is in it:
	// removing a subvolume's files isn't a restore of it.
	for _, e := range entries {
		if e.Name() == ".snapshots" {
			continue
		}
		if sub, _ := isSubvolume(filepath.Join(path, e.Name())); sub {
			return fmt.Errorf("%s holds the subvolume %s; restore that one on its own", path, e.Name())
		}
	}
	if out, err := snapshotCommand(ctx, "btrfs", "subvolume", "snapshot", "-r", path, filepath.Join(snaps, ts+"-pre-rollback")); err != nil {
		return fmt.Errorf("keep the current state: %s", truncate(out, 300))
	}
	for _, e := range entries {
		if e.Name() == ".snapshots" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(path, e.Name())); err != nil {
			return fmt.Errorf("clear %s (the state before is %s-pre-rollback): %w", path, ts, err)
		}
	}
	from, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range from {
		if e.Name() == ".snapshots" {
			continue
		}
		if out, err := snapshotCommand(ctx, "cp", "-a", "--reflink=auto", filepath.Join(src, e.Name()), path+"/"); err != nil {
			return fmt.Errorf("copy %s back (the state before is %s-pre-rollback): %s", e.Name(), ts, truncate(out, 300))
		}
	}
	return nil
}

// swapFolders puts restored in place of path (path moves to old first, and
// back if the second rename fails), then removes old. A failure to remove old
// is logged, not an error: the restore is done.
func swapFolders(path, restored, old string, remove func(string) error) error {
	if err := os.Rename(path, old); err != nil {
		return fmt.Errorf("move the current folder aside: %w", err)
	}
	if err := os.Rename(restored, path); err != nil {
		_ = os.Rename(old, path)
		return fmt.Errorf("put the restored folder in place: %w", err)
	}
	if err := remove(old); err != nil {
		logAuthPriv("rollback: the previous state is left at " + old + ": " + err.Error())
	}
	return nil
}

func stopUnits(ctx context.Context, units []string) []string {
	var stopped []string
	for _, u := range units {
		if out, err := snapshotCommand(ctx, "systemctl", "stop", u); err != nil {
			logAuthPriv(fmt.Sprintf("rollback: stop %s failed: %s", u, out))
			continue
		}
		stopped = append(stopped, u)
	}
	return stopped
}

func startUnits(units []string) {
	for _, u := range units {
		if out, err := snapshotCommand(context.Background(), "systemctl", "start", u); err != nil {
			logAuthPriv(fmt.Sprintf("rollback: start %s failed: %s", u, out))
		}
	}
}
