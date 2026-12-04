package server

// Sync conflicts (pre-v1 #82). A sync client that keeps both versions of a
// file reports the conflict (POST /sync/conflicts); the user's devices and
// the web interface list them; a resolution acts on the two files on nOS
// and the devices follow through their change lists. See conflict.go in
// pkg/sync for the model.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/pkg/httpx"
	nosync "nos/backend/nosd/pkg/sync"
)

// maxConflictReport caps a report's body.
const maxConflictReport = 64 << 10

// conflictReportRequest is a device's report: the file, the copy it put
// beside it, and both versions as the device saw them. nOS fills in each
// version from its own file when that file is there.
type conflictReportRequest struct {
	ShareID       string             `json:"share_id"`
	Path          string             `json:"path"`
	CopyPath      string             `json:"copy_path"`
	LocalVersion  nosync.FileVersion `json:"local_version"`
	RemoteVersion nosync.FileVersion `json:"remote_version"`
}

// errConflict* are the reasons a resolution can't be carried out.
var (
	errConflictCopyMissing    = errors.New("the copy is not on nOS")
	errConflictCopyIncomplete = errors.New("the copy on nOS is not the device's version (yet)")
	errConflictChanged        = errors.New("the file changed on nOS since the conflict")
	errNotRegular             = errors.New("not a regular file")
)

// ReportConflict handles POST /sync/conflicts (a sync device only).
func (h *SyncHandler) ReportConflict(w http.ResponseWriter, r *http.Request) {
	deviceID := r.Header.Get("X-Device-ID")
	if deviceID == "" {
		httpx.WriteTypedError(w, http.StatusForbidden, "conflict.device_only", "Only a sync device reports conflicts", 0)
		return
	}
	var req conflictReportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxConflictReport)).Decode(&req); err != nil {
		httpx.WriteTypedError(w, http.StatusBadRequest, "input.invalid", "Invalid request body", 0)
		return
	}
	req.Path, req.CopyPath = cleanSharePath(req.Path), cleanSharePath(req.CopyPath)
	if req.ShareID == "" || req.Path == "" || req.CopyPath == "" || req.Path == req.CopyPath {
		httpx.WriteTypedError(w, http.StatusBadRequest, "input.invalid", "share_id, path and copy_path (another file) are required", 0)
		return
	}
	share, ok := h.readableShare(r, req.ShareID)
	if !ok {
		httpx.WriteTypedError(w, http.StatusNotFound, "share.not_found", "Share not found", 0)
		return
	}
	file, err1 := nosync.ResolveInShare(share.Path, req.Path)
	copyFile, err2 := nosync.ResolveInShare(share.Path, req.CopyPath)
	if err1 != nil || err2 != nil || file == share.Path || copyFile == share.Path {
		httpx.WriteTypedError(w, http.StatusBadRequest, "input.invalid", "path and copy_path must be files in the share", 0)
		return
	}
	report := nosync.ConflictReport{
		ShareID: req.ShareID, DeviceID: deviceID, Path: req.Path, CopyPath: req.CopyPath,
		Local: req.LocalVersion, Remote: req.RemoteVersion,
	}
	if v, ok := h.versionOf(file); ok {
		report.Remote = v
	}
	// The device's own hash says what its version is; the copy may still be
	// uploading, so nOS's reading of it fills in only what the device left
	// out (the phones report after uploading).
	if v, ok := h.versionOf(copyFile); ok {
		report.CopySeen = true
		if report.Local.Hash == "" {
			report.Local = v
		}
	}
	conflict, created, err := h.conflictStore.Report(report)
	if errors.Is(err, nosync.ErrTooManyConflicts) {
		httpx.WriteTypedError(w, http.StatusConflict, "conflict.too_many", "This device has too many open conflicts; settle some first", 0)
		return
	}
	if err != nil {
		h.logger.Error().Err(err).Str("share_id", req.ShareID).Msg("record a sync conflict")
		httpx.WriteTypedError(w, http.StatusInternalServerError, "conflict.save_failed", "Could not record the conflict", 0)
		return
	}
	if created {
		h.activityStore.RecordActivity(deviceID, req.ShareID, nosync.ActivityConflict, req.Path, report.Local.Size)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(conflict)
}

// cleanSharePath is a client's share-relative path with "/" separators
// and no leading "/", or "" when it climbs with "..".
func cleanSharePath(p string) string {
	p = strings.Trim(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
	if slices.Contains(strings.Split(p, "/"), "..") {
		return ""
	}
	return path.Clean(p)
}

// versionOf is the file at path as a conflict side; ok is false when it
// isn't a regular file there (a symbolic link is not followed).
func (h *SyncHandler) versionOf(path string) (nosync.FileVersion, bool) {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return nosync.FileVersion{}, false
	}
	sum, err := h.changeTracker.FileHash(path)
	if err != nil {
		return nosync.FileVersion{}, false
	}
	return nosync.FileVersion{Hash: sum, Size: fi.Size(), Modified: fi.ModTime()}, true
}

