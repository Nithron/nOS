package engine

import (
	"errors"

	"nos/clients/sync-core/exclude"
	"nos/clients/sync-core/selection"
)

// errTooLarge: the file is larger than the share takes (its max_sync_size).
var errTooLarge = errors.New("larger than nOS syncs")

// excluded reports whether a share's path is left alone: the share's list
// from the server and the user's own patterns (pre-v1 #81).
func (e *Engine) excluded(shareID, relPath string) bool {
	e.sharesMu.RLock()
	var list []string
	for _, s := range e.shares {
		if s.ID == shareID {
			list = s.ExcludePatterns
			break
		}
	}
	e.sharesMu.RUnlock()
	return exclude.Match(relPath, exclude.ForShare(list, e.cfg.GetExcludePatterns()))
}

// maxSyncSize is the largest file a share syncs (0: no limit).
func (e *Engine) maxSyncSize(shareID string) int64 {
	e.sharesMu.RLock()
	defer e.sharesMu.RUnlock()
	for _, s := range e.shares {
		if s.ID == shareID {
			return s.MaxSyncSize
		}
	}
	return 0
}

// inScope reports whether a path syncs with the folders chosen in its
// share (pre-v1 F-13): all of it when none are.
func (e *Engine) inScope(shareID, rel string, isDir bool) bool {
	return selection.InScope(e.cfg.GetSelection(shareID), rel, isDir)
}

// forgetOutOfScope drops the database's entries of paths no longer chosen:
// their files stay here and on the server, and nothing about them is sent
// or deleted later on either side (F-13).
func (e *Engine) forgetOutOfScope(shareID string) {
	entries, err := e.database.ListFiles(shareID)
	if err != nil {
		e.logger.Error().Err(err).Msg("Can't read the sync database; paths left out are forgotten later")
		return
	}
	for _, f := range entries {
		if !e.inScope(shareID, f.Path, f.Type == "dir") {
			e.dbErr("DeleteFile", e.database.DeleteFile(shareID, f.Path))
		}
	}
}

// ForgetShare drops a share's entries from the database: turned off, its
// files stay on both sides and nothing about them is sent or deleted later
// (F-13). Turned on again, it comes down as on the first sync.
func (e *Engine) ForgetShare(shareID string) error {
	return e.database.DeleteFilesByShare(shareID)
}
