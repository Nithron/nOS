//go:build !windows

package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Files in a local snapshot (pre-v1 F-10): list a folder of one, and
// restore chosen files and folders from it into a new folder of the share,
// "Restored from snapshot <time>". Nothing in the share is overwritten.
//
// A snapshot is read-only, so the paths checked in it stay as checked. The
// share itself is not: its users can make links in it. So the copy goes
// into a folder the agent makes, root-only while it fills, and given the
// share's owner and mode once done; nothing is written through a path a
// user could have changed.

const (
	maxSnapshotEntries = 5000
	maxRestorePaths    = 1000
)

// restoreCopyTimeout bounds one restore. On Btrfs the copy is a reflink, so
// even a large folder takes little time and no space.
var restoreCopyTimeout = time.Hour

type snapshotEntry struct {
	Name  string    `json:"name"`
	Dir   bool      `json:"dir"`
	Link  bool      `json:"link,omitempty"`
	Size  int64     `json:"size"`
	MTime time.Time `json:"mtime"`
}

// snapshotDir checks a snapshot's path: a clean path of the form
// <subvolume>/.snapshots/<time>-<slug>, a real folder.
func snapshotDir(snap string) error {
	if !reSnapPath.MatchString(snap) || filepath.Clean(snap) != snap {
		return errors.New("invalid snapshot path")
	}
	fi, err := os.Lstat(snap)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errors.New("not a snapshot folder")
	}
	return nil
}

// inSnapshot resolves rel inside snap: no "..", nothing absolute, and no
// link on the way; the last part may be a link (it is listed or copied as
// one) when leafLink.
func inSnapshot(snap, rel string, leafLink bool) (string, error) {
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return snap, nil
	}
	clean := filepath.Clean(rel)
	if clean != rel || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return "", errors.New("invalid path in the snapshot")
	}
	parts := strings.Split(clean, "/")
	cur := snap
	for i, p := range parts {
		cur = filepath.Join(cur, p)
		fi, err := os.Lstat(cur)
		if err != nil {
			return "", err
		}
		if fi.Mode()&os.ModeSymlink != 0 && !(leafLink && i == len(parts)-1) {
			return "", errors.New("a link in the path")
		}
	}
	return cur, nil
}

