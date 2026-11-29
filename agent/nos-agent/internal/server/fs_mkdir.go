package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// FSMkdirRequest makes a pool's mount point (pool import). It used to make
// any folder as root, with any mode and owner, refusing only /, /etc, /boot
// and /root.
type FSMkdirRequest struct {
	Path string `json:"path"`
}

func handleFSMkdir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req FSMkdirRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if !validPoolMountpoint(req.Path) {
		writeErr(w, http.StatusBadRequest, "path: a pool mount point below /srv or /mnt")
		return
	}
	if err := noSymlinkOnPath(req.Path); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.MkdirAll(req.Path, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Sprintf("mkdir: %v", err))
		return
	}
	logAuthPriv("fs.mkdir " + req.Path)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// noSymlinkOnPath refuses a path whose existing parts include a symbolic
// link: making folders through one would make them wherever it points.
func noSymlinkOnPath(p string) error {
	cur := "/"
	for _, part := range strings.Split(strings.TrimPrefix(filepath.Clean(p), "/"), "/") {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symbolic link", cur)
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a folder", cur)
		}
	}
	return nil
}
