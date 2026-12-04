package server

// POST /api/v1/sync/files/{share_id}/delta: a sync client uploads only what
// changed in a file. The body lists operations that rebuild the new file
// from the current one: copy a range of the current file, or new bytes.
// nosd rebuilds the result next to the file, checks its SHA-256 against the
// client's, and only then writes it into the file (which keeps its owner and
// ACLs). (Clients always
// uploaded whole files: the server had no way to take a delta.)

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/pkg/httpx"
	nosync "nos/backend/nosd/pkg/sync"
)

// maxDeltaBody caps a delta request; a client with more new data uploads
// the whole file instead.
const maxDeltaBody = 64 << 20

// DeltaOp is one step: copy Size bytes at Offset of the current file, or
// append Data.
type DeltaOp struct {
	Offset int64  `json:"offset,omitempty"`
	Size   int64  `json:"size,omitempty"`
	Data   []byte `json:"data,omitempty"` // base64 in JSON
}

// deltaUploadResult is the file a delta upload wrote: its path, size and
// SHA-256.
type deltaUploadResult struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// DeltaUploadRequest rebuilds Path; SHA256 is what the result must hash to.
// BaseSHA256, when given, is the server version the delta was made against:
// the file must still be that version (pre-v1 #70).
type DeltaUploadRequest struct {
	Path       string    `json:"path"`
	SHA256     string    `json:"sha256"`
	BaseSHA256 string    `json:"base_sha256,omitempty"`
	Ops        []DeltaOp `json:"ops"`
}

// deltaBaseMatches reports whether target is still the version base names
// (always, when the client named none).
func deltaBaseMatches(hashOf func(string) (string, error), target, base string) bool {
	if base == "" {
		return true
	}
	sum, err := hashOf(target)
	return err == nil && strings.EqualFold(sum, base)
}

// writableShare is a share the caller may change (an owner).
func (h *SyncHandler) writableShare(r *http.Request, shareID string) (bool, string) {
	sh, ok := h.shareStore.Get(shareID)
	if !ok || sh.SyncDisabled {
		return false, ""
	}
	if _, write := h.access.ShareAccess(sh, r.Header.Get("X-Device-User-ID")); !write {
		return false, ""
	}
	return true, sh.Path
}

// UploadDelta handles POST /sync/files/{share_id}/delta.
func (h *SyncHandler) UploadDelta(w http.ResponseWriter, r *http.Request) {
	ok, sharePath := h.writableShare(r, chi.URLParam(r, "share_id"))
	if !ok {
		httpx.WriteTypedError(w, http.StatusNotFound, "share.not_found", "Share not found", 0)
		return
	}
	var req DeltaUploadRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxDeltaBody)).Decode(&req); err != nil {
		httpx.WriteTypedError(w, http.StatusBadRequest, "input.invalid", "Invalid request body (at most 64 MiB; upload the whole file instead)", 0)
		return
	}
	want, err := hex.DecodeString(req.SHA256)
	if err != nil || len(want) != sha256.Size {
		httpx.WriteTypedError(w, http.StatusBadRequest, "input.invalid", "sha256 must be the result's SHA-256 in hex", 0)
		return
	}
	target, err := nosync.ResolveInShare(sharePath, req.Path)
	if err != nil || target == sharePath {
		httpx.WriteTypedError(w, http.StatusBadRequest, "input.invalid", "path is outside the share", 0)
		return
	}
	size, err := applyDeltaLocked(h.writes, h.changeTracker.FileHash, sharePath, target, req, want)
	switch {
	case errors.Is(err, errDeltaBaseChanged):
		httpx.WriteTypedError(w, http.StatusPreconditionFailed, "sync.base_changed", "The file changed on the server since this device last synced it", 0)
		return
	case errors.Is(err, nosync.ErrOutsideShare):
		httpx.WriteTypedError(w, http.StatusBadRequest, "input.invalid", "path is outside the share", 0)
		return
	case errors.Is(err, errDeltaMismatch):
		httpx.WriteTypedError(w, http.StatusConflict, "sync.delta_mismatch", "The rebuilt file doesn't match: the file changed on the server; upload the whole file", 0)
		return
	case errors.Is(err, errDeltaTooLarge):
		httpx.WriteTypedError(w, http.StatusRequestEntityTooLarge, "sync.delta_too_large", "The result would be bigger than the current file plus the new data; upload the whole file", 0)
		return
	case errors.Is(err, os.ErrPermission):
		httpx.WriteTypedError(w, http.StatusForbidden, "sync.file_not_writable", "nOS may not write this file (its permissions)", 0)
		return
	case errors.Is(err, os.ErrNotExist):
		httpx.WriteTypedError(w, http.StatusNotFound, "sync.no_base", "There is no current file to apply a delta to", 0)
		return
	case err != nil:
		h.logger.Error().Err(err).Str("path", req.Path).Msg("delta upload")
		httpx.WriteTypedError(w, http.StatusBadRequest, "sync.delta_invalid", err.Error(), 0)
		return
	}
	writeJSON(w, deltaUploadResult{Path: req.Path, Size: size, SHA256: req.SHA256})
}

