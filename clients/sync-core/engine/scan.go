package engine

import (
	"io/fs"
	"os"
	"path/filepath"

	"nos/clients/sync-core/db"
	"nos/clients/sync-core/hash"
)

// scanShare queues the changes made in root while the engine wasn't
// watching it, at start and on resume (pre-v1 #67: nothing looked, so a
// file added, edited or deleted while the app was closed or paused never
// synced). New and edited files are uploaded; files the database has as
// synced that are gone are deleted on the server. A folder that is missing,
// or has no files while the database knows some, is more likely an
// unmounted drive than everything deleted: nothing is deleted then.
func (e *Engine) scanShare(shareID, root string, excluded func(string) bool) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		e.logger.Warn().Str("folder", root).Msg("The share's folder is missing; changes made while closed are not looked for")
		return
	}
	entries, err := e.database.ListFiles(shareID)
	if err != nil {
		e.logger.Error().Err(err).Msg("Can't read the sync database; changes made while closed are not looked for")
		return
	}
	known := make(map[string]db.FileEntry, len(entries))
	for _, f := range entries {
		if f.Type == "file" {
			known[f.Path] = f
		}
	}
	seen := map[string]bool{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == root {
			return nil
		}
		if excluded(p) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		if entry, ok := known[rel]; !ok || changedSinceSync(entry, p) {
			e.dbErr("EnqueueOperation", e.database.EnqueueOperation(shareID, rel, "upload", 1))
			e.pendingUploads.Add(1)
		}
		return nil
	})
	if len(seen) == 0 {
		if len(known) > 0 {
			e.logger.Warn().Str("folder", root).Int("known", len(known)).Msg("The share's folder has no files: not deleting them on the server")
		}
		return
	}
	for rel, f := range known {
		if seen[rel] || f.SyncStatus != "synced" || excluded(filepath.Join(root, filepath.FromSlash(rel))) {
			continue
		}
		e.dbErr("EnqueueOperation", e.database.EnqueueOperation(shareID, rel, "delete_remote", 0))
	}
}

// changedSinceSync is whether the file at p differs from what was last
// synced: its size, or, when only its time changed, its content.
func changedSinceSync(entry db.FileEntry, p string) bool {
	info, err := os.Stat(p)
	if err != nil {
		return true
	}
	if info.Size() != entry.Size {
		return true
	}
	if info.ModTime().Equal(entry.ModTime) {
		return false
	}
	sum, err := hash.FileHash(p)
	return err != nil || sum != entry.LocalHash
}