func listSnapshotDir(snap, rel string) ([]snapshotEntry, error) {
	if err := snapshotDir(snap); err != nil {
		return nil, err
	}
	dir, err := inSnapshot(snap, rel, false)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []snapshotEntry{}
	for _, de := range des {
		if len(out) == maxSnapshotEntries {
			break
		}
		fi, err := de.Info()
		if err != nil {
			continue
		}
		out = append(out, snapshotEntry{
			Name: de.Name(), Dir: fi.IsDir(), Link: fi.Mode()&os.ModeSymlink != 0,
			Size: fi.Size(), MTime: fi.ModTime().UTC(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// restoreFolderName: "Restored from snapshot 2026-12-03 18-00-00 UTC" for
// <...>/.snapshots/20261203-180000-manual (snapshot names are in UTC).
func restoreFolderName(snap string) string {
	base := filepath.Base(snap)
	if len(base) >= 15 {
		d, t := base[:8], base[9:15]
		return fmt.Sprintf("Restored from snapshot %s-%s-%s %s-%s-%s UTC", d[:4], d[4:6], d[6:8], t[:2], t[2:4], t[4:6])
	}
	return "Restored from snapshot " + base
}

// restoreFromSnapshot copies paths from snap into a new folder at the
// share's top, and returns that folder's name. All or nothing: if a copy
// fails, the new folder goes again.
func restoreFromSnapshot(snap string, paths []string) (folder string, err error) {
	if err := snapshotDir(snap); err != nil {
		return "", err
	}
	if len(paths) == 0 || len(paths) > maxRestorePaths {
		return "", fmt.Errorf("between 1 and %d paths", maxRestorePaths)
	}
	type item struct{ src, rel string }
	var items []item
	for _, p := range paths {
		src, err := inSnapshot(snap, p, true)
		if err != nil {
			return "", fmt.Errorf("%s: %w", p, err)
		}
		if src == snap {
			return "", errors.New("pick files or folders in the snapshot, not the whole of it")
		}
		items = append(items, item{src, strings.Trim(filepath.Clean(p), "/")})
	}
	share := filepath.Dir(filepath.Dir(snap)) // <share>/.snapshots/<name>
	shareInfo, err := os.Lstat(share)
	if err != nil || !shareInfo.IsDir() {
		return "", errors.New("the snapshot's share is not there")
	}
	// A new folder, root-only while it fills ("(2)" and on if the name is taken).
	name := restoreFolderName(snap)
	var dest string
	for n := 1; ; n++ {
		try := name
		if n > 1 {
			try = fmt.Sprintf("%s (%d)", name, n)
		}
		dest = filepath.Join(share, try)
		if err := os.Mkdir(dest, 0o700); err == nil {
			name = try
			break
		} else if !errors.Is(err, os.ErrExist) || n == 100 {
			return "", err
		}
	}
	defer func() {
		if err != nil {
			// Ours alone (root-only until the end): nothing left half made.
			_ = os.RemoveAll(dest)
		}
	}()
	// The folders made here (the new one, and those on the way to a picked
	// path) take the share's owner and mode once the copy is done; what cp
	// copies keeps its own.
	made := []string{dest}
	for _, it := range items {
		target := filepath.Join(dest, it.rel)
		cur := dest
		for _, part := range strings.Split(filepath.Dir(it.rel), "/") {
			if part == "." {
				continue
			}
			cur = filepath.Join(cur, part)
			if err := os.Mkdir(cur, 0o700); err == nil {
				made = append(made, cur)
			} else if !errors.Is(err, os.ErrExist) {
				return "", err
			}
		}
		if out, err := runCombined(restoreCopyTimeout, "cp", "-a", "--reflink=auto", "--", it.src, target); err != nil {
			return "", fmt.Errorf("copy %s: %s", it.rel, truncate(strings.TrimSpace(string(out)), 300))
		}
	}
	for i := len(made) - 1; i >= 0; i-- { // the top folder last: users see it whole
		if err := chownLike(made[i], shareInfo); err != nil {
			return "", err
		}
	}
	return name, nil
}

// chownLike gives p the share folder's owner, group and mode.
func chownLike(p string, share os.FileInfo) error {
	st := share.Sys().(*syscall.Stat_t)
	if err := os.Lchown(p, int(st.Uid), int(st.Gid)); err != nil {
		return err
	}
	// setgid too: shares use it so new files take the share's group.
	return os.Chmod(p, share.Mode()&(os.ModePerm|os.ModeSetgid|os.ModeSticky))
}

func handleSnapshotFiles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		entries, err := listSnapshotDir(r.URL.Query().Get("snapshot"), r.URL.Query().Get("path"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "truncated": len(entries) == maxSnapshotEntries})
	case http.MethodPost:
		var req struct {
			Snapshot string   `json:"snapshot"`
			Paths    []string `json:"paths"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		folder, err := restoreFromSnapshot(req.Snapshot, req.Paths)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		logAuthPriv(fmt.Sprintf("snapshot.restore-files %s paths=%d into=%q", req.Snapshot, len(req.Paths), folder))
		writeJSON(w, http.StatusOK, map[string]any{"folder": folder, "restored": len(req.Paths)})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// nestedSubvolumes lists the subvolumes at the top of a share's folder
// (other than .snapshots): a rollback of the whole share refuses them
// (snapshot_rollback.go), so the restore plan says so first (F-10).
func nestedSubvolumes(path string) ([]string, error) {
	if err := snapshotTarget(path, "btrfs"); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, e := range entries {
		if e.Name() == ".snapshots" || !e.IsDir() {
			continue
		}
		if sub, _ := isSubvolume(filepath.Join(path, e.Name())); sub {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func handleSnapshotNested(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	nested, err := nestedSubvolumes(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"nested": nested})
}