// applyDeltaLocked checks that target is still the version the delta was
// made against and applies it, holding target's write lock throughout: the
// same lock WebDAV's checked writes and conflict resolutions take (pre-v1
// found 139: without it, a checked PUT made between the rebuild and the
// write was overwritten).
func applyDeltaLocked(locks *pathLocks, hashOf func(string) (string, error), sharePath, target string, req DeltaUploadRequest, want []byte) (int64, error) {
	defer locks.lock(target)()
	if !deltaBaseMatches(hashOf, target, req.BaseSHA256) {
		return 0, errDeltaBaseChanged
	}
	// Opened with every part of the path inside the share (pre-v1 found
	// 136: a link made after the check above was followed).
	file, err := nosync.OpenInShare(sharePath, req.Path, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return applyDeltaTo(file, req.Ops, want)
}

var (
	errDeltaBaseChanged = errors.New("the file changed on the server since the delta's base")
	errDeltaMismatch    = errors.New("the rebuilt file's hash doesn't match")
	errDeltaTooLarge    = errors.New("the result would be bigger than the current file plus the new data")
)

// applyDelta rebuilds target from its current content and ops into a
// temporary file in the same folder and checks its hash; only then does it
// write the result into target itself. On any error before that, target is
// unchanged.
//
// The result goes into the file, not a new file renamed over it: the file
// keeps its inode, so its owner, group and POSIX ACLs, which nosd (running
// as nos, without CAP_CHOWN) could not set on a new file (pre-v1 #36: an
// SMB user's file became nos:nos and lost its ACL entries). WebDAV uploads
// write in place the same way. The one descriptor reads the current content
// and takes the result, so the path is opened once.
func applyDelta(target string, ops []DeltaOp, want []byte) (int64, error) {
	file, err := os.OpenFile(target, os.O_RDWR|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return applyDeltaTo(file, ops, want)
}

// applyDeltaTo is applyDelta on a file already open for reading and writing.
func applyDeltaTo(file *os.File, ops []DeltaOp, want []byte) (int64, error) {
	target := file.Name()
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("not a regular file")
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".nos-delta-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	written, err := rebuild(tmp, file, info.Size(), ops, want)
	if err != nil {
		return 0, err
	}
	return written, overwrite(file, tmp, written)
}

// rebuild writes ops' result to out and checks it hashes to want. The result
// may be at most the current file's size plus the new data the ops carry:
// copies of the same range could otherwise fill the disk from a small
// request (pre-v1 #36); a client with such a file uploads it whole.
func rebuild(out io.Writer, base io.ReaderAt, baseSize int64, ops []DeltaOp, want []byte) (int64, error) {
	limit := baseSize
	for _, op := range ops {
		limit += int64(len(op.Data))
	}
	h := sha256.New()
	w := io.MultiWriter(out, h)
	var written int64
	for i, op := range ops {
		var n int64
		var err error
		switch {
		case op.Data != nil && op.Size == 0 && op.Offset == 0:
			var m int
			m, err = w.Write(op.Data)
			n = int64(m)
		case op.Data == nil && op.Size > 0 && op.Offset >= 0 && op.Offset+op.Size <= baseSize:
			if written+op.Size > limit {
				return 0, errDeltaTooLarge
			}
			n, err = io.Copy(w, io.NewSectionReader(base, op.Offset, op.Size))
		default:
			return 0, fmt.Errorf("operation %d: a copy within the current file (%d bytes) or data", i, baseSize)
		}
		written += n
		if err != nil {
			return 0, err
		}
	}
	if !bytesEqual(h.Sum(nil), want) {
		return 0, errDeltaMismatch
	}
	return written, nil
}

// overwrite puts src's first size bytes into dst from the start and cuts dst
// to that size. On btrfs the copy shares src's blocks (copy_file_range).
func overwrite(dst, src *os.File, size int64) error {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := dst.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := io.Copy(dst, io.LimitReader(src, size)); err != nil {
		return err
	}
	if err := dst.Truncate(size); err != nil {
		return err
	}
	return dst.Sync()
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var d byte
	for i := range a {
		d |= a[i] ^ b[i]
	}
	return d == 0
}
