package engine

import (
	"fmt"
	"nos/clients/sync-core/api"
	"nos/clients/sync-core/hash"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Server changes: applying what nosd reports (downloads, deltas, deletes),
// and telling the engine's own changes on disk from the user's. Split from
// engine.go (pre-v1 #93).

// ownChangeGrace is how long after the engine changed a path the watcher's
// events for it are taken as the engine's own (the watcher debounces for
// 500 ms).
const ownChangeGrace = 3 * time.Second

// markOwnChange records that the engine is changing rel (and what is in it)
// in shareName, from now until ownChangeGrace after the last mark.
func (e *Engine) markOwnChange(shareName, rel string) {
	e.ownChanges.Store(shareName+"\x00"+filepath.ToSlash(filepath.Clean(rel)), time.Now().Add(ownChangeGrace))
}

// isOwnChange reports whether rel, or a folder it is in, is being changed by
// the engine.
func (e *Engine) isOwnChange(shareName, rel string) bool {
	now := time.Now()
	for p := filepath.ToSlash(filepath.Clean(rel)); p != "." && p != "/" && p != ""; p = path.Dir(p) {
		key := shareName + "\x00" + p
		if until, ok := e.ownChanges.Load(key); ok {
			if now.Before(until.(time.Time)) {
				return true
			}
			e.ownChanges.Delete(key)
		}
	}
	return false
}

func (e *Engine) processRemoteChange(shareID, shareName string, change api.FileChange) error {
	// Marked before and again after: the watcher reports the change once it
	// is done, after its debounce.
	e.markOwnChange(shareName, change.Path)
	defer e.markOwnChange(shareName, change.Path)
	sharePath := filepath.Join(e.cfg.SyncFolder, shareName)
	// Only inside the share's folder (pre-v1 #76).
	localPath, err := shareLocalPath(sharePath, change.Path)
	if err != nil {
		return err
	}
	// A path left out here isn't downloaded, nor deleted (pre-v1 #81), nor
	// one in a folder not chosen (F-13).
	// (nosd sends a move as a deletion and a creation, so a file moved out
	// of the chosen folders on the server leaves them here too.)
	if e.excluded(shareID, change.Path) || !e.inScope(shareID, change.Path, change.IsDir) {
		return nil
	}

	switch change.Type {
	case api.ChangeCreate, api.ChangeModify:
		if change.IsDir {
			return os.MkdirAll(localPath, 0755)
		}

		// README.md here and Readme.md on the server, on a file system
		// that ignores case: not written over (pre-v1 #73).
		if e.caseCollision(shareID, localPath, change) {
			return nil
		}

		if info, err := os.Stat(localPath); err == nil && !info.IsDir() {
			download, err := e.needsDownload(shareID, localPath, info, change)
			if err != nil || !download {
				return err
			}
		}

		// Download the file
		e.currentFile.Store(change.Path)
		e.pendingDownloads.Add(1)
		defer e.pendingDownloads.Add(-1)

		if err := e.downloadFile(shareID, shareName, change.Path, localPath); err != nil {
			return err
		}

		info, err := os.Stat(localPath)
		if err != nil {
			return err
		}
		sum, err := hash.FileHash(localPath)
		if err != nil {
			return err
		}
		e.recordSynced(shareID, change.Path, info, sum)
		return nil

	case api.ChangeDelete:
		return e.applyRemoteDelete(shareID, change.Path, localPath)

	}

	return nil
}

// applyRemoteDelete removes what the server deleted, but only what is
// unchanged here since it was last synced. A file edited here, or new here
// and never synced, is kept and queued for upload again: deleting it would
// lose work that exists nowhere else. (It used to RemoveAll the path, edits
// and new files in a deleted folder included.) Folders are removed once
// nothing is left in them.
func (e *Engine) applyRemoteDelete(shareID, relPath, localPath string) error {
	info, err := os.Lstat(localPath)
	if os.IsNotExist(err) {
		return e.database.DeleteFile(shareID, relPath)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return e.deleteIfSynced(shareID, relPath, localPath)
	}
	root := filepath.Dir(localPath)
	var dirs []string
	err = filepath.WalkDir(localPath, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		return e.deleteIfSynced(shareID, filepath.ToSlash(filepath.Join(filepath.Dir(relPath), rel)), p)
	})
	if err != nil {
		return err
	}
	// Deepest first; a folder that still holds a kept file stays.
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}
	return e.database.DeleteFile(shareID, relPath)
}