// sweepConflicts brings the open conflicts up to date with the files: a
// copy that was on nOS and is gone closes its conflict.
func (h *SyncHandler) sweepConflicts() {
	err := h.conflictStore.Sweep(func(c *nosync.SyncConflict) (bool, bool) {
		sh, ok := h.shareStore.Get(c.ShareID)
		if !ok {
			return false, false
		}
		p, err := nosync.ResolveInShare(sh.Path, c.CopyPath)
		if err != nil {
			return false, false
		}
		_, err = os.Lstat(p)
		switch {
		case err == nil:
			return true, true
		case errors.Is(err, os.ErrNotExist):
			return false, true
		default:
			return false, false
		}
	})
	if err != nil {
		h.logger.Error().Err(err).Msg("update the sync conflicts")
	}
}

// ListConflicts handles GET /sync/conflicts: the caller's device's
// conflicts, or all of the signed-in user's devices', newest first.
func (h *SyncHandler) ListConflicts(w http.ResponseWriter, r *http.Request) {
	devices, _, ok := h.requireCaller(w, r)
	if !ok {
		return
	}
	h.sweepConflicts()
	shareID := r.URL.Query().Get("share_id")
	unresolvedOnly := r.URL.Query().Get("unresolved_only") == "true"
	writeJSON(w, h.conflictStore.ListConflicts(shareID, devices, unresolvedOnly))
}

// callerConflict is the conflict in the URL if the caller may see it.
func (h *SyncHandler) callerConflict(w http.ResponseWriter, r *http.Request) (*nosync.SyncConflict, string, bool) {
	devices, actor, ok := h.requireCaller(w, r)
	if !ok {
		return nil, "", false
	}
	// Another user's conflict is "not found" too.
	c, err := h.conflictStore.GetConflict(chi.URLParam(r, "conflict_id"))
	if err != nil || !slices.Contains(devices, c.DeviceID) {
		httpx.WriteTypedError(w, http.StatusNotFound, "conflict.not_found", "Conflict not found", 0)
		return nil, "", false
	}
	return c, actor, true
}

// GetConflict handles GET /sync/conflicts/{conflict_id}.
func (h *SyncHandler) GetConflict(w http.ResponseWriter, r *http.Request) {
	if c, _, ok := h.callerConflict(w, r); ok {
		writeJSON(w, c)
	}
}

// conflictResolveRequest is how to settle a conflict.
type conflictResolveRequest struct {
	Resolution nosync.ConflictResolution `json:"resolution"`
}

// ResolveConflict handles PUT /sync/conflicts/{conflict_id}: keep_remote
// deletes the copy, keep_local puts the copy's content into the file and
// deletes the copy, keep_both leaves both. It needs write access to the
// share.
func (h *SyncHandler) ResolveConflict(w http.ResponseWriter, r *http.Request) {
	var req conflictResolveRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxConflictReport)).Decode(&req); err != nil {
		httpx.WriteTypedError(w, http.StatusBadRequest, "input.invalid", "Invalid request body", 0)
		return
	}
	switch req.Resolution {
	case nosync.ResolutionKeepLocal, nosync.ResolutionKeepRemote, nosync.ResolutionKeepBoth:
	default:
		httpx.WriteTypedError(w, http.StatusBadRequest, "input.invalid", "resolution is keep_local, keep_remote or keep_both", 0)
		return
	}
	c, actor, ok := h.callerConflict(w, r)
	if !ok {
		return
	}
	// A conflict closed because its copy went (perhaps by a resolution
	// running at the same time) may still take a real resolution.
	if c.Resolved && c.ResolvedBy != nosync.ResolvedByCopyRemoved {
		writeJSON(w, c)
		return
	}
	writable, sharePath := h.writableShare(r, c.ShareID)
	if !writable {
		httpx.WriteTypedError(w, http.StatusForbidden, "share.read_only", "You may not change files in this share", 0)
		return
	}
	err := h.applyResolution(sharePath, c, req.Resolution)
	switch {
	case errors.Is(err, errConflictCopyMissing):
		httpx.WriteTypedError(w, http.StatusConflict, "conflict.copy_missing", "The device's version is not on nOS: it hasn't been uploaded yet, or the copy was deleted", 0)
		return
	case errors.Is(err, errConflictCopyIncomplete):
		httpx.WriteTypedError(w, http.StatusConflict, "conflict.copy_incomplete", "The device's version isn't fully on nOS yet; try again once the device has synced", 0)
		return
	case errors.Is(err, errConflictChanged):
		httpx.WriteTypedError(w, http.StatusConflict, "conflict.changed", "The file changed on nOS since the conflict; compare the two files again", 0)
		return
	case errors.Is(err, os.ErrPermission):
		httpx.WriteTypedError(w, http.StatusForbidden, "sync.file_not_writable", "nOS may not change these files (their permissions)", 0)
		return
	case err != nil:
		h.logger.Error().Err(err).Str("conflict", c.ID).Msg("resolve a sync conflict")
		httpx.WriteTypedError(w, http.StatusInternalServerError, "conflict.resolve_failed", "Could not change the files", 0)
		return
	}
	resolved, err := h.conflictStore.ResolveConflict(c.ID, req.Resolution, actor)
	if err != nil {
		h.logger.Error().Err(err).Str("conflict", c.ID).Msg("record a conflict's resolution")
		httpx.WriteTypedError(w, http.StatusInternalServerError, "conflict.save_failed", "The files were changed, but the conflict could not be marked resolved", 0)
		return
	}
	writeJSON(w, resolved)
}

