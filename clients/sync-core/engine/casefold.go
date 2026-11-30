package engine

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/db"
)

// otherCaseName reports a file in localPath's folder whose name differs from
// localPath's only in case, which a file system that ignores case (Windows,
// macOS) takes for the same file (pre-v1 #73). Only when something answers
// to localPath but no entry has exactly its name. Tests replace it.
var otherCaseName = func(localPath string) (string, bool) {
	if _, err := os.Lstat(localPath); err != nil {
		return "", false
	}
	dir, base := filepath.Split(localPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	for _, en := range entries {
		if en.Name() == base {
			return "", false
		}
	}
	for _, en := range entries {
		if strings.EqualFold(en.Name(), base) {
			return en.Name(), true
		}
	}
	return "", false
}

// caseCollision checks a server file the database doesn't know against the
// folder: one whose name differs only in case is already here, and this
// file system can't hold both. The server's file isn't downloaded over it:
// it stays on the server, only the one here syncs on this computer, and a
// conflict says why. True when it was such a collision.
func (e *Engine) caseCollision(shareID, localPath string, change api.FileChange) bool {
	if entry, err := e.database.GetFile(shareID, change.Path); err != nil || entry != nil {
		return false
	}
	other, clash := otherCaseName(localPath)
	if !clash {
		return false
	}
	e.logger.Warn().Str("share", shareID).Str("path", change.Path).Str("here", other).
		Msg("Not downloaded: a file whose name differs only in case is here, and this file system can't hold both")
	e.dbErr("LogActivity", e.database.LogActivity(shareID, change.Path, "download", "conflict",
		"a file named "+other+" is here; this file system doesn't tell the names apart", 0))
	e.dbErr("AddConflict", e.database.AddConflict(&db.Conflict{
		ShareID:       shareID,
		Path:          change.Path,
		Kind:          db.ConflictCaseClash,
		RemoteHash:    change.Hash,
		RemoteModTime: change.MTime,
		CreatedAt:     time.Now(),
	}))
	return true
}
