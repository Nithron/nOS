package engine

import (
	"context"
	"errors"
	"fmt"
	"nos/clients/sync-core/api"
	"nos/clients/sync-core/db"
	"nos/clients/sync-core/hash"
	"nos/clients/sync-core/watcher"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Local changes: the watcher's events, the queue of what to send, and the
// uploads (whole files and deltas). Split from engine.go (pre-v1 #93).

func (e *Engine) processWatcherEvents(shareID, shareName string, w *watcher.Watcher) {
	for {
		select {
		case <-e.ctx.Done():
			return

		case event, ok := <-w.Events():
			if !ok {
				return
			}

			if e.getState() == StatePaused {
				continue
			}

			relPath, err := w.GetRelativePath(event.Path)
			if err != nil {
				continue
			}
			// The engine's own download, folder or delete: not a change
			// to send back. (A remote delete came back as a WebDAV DELETE,
			// and every download was uploaded again.)
			if e.isOwnChange(shareName, relPath) {
				continue
			}

			e.logger.Debug().
				Str("share", shareName).
				Str("path", relPath).
				Str("op", event.Op.String()).
				Msg("File change detected")

			e.queueLocalChange(shareID, relPath, event.Path, event.Op)

		case err, ok := <-w.Errors():
			if !ok {
				return
			}
			e.logger.Error().Err(err).Str("share", shareName).Msg("Watcher error")
		}
	}
}

// queueLocalChange queues what a local change means for the server.
// fsnotify reports a rename on the old name (the new name comes as a
// create, with a folder's contents): the old name goes from the server too.
// It was queued as an upload, which found nothing to send, so the old file
// stayed on the server beside the new one (pre-v1 #66). A rename reported
// on a name that exists is sent as an upload.
func (e *Engine) queueLocalChange(shareID, relPath, absPath string, op watcher.Operation) {
	upload := func() {
		e.dbErr("EnqueueOperation", e.database.EnqueueOperation(shareID, relPath, "upload", 1))
	}
	remove := func() {
		e.dbErr("EnqueueOperation", e.database.EnqueueOperation(shareID, relPath, "delete_remote", 0))
	}
	switch op {
	case watcher.OpCreate, watcher.OpWrite:
		upload()
	case watcher.OpRemove:
		remove()
	case watcher.OpRename:
		if _, err := os.Lstat(absPath); err == nil {
			upload()
		} else {
			remove()
		}
	}
}

// maxOpsPerSync bounds the local operations done in one sync; the rest
// wait for the next.
const maxOpsPerSync = 2000

func (e *Engine) processLocalOperations(shareID, shareName string, held map[string]bool) {
	// Operations on a held path go back in the queue at the end, so this
	// round doesn't take them again.
	var waiting []db.QueueOperation
	defer func() {
		for _, op := range waiting {
			e.dbErr("EnqueueOperation", e.database.EnqueueOperation(op.ShareID, op.Path, op.Operation, op.Priority))
		}
	}()
	// Batches of MaxConcurrent until the queue is empty. (Only one batch ran
	// per poll, so a thousand new files took hours, and the first failure
	// in a batch cancelled the others.)
	batch := max(e.cfg.MaxConcurrent, 1)
	for done := 0; done < maxOpsPerSync; done += batch {
		ops, err := e.database.DequeueOperations(shareID, batch)
		if err != nil {
			e.logger.Error().Err(err).Msg("Failed to dequeue operations")
			return
		}
		if len(ops) == 0 {
			return
		}
		var wg sync.WaitGroup
		for _, op := range ops {
			if held[op.Path] {
				waiting = append(waiting, op)
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				e.finishOperation(op, e.processOperation(e.ctx, shareID, shareName, op))
			}()
		}
		wg.Wait()
		if e.ctx.Err() != nil {
			return
		}
	}
}

// finishOperation takes a done operation out of the queue, or records its
// failure: retried after the retry delay, then kept as failed, visible
// (pre-v1 #68: an operation left the queue when taken, so a stopped run
// lost it, and one out of retries was dropped silently).
func (e *Engine) finishOperation(op db.QueueOperation, err error) {
	if err == nil {
		e.dbErr("CompleteOperation", e.database.CompleteOperation(op))
		return
	}
	retries := e.cfg.RetryAttempts
	if errors.Is(err, errReadOnly) {
		retries = 0 // a retry is refused the same way; Retry is there once it may change
	}
	retrying, dbErr := e.database.FailOperation(op, err.Error(), retries, time.Duration(e.cfg.RetryDelaySecs)*time.Second)
	e.dbErr("FailOperation", dbErr)
	log := e.logger.Error().Err(err).Str("path", op.Path).Str("op", op.Operation)
	if retrying {
		log.Msg("Local change not synced; it will be retried")
	} else {
		log.Msg("Local change not synced after its retries; kept as failed")
	}
}

func (e *Engine) processOperation(ctx context.Context, shareID, shareName string, op db.QueueOperation) error {
	// Never sent to a share the user may only read: it was, and nOS
	// refused it each time (pre-v1 #85).
	if e.readOnly(shareID) {
		return errReadOnly
	}
	// Queued before its folder was left out: dropped, nothing is sent or
	// deleted for it (F-13).
	if !e.inScope(shareID, op.Path, op.Operation == "mkdir") {
		e.logger.Info().Str("path", op.Path).Msg("Not sent: its folder isn't chosen any more")
		return nil
	}
	sharePath := filepath.Join(e.cfg.SyncFolder, shareName)
	localPath := filepath.Join(sharePath, op.Path)

	switch op.Operation {
	case "upload":
		return e.uploadFile(ctx, shareID, shareName, op.Path, localPath)

	case "delete_remote":
		// The file is back (restored, or recreated) since the delete was
		// queued: its upload is queued too, and the server keeps it
		// (pre-v1 #65).
		if _, err := os.Lstat(localPath); err == nil {
			e.logger.Info().Str("path", op.Path).Msg("Not deleting on the server: the file is back")
			return nil
		}
		// Only the version last synced: another device's change since is
		// kept, and comes down with the next changes (pre-v1 #70).
		if err := e.webdav.DeleteIf(ctx, shareID, op.Path, e.syncedVersion(shareID, op.Path)); err != nil {
			if errors.Is(err, api.ErrChanged) {
				e.logger.Info().Str("path", op.Path).Msg("Not deleting on the server: another device changed it since")
				e.dbErr("LogActivity", e.database.LogActivity(shareID, op.Path, "delete_remote", "skipped", "changed on the server", 0))
				return nil
			}
			return err
		}
		e.dbErr("DeleteFile", e.database.DeleteFile(shareID, op.Path))
		e.dbErr("LogActivity", e.database.LogActivity(shareID, op.Path, "delete_remote", "success", "", 0))

	case "mkdir":
		if err := e.webdav.MkdirAll(ctx, shareID, op.Path); err != nil {
			return err
		}
	}

	return nil
}

func (e *Engine) uploadFile(ctx context.Context, shareID, shareName, remotePath, localPath string) error {
	info, err := os.Stat(localPath)
	if os.IsNotExist(err) {
		// File was deleted before upload
		return nil
	}
	if err != nil {
		return err
	}

	if info.IsDir() {
		return e.webdav.MkdirAll(ctx, shareID, remotePath)
	}
	// Larger than the share takes: not sent (pre-v1 #81).
	if limit := e.maxSyncSize(shareID); limit > 0 && info.Size() > limit {
		return fmt.Errorf("%w: %d bytes, the share takes up to %d", errTooLarge, info.Size(), limit)
	}

	e.currentFile.Store(remotePath)
	defer e.currentFile.Store("")

	// What is sent is recorded as both sides' version (see recordSynced).
	sum, err := hash.FileHash(localPath)
	if err != nil {
		return err
	}

	// Only over the version last synced, or as a new file (pre-v1 #70).
	cond := e.uploadPrecondition(shareID, remotePath)

	// Use delta sync for large files if remote exists
	if info.Size() > hash.DefaultBlockSize {
		if exists, _ := e.webdav.Exists(ctx, shareID, remotePath); exists {
			err := e.deltaUpload(ctx, shareID, remotePath, localPath, sum, cond.Hash)
			if err == nil {
				e.recordSynced(shareID, remotePath, info, sum)
				return nil
			}
			if errors.Is(err, api.ErrChanged) {
				return e.changedOnServer(ctx, shareID, remotePath, localPath, sum, info)
			}
			// Fall through to a whole-file upload.
			e.logger.Info().Err(err).Str("path", remotePath).Msg("Delta upload not used; uploading the whole file")
		}
	}

	// Regular upload
	if err := e.webdav.UploadIf(ctx, shareID, localPath, remotePath, cond); err != nil {
		if errors.Is(err, api.ErrChanged) {
			return e.changedOnServer(ctx, shareID, remotePath, localPath, sum, info)
		}
		e.dbErr("LogActivity", e.database.LogActivity(shareID, remotePath, "upload", "error", err.Error(), 0))
		return err
	}

	e.uploadedBytes.Add(info.Size())

	e.recordSynced(shareID, remotePath, info, sum)
	e.dbErr("LogActivity", e.database.LogActivity(shareID, remotePath, "upload", "success", "", info.Size()))

	return nil
}

// recordSynced notes that both sides now hold content sum (SHA-256). The
// next time the server reports this file, a change is new only if its
// hash differs from this. (Only a quick hash of the first and last 64 KiB
// was kept, and only after whole-file uploads, so an edit in the middle of
// a file looked unchanged and the server's older copy was downloaded over
// it.)
func (e *Engine) recordSynced(shareID, path string, info os.FileInfo, sum string) {
	e.dbErr("UpsertFile", e.database.UpsertFile(&db.FileEntry{
		ShareID:    shareID,
		Path:       path,
		Type:       "file",
		Size:       info.Size(),
		ModTime:    info.ModTime(),
		LocalHash:  sum,
		RemoteHash: sum,
		SyncStatus: "synced",
		LastSyncAt: time.Now(),
	}))
}

func (e *Engine) deltaUpload(ctx context.Context, shareID, remotePath, localPath, sum, base string) error {
	// Get remote block hashes
	remoteHashes, err := e.apiClient.GetBlockHashes(ctx, shareID, remotePath, hash.DefaultBlockSize)
	if err != nil {
		return err
	}

	// Compute delta plan
	// The plan uses the server's block size (it picks its own), streams the
	// file, and stops once the new data passes what one request can carry
	// (pre-v1 #72: it read the whole file into memory first).
	plan, err := hash.ComputeDeltaPlan(localPath, &hash.BlockHashes{
		BlockSize: int(remoteHashes.BlockSize),
		FileSize:  remoteHashes.Size,
		Blocks:    convertAPIBlockHashes(remoteHashes.Blocks),
	}, int(remoteHashes.BlockSize), maxDeltaNewData)
	if errors.Is(err, hash.ErrTooMuchNewData) {
		return errDeltaNotWorthIt
	}
	if err != nil {
		return err
	}

	// If delta savings are minimal, do full upload
	if plan.TotalBytes == 0 || float64(plan.SavedBytes)/float64(plan.TotalBytes) < 0.2 {
		return errDeltaNotWorthIt
	}
	ops := make([]api.DeltaOp, 0, len(plan.Operations))
	var newBytes int64
	for _, op := range plan.Operations {
		if op.Type == "copy" {
			ops = append(ops, api.DeltaOp{Offset: op.Offset, Size: int64(op.Size)})
			continue
		}
		newBytes += int64(len(op.Data))
		ops = append(ops, api.DeltaOp{Data: op.Data})
	}
	// The server takes at most 64 MiB per request (base64 grows data by a
	// third); more new data goes as a whole-file upload.
	if newBytes > maxDeltaNewData {
		return errDeltaNotWorthIt
	}
	// The server rebuilds the file and checks it against the hash; if the
	// file changed there meanwhile it refuses and the caller uploads it whole.
	if err := e.apiClient.UploadDelta(ctx, shareID, remotePath, sum, base, ops); err != nil {
		return err
	}
	e.logger.Info().Str("path", remotePath).Int64("sent_bytes", newBytes).Int64("saved_bytes", plan.SavedBytes).Msg("Delta upload")
	return nil
}

var errDeltaNotWorthIt = errors.New("a delta upload wouldn't save enough")

// maxDeltaNewData is the most new data a delta upload carries: the server
// takes at most 64 MiB per request, and base64 grows data by a third.
const maxDeltaNewData = 40 << 20