// applyResolution changes the conflict's files on nOS, under both paths'
// write locks (in a fixed order).
func (h *SyncHandler) applyResolution(sharePath string, c *nosync.SyncConflict, res nosync.ConflictResolution) error {
	if res == nosync.ResolutionKeepBoth {
		return nil
	}
	file, err := nosync.ResolveInShare(sharePath, c.Path)
	if err != nil {
		return err
	}
	copyFile, err := nosync.ResolveInShare(sharePath, c.CopyPath)
	if err != nil {
		return err
	}
	first, second := file, copyFile
	if second < first {
		first, second = second, first
	}
	defer h.writes.lock(first)()
	defer h.writes.lock(second)()

	if res == nosync.ResolutionKeepRemote {
		// A copy already gone (or replaced by a folder) leaves nothing to do.
		err := removeRegular(copyFile)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, errConflictCopyMissing) {
			return nil
		}
		return err
	}
	return keepCopy(file, copyFile, c.LocalVersion.Hash, c.RemoteVersion.Hash)
}

// keepCopy puts the copy's content into file and deletes the copy. The
// copy must be the device's version (localHash: not one still uploading),
// and file still the version the conflict recorded (remoteHash), or gone.
// Neither path's last part may be a symbolic link. The content goes into
// the file itself, which keeps its owner, group and ACLs (as a delta upload
// does, pre-v1 #36); a missing file becomes the copy. A failed write can
// leave the file part-written, as with a delta; the copy stays, so the
// choice can be made again.
func keepCopy(file, copyFile, localHash, remoteHash string) error {
	src, err := openRegular(copyFile, os.O_RDONLY)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, errNotRegular) {
		return errConflictCopyMissing
	}
	if err != nil {
		return err
	}
	defer src.Close()
	if localHash == "" {
		return errConflictCopyIncomplete
	}
	if sum, err := hashOf(src); err != nil {
		return err
	} else if !strings.EqualFold(sum, localHash) {
		return errConflictCopyIncomplete
	}
	dst, err := openRegular(file, os.O_RDWR)
	if errors.Is(err, os.ErrNotExist) {
		src.Close()
		return os.Rename(copyFile, file)
	}
	if errors.Is(err, errNotRegular) {
		return errConflictChanged
	}
	if err != nil {
		return err
	}
	defer dst.Close()
	// With no recorded version, any file there now is one nobody compared.
	if remoteHash == "" {
		return errConflictChanged
	}
	if sum, err := hashOf(dst); err != nil {
		return err
	} else if !strings.EqualFold(sum, remoteHash) {
		return errConflictChanged
	}
	info, err := src.Stat()
	if err != nil {
		return err
	}
	if err := overwrite(dst, src, info.Size()); err != nil {
		return err
	}
	return removeRegular(copyFile)
}

// openRegular opens path without following a symbolic link in its last
// part, and only if it is a regular file.
func openRegular(path string, flag int) (*os.File, error) {
	f, err := os.OpenFile(path, flag|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, syscall.ELOOP) {
		return nil, errNotRegular
	}
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		f.Close()
		if err == nil {
			err = errNotRegular
		}
		return nil, err
	}
	return f, nil
}

// hashOf is the SHA-256 of f's content, read from the start.
func hashOf(f *os.File) (string, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// removeRegular deletes path if it is a regular file (never a folder or a
// link's target).
func removeRegular(name string) error {
	fi, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return errConflictCopyMissing
	}
	return os.Remove(name)
}
