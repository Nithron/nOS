package engine

import (
	"errors"

	"nos/clients/sync-core/exclude"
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
