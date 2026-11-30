package engine

import (
	"context"
	"fmt"
	"os"
	"strings"

	"nos/clients/sync-core/api"
)

// isSHA256 reports whether s is a SHA-256 in hex (what the database keeps
// for a file since full hashes are recorded).
func isSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

// syncedVersion is the precondition naming the version of path this device
// last synced, by its SHA-256; none when the database has no full hash.
func (e *Engine) syncedVersion(shareID, path string) api.Precondition {
	entry, err := e.database.GetFile(shareID, path)
	if err != nil || entry == nil || !isSHA256(entry.RemoteHash) {
		return api.Precondition{}
	}
	return api.Precondition{Hash: entry.RemoteHash}
}

// uploadPrecondition is what an upload of path requires of the server's
// copy (pre-v1 #70): the version last synced; for a file the database
// doesn't know, that the server has none; nothing when the database has no
// full hash (as before).
func (e *Engine) uploadPrecondition(shareID, path string) api.Precondition {
	entry, err := e.database.GetFile(shareID, path)
	if err == nil && entry == nil {
		return api.Precondition{Absent: true}
	}
	return e.syncedVersion(shareID, path)
}

// changedOnServer handles an upload refused because the server's copy
// isn't the version this device last synced: another device changed it
// (pre-v1 #70: the upload went over that change). The same content is
// simply recorded as synced. Under "keep_local" the local version is sent
// regardless; otherwise the conflict policy decides, the server's version
// as the remote one (by default: the local one kept as a conflict copy).
func (e *Engine) changedOnServer(ctx context.Context, shareID, remotePath, localPath, sum string, info os.FileInfo) error {
	meta, err := e.apiClient.FileMetadata(ctx, shareID, remotePath)
	if err != nil {
		return fmt.Errorf("the file changed on the server, and its details couldn't be read: %w", err)
	}
	if strings.EqualFold(meta.Hash, sum) {
		e.recordSynced(shareID, remotePath, info, sum)
		e.pendingUploads.Add(-1)
		return nil
	}
	if e.cfg.ConflictPolicy == "keep_local" {
		if err := e.webdav.Upload(ctx, shareID, localPath, remotePath); err != nil {
			return err
		}
		e.recordSynced(shareID, remotePath, info, sum)
		e.pendingUploads.Add(-1)
		return nil
	}
	e.logger.Warn().Str("path", remotePath).Msg("Another device changed this file since it was last synced")
	e.handleConflict(shareID, remotePath, info.ModTime(), sum, *meta)
	e.pendingUploads.Add(-1)
	return nil
}
