package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Problems is what needs the user (pre-v1 #79: the desktop app showed no
// errors or conflicts): files that didn't sync after their retries, and
// open conflicts.
type Problems struct {
	Failed    []FailedFile   `json:"failed"`
	Conflicts []OpenConflict `json:"conflicts"`
}

// FailedFile is an operation that failed after its retries.
type FailedFile struct {
	ID        int64  `json:"id"`
	ShareID   string `json:"share_id"`
	ShareName string `json:"share_name"`
	Path      string `json:"path"`
	Operation string `json:"operation"` // upload, download, delete_remote, ...
	Reason    string `json:"reason"`    // a plain sentence (PlainReason)
	Error     string `json:"error"`     // the raw error, shown after it
}

// OpenConflict is a conflict the user hasn't dismissed.
type OpenConflict struct {
	ID        int64     `json:"id"`
	ShareID   string    `json:"share_id"`
	ShareName string    `json:"share_name"`
	Path      string    `json:"path"`
	Kind      string    `json:"kind"`      // db.ConflictBothKept, ...
	CopyPath  string    `json:"copy_path"` // the conflict copy, when both were kept
	When      time.Time `json:"when"`
}

// Problems lists the failed files and open conflicts of every share (one no
// longer synced shows its id for a name).
func (e *Engine) Problems() (Problems, error) {
	p := Problems{Failed: []FailedFile{}, Conflicts: []OpenConflict{}}
	failed, err := e.database.AllFailedOperations()
	if err != nil {
		return p, fmt.Errorf("reading the failed files: %w", err)
	}
	for _, op := range failed {
		p.Failed = append(p.Failed, FailedFile{ID: op.ID, ShareID: op.ShareID, ShareName: e.getShareName(op.ShareID),
			Path: op.Path, Operation: op.Operation, Reason: PlainReason(op.Operation, op.LastError), Error: op.LastError})
	}
	conflicts, err := e.database.OpenConflicts()
	if err != nil {
		return p, fmt.Errorf("reading the conflicts: %w", err)
	}
	for _, c := range conflicts {
		if e.copyGone(c.ShareID, c.CopyPath) {
			// Settled: someone deleted the copy here, or resolved the
			// conflict on nOS or another device and the delete came down
			// (pre-v1 #82). Nothing is left to choose.
			if err := e.database.ResolveConflict(c.ID, "copy_removed"); err == nil {
				continue
			} else {
				e.logger.Error().Err(err).Int64("conflict", c.ID).Msg("close a settled conflict")
			}
		}
		p.Conflicts = append(p.Conflicts, OpenConflict{ID: c.ID, ShareID: c.ShareID, ShareName: e.getShareName(c.ShareID),
			Path: c.Path, Kind: c.Kind, CopyPath: c.CopyPath, When: c.CreatedAt})
	}
	return p, nil
}

// copyGone reports whether a conflict's copy is known to be gone from this
// computer: the share's folder is there and the copy isn't. (Not when it
// has none, the share isn't synced here, or its folder is missing, as on a
// drive that isn't mounted.)
func (e *Engine) copyGone(shareID, copyPath string) bool {
	if copyPath == "" {
		return false
	}
	name, ok := e.shareName(shareID)
	if !ok {
		return false
	}
	if fi, err := os.Stat(filepath.Join(e.cfg.SyncFolder, name)); err != nil || !fi.IsDir() {
		return false
	}
	local, err := e.LocalPath(shareID, copyPath)
	if err != nil {
		return false
	}
	_, err = os.Lstat(local)
	return errors.Is(err, os.ErrNotExist)
}

// RetryFailed makes a failed file due again (the caller starts a sync).
func (e *Engine) RetryFailed(id int64) error { return e.database.RetryFailed(id) }

// RetryAllFailed makes every failed file due again (the caller starts a
// sync).
func (e *Engine) RetryAllFailed() error {
	_, err := e.database.RetryAllFailed()
	return err
}

// DismissConflict takes a conflict off the list; its files stay as they are.
func (e *Engine) DismissConflict(id int64) error { return e.database.ResolveConflict(id, "dismissed") }

// LocalPath is where a share's file is on this computer; a path that would
// leave the share is refused.
func (e *Engine) LocalPath(shareID, rel string) (string, error) {
	name, ok := e.shareName(shareID)
	if !ok {
		return "", fmt.Errorf("the share %s isn't synced here", shareID)
	}
	return shareLocalPath(filepath.Join(e.cfg.SyncFolder, name), rel)
}

func (e *Engine) shareName(id string) (string, bool) {
	e.sharesMu.RLock()
	defer e.sharesMu.RUnlock()
	for _, s := range e.shares {
		if s.ID == id {
			return s.Name, true
		}
	}
	return "", false
}