// deleteIfSynced removes one file deleted on the server when its content is
// the version last synced; otherwise it keeps it and queues an upload.
func (e *Engine) deleteIfSynced(shareID, relPath, localPath string) error {
	entry, _ := e.database.GetFile(shareID, relPath)
	sides := Sides{}
	if entry != nil {
		sides.BaseLocal, sides.BaseRemote = entry.LocalHash, entry.RemoteHash
	}
	if sides.BaseLocal != "" {
		sum, err := hash.FileHash(localPath)
		if err != nil {
			return err
		}
		sides.Local = sum
	} else {
		sides.Local = unknownHash // never synced: new here
	}
	if Decide(sides) == ActDeleteHere {
		if err := os.Remove(localPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return e.database.DeleteFile(shareID, relPath)
	}
	e.logger.Warn().Str("share", shareID).Str("path", relPath).
		Msg("Deleted on the server but changed here: kept and uploaded again")
	e.dbErr("LogActivity", e.database.LogActivity(shareID, relPath, "delete", "kept", "changed here since the last sync", 0))
	return e.database.EnqueueOperation(shareID, relPath, "upload", 1)
}

// unknownHash stands for a hash not known (it matches no real one).
const unknownHash = "?"

// needsDownload decides what a server change to a file that exists here
// means, comparing full hashes with the version both sides last had:
//   - the server's version is the one last synced: nothing new there (often
//     this device's own upload coming back); local edits go up as queued;
//   - the local file already is the server's version: just record it;
//   - the local file is unchanged since the last sync: download;
//   - both changed: a conflict (handleConflict keeps both by default).
func (e *Engine) needsDownload(shareID, localPath string, info os.FileInfo, change api.FileChange) (bool, error) {
	entry, _ := e.database.GetFile(shareID, change.Path)
	sides := Sides{Remote: change.Hash}
	if sides.Remote == "" {
		sides.Remote = unknownHash
	}
	if entry != nil {
		sides.BaseLocal, sides.BaseRemote = entry.LocalHash, entry.RemoteHash
	}
	// The server's version is the one last synced: nothing new there.
	if sides.BaseRemote != "" && sides.Remote == sides.BaseRemote {
		return false, nil
	}
	localHash, err := hash.FileHash(localPath)
	if err != nil {
		return false, err
	}
	sides.Local = localHash
	switch Decide(sides) {
	case ActRecord:
		e.recordSynced(shareID, change.Path, info, localHash)
		return false, nil
	case ActDownload:
		return true, nil
	case ActConflict:
		e.handleConflict(shareID, change.Path, info.ModTime(), localHash, change)
	}
	return false, nil
}

func (e *Engine) downloadFile(shareID, shareName, remotePath, localPath string) error {
	// Use delta sync for large files
	if info, err := os.Stat(localPath); err == nil && info.Size() > hash.DefaultBlockSize {
		return e.deltaDownload(shareID, shareName, remotePath, localPath)
	}

	// Regular download
	if err := e.webdav.Download(e.ctx, shareID, remotePath, localPath); err != nil {
		e.dbErr("LogActivity", e.database.LogActivity(shareID, remotePath, "download", "error", err.Error(), 0))
		return err
	}

	info, _ := os.Stat(localPath)
	size := int64(0)
	if info != nil {
		size = info.Size()
	}
	e.downloadedBytes.Add(size)
	e.dbErr("LogActivity", e.database.LogActivity(shareID, remotePath, "download", "success", "", size))

	return nil
}

func (e *Engine) deltaDownload(shareID, shareName, remotePath, localPath string) error {
	full := func() error { return e.webdav.Download(e.ctx, shareID, remotePath, localPath) }

	// Get remote block hashes
	remoteHashes, err := e.apiClient.GetBlockHashes(e.ctx, shareID, remotePath, hash.DefaultBlockSize)
	if err != nil {
		// Fall back to regular download
		return full()
	}

	// Nothing to do only when the whole files are the same: every block of
	// the server's file being here doesn't say so (another order, fewer
	// blocks), and it was taken for "identical" (pre-v1 #75).
	if remoteHashes.Hash != "" {
		if localSum, err := hash.FileHash(localPath); err == nil && strings.EqualFold(localSum, remoteHashes.Hash) {
			return nil
		}
	}

	// Blocks of the server's size, or none would match.
	localHashes, err := hash.ComputeBlockHashes(localPath, int(remoteHashes.BlockSize))
	if err != nil {
		return full()
	}
	localBlocks := make(map[string]hash.BlockHash, len(localHashes.Blocks))
	for _, lb := range localHashes.Blocks {
		if _, seen := localBlocks[lb.StrongHash]; !seen {
			localBlocks[lb.StrongHash] = lb
		}
	}

	tmpPath := localPath + ".nstmp"
	if err := e.rebuildFromBlocks(shareID, remotePath, localPath, tmpPath, remoteHashes, localBlocks); err != nil {
		_ = os.Remove(tmpPath)
		e.logger.Info().Err(err).Str("path", remotePath).Msg("Delta download not used; downloading the whole file")
		return full()
	}
	if err := os.Rename(tmpPath, localPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// rebuildFromBlocks writes the server's file to tmpPath from the blocks
// here and ranges of the server's file, and checks the result against the
// server's SHA-256 (pre-v1 #75: it was never checked).
func (e *Engine) rebuildFromBlocks(shareID, remotePath, localPath, tmpPath string, remote *api.BlockHashResponse, local map[string]hash.BlockHash) error {
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	defer f.Close()
	localFile, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer localFile.Close()

	for _, rb := range remote.Blocks {
		var block []byte
		if lb, ok := local[rb.StrongHash]; ok && int64(lb.Size) == rb.Size {
			// The whole block or nothing: a short or failed read used to
			// leave zeros in the rebuilt file.
			block = make([]byte, lb.Size)
			if _, err := localFile.ReadAt(block, lb.Offset); err != nil {
				block = nil
			}
		}
		if block == nil {
			if block, err = e.webdav.DownloadRange(e.ctx, shareID, remotePath, rb.Offset, rb.Size); err != nil {
				return err
			}
			e.downloadedBytes.Add(int64(len(block)))
		}
		if _, err := f.Write(block); err != nil {
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if remote.Hash != "" {
		got, err := hash.FileHash(tmpPath)
		if err != nil {
			return err
		}
		if !strings.EqualFold(got, remote.Hash) {
			return fmt.Errorf("the rebuilt file doesn't match the server's (%s, want %s)", got, remote.Hash)
		}
	}
	return nil
}

func convertAPIBlockHashes(blocks []api.BlockHash) []hash.BlockHash {
	result := make([]hash.BlockHash, len(blocks))
	for i, b := range blocks {
		result[i] = hash.BlockHash{
			Index:      i,
			Offset:     b.Offset,
			Size:       int(b.Size),
			StrongHash: b.StrongHash,
			WeakHash:   b.WeakHash,
		}
	}
	return result
}
