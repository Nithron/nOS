// Package engine provides the main sync engine.
package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
	"nos/clients/sync-core/db"
	"nos/clients/sync-core/exclude"
	"nos/clients/sync-core/hash"
	"nos/clients/sync-core/watcher"
)

// State represents the current sync state.
type State int

const (
	StateStopped State = iota
	StateStarting
	StateIdle
	StateSyncing
	StatePaused
	StateError
)

func (s State) String() string {
	switch s {
	case StateStopped:
		return "stopped"
	case StateStarting:
		return "starting"
	case StateIdle:
		return "idle"
	case StateSyncing:
		return "syncing"
	case StatePaused:
		return "paused"
	case StateError:
		return "error"
	default:
		return "unknown"
	}
}

// Engine is the main sync engine.
type Engine struct {
	cfg       *config.Config
	apiClient *api.Client
	webdav    *api.WebDAVClient
	database  *db.Database
	watchers  map[string]*watcher.Watcher // shareID -> watcher
	logger    zerolog.Logger

	// ownChanges: paths (share + "\x00" + slash path) the engine itself is
	// changing on disk, until when; the watcher's events for them (or for
	// anything inside them) are the engine's own, not the user's.
	ownChanges sync.Map
	// remoteTries: per share, the page the cursor stays on and how many
	// rounds it has (see pullRemoteChanges).
	remoteTriesMu sync.Mutex
	remoteTries   map[string]remoteTry

	state     atomic.Int32
	lastError atomic.Value
	syncMu    sync.Mutex
	shares    []api.SyncShare
	sharesMu  sync.RWMutex

	// Progress tracking
	currentFile      atomic.Value
	uploadedBytes    atomic.Int64
	downloadedBytes  atomic.Int64
	pendingUploads   atomic.Int64
	pendingDownloads atomic.Int64

	// Control
	ctx       context.Context
	cancel    context.CancelFunc
	pauseChan chan struct{}
	// throttle is the bandwidth limit of every transfer; settingsChanged
	// tells the sync loop to read the poll interval again (ApplySettings).
	throttle        *api.Throttle
	settingsChanged chan struct{}
	// meteredHold: the loop's syncs wait for a connection that isn't
	// metered (holdForMetered).
	meteredHold atomic.Bool
	resumeChan  chan struct{}

	// Event callbacks
	onStateChange func(State)
	onProgress    func(Progress)
	onError       func(error)
	onConflict    func(Conflict)
}

// Progress represents sync progress.
type Progress struct {
	State            State
	CurrentFile      string
	UploadedBytes    int64
	DownloadedBytes  int64
	PendingUploads   int64
	PendingDownloads int64
	TotalFiles       int64
	SyncedFiles      int64
	// WaitingForUnmetered: syncing waits for a connection that isn't
	// metered (pre-v1 #80).
	WaitingForUnmetered bool
}

// Conflict represents a sync conflict.
type Conflict struct {
	ShareID       string
	Path          string
	LocalModTime  time.Time
	RemoteModTime time.Time
	LocalSize     int64
	RemoteSize    int64
}

// New creates a new sync engine.
func New(cfg *config.Config, logger zerolog.Logger) (*Engine, error) {
	database, err := db.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	e := &Engine{
		cfg:        cfg,
		apiClient:  api.NewClient(cfg),
		webdav:     api.NewWebDAVClient(cfg),
		database:   database,
		watchers:   make(map[string]*watcher.Watcher),
		logger:     logger.With().Str("component", "sync-engine").Logger(),
		ctx:        ctx,
		cancel:     cancel,
		pauseChan:  make(chan struct{}),
		resumeChan: make(chan struct{}),

		throttle:        newThrottleFor(cfg),
		settingsChanged: make(chan struct{}, 1),
	}
	e.apiClient.UseThrottle(e.throttle)
	e.webdav.UseThrottle(e.throttle)

	e.state.Store(int32(StateStopped))
	e.currentFile.Store("")

	// Set up token refresh callback
	e.apiClient.SetTokenRefreshCallback(func(_, _ string) {
		e.logger.Info().Msg("Token refreshed successfully")
	})

	return e, nil
}

// SetCallbacks sets event callbacks.
func (e *Engine) SetCallbacks(onState func(State), onProgress func(Progress), onError func(error), onConflict func(Conflict)) {
	e.onStateChange = onState
	e.onProgress = onProgress
	e.onError = onError
	e.onConflict = onConflict
}

// Start starts the sync engine.
func (e *Engine) Start() error {
	e.setState(StateStarting)

	// Verify configuration
	if !e.cfg.IsConfigured() {
		return ErrNotConfigured
	}
	// A configuration saved with an http:// address to another computer
	// isn't used (pre-v1 #77).
	if err := api.CheckServerURL(e.cfg.GetServerURL()); err != nil {
		return fmt.Errorf("%w: pair again (%v)", ErrNotConfigured, err)
	}

	// Check server connectivity
	if err := e.apiClient.HealthCheck(e.ctx); err != nil {
		e.setState(StateError)
		e.setError(err)
		return fmt.Errorf("server not reachable: %w", err)
	}

	// Fetch available shares
	shares, err := e.apiClient.ListShares(e.ctx)
	if err != nil {
		e.setState(StateError)
		e.setError(err)
		return fmt.Errorf("failed to list shares: %w", err)
	}

	e.sharesMu.Lock()
	e.shares = shares
	e.sharesMu.Unlock()

	// Ensure sync folder exists
	syncFolder := e.cfg.SyncFolder
	if err := os.MkdirAll(syncFolder, 0755); err != nil {
		e.setState(StateError)
		return fmt.Errorf("failed to create sync folder: %w", err)
	}

	// Operations a stopped run had taken run again (pre-v1 #68).
	e.dbErr("ReleaseClaims", e.database.ReleaseClaims())

	// Start file watchers for each share
	for _, share := range shares {
		if !e.isShareEnabled(share.ID) {
			continue
		}

		sharePath := filepath.Join(syncFolder, share.Name)
		if err := os.MkdirAll(sharePath, 0755); err != nil {
			e.logger.Error().Err(err).Str("share", share.Name).Msg("Failed to create share folder")
			continue
		}

		watcherCfg := watcher.DefaultConfig(sharePath)
		// The share's list from the server and the user's own (pre-v1 #81).
		watcherCfg.ExcludePatterns = exclude.ForShare(share.ExcludePatterns, e.cfg.GetExcludePatterns())

		w, err := watcher.New(watcherCfg, e.logger)
		if err != nil {
			e.logger.Error().Err(err).Str("share", share.Name).Msg("Failed to create watcher")
			continue
		}

		if err := w.Start(); err != nil {
			e.logger.Error().Err(err).Str("share", share.Name).Msg("Failed to start watcher")
			continue
		}

		e.watchers[share.ID] = w

		// Start processing watcher events
		go e.processWatcherEvents(share.ID, share.Name, w)
		// And what changed while the app wasn't running (pre-v1 #67).
		go e.scanShare(share.ID, sharePath, w.Excluded)
	}

	// Start main sync loop
	go e.syncLoop()

	e.setState(StateIdle)
	e.logger.Info().Int("shares", len(e.watchers)).Msg("Sync engine started")

	return nil
}

// Stop stops the sync engine.
func (e *Engine) Stop() error {
	e.cancel()

	// Stop all watchers
	for shareID, w := range e.watchers {
		if err := w.Stop(); err != nil {
			e.logger.Error().Err(err).Str("shareID", shareID).Msg("Failed to stop watcher")
		}
	}

	// Close database
	if err := e.database.Close(); err != nil {
		e.logger.Error().Err(err).Msg("Failed to close database")
	}

	e.setState(StateStopped)
	e.logger.Info().Msg("Sync engine stopped")

	return nil
}

// Pause pauses syncing.
func (e *Engine) Pause() {
	e.setState(StatePaused)
	close(e.pauseChan)
	e.pauseChan = make(chan struct{})
	e.logger.Info().Msg("Sync paused")
}

// Resume resumes syncing.
func (e *Engine) Resume() {
	e.setState(StateIdle)
	close(e.resumeChan)
	e.resumeChan = make(chan struct{})
	e.logger.Info().Msg("Sync resumed")
	// Changes made while paused were not queued (pre-v1 #67).
	for shareID, w := range e.watchers {
		go e.scanShare(shareID, w.Root(), w.Excluded)
	}
}

// SyncNow triggers an immediate sync.
func (e *Engine) SyncNow() {
	if e.getState() == StatePaused {
		return
	}

	e.sharesMu.RLock()
	shares := e.shares
	e.sharesMu.RUnlock()

	for _, share := range shares {
		if e.isShareEnabled(share.ID) {
			go e.syncShare(share.ID, share.Name)
		}
	}
}

// GetState returns the current state.
func (e *Engine) GetState() State {
	return e.getState()
}

// GetProgress returns the current progress.
func (e *Engine) GetProgress() Progress {
	var currentFile string
	if v := e.currentFile.Load(); v != nil {
		currentFile = v.(string)
	}

	return Progress{
		State:               e.getState(),
		CurrentFile:         currentFile,
		UploadedBytes:       e.uploadedBytes.Load(),
		DownloadedBytes:     e.downloadedBytes.Load(),
		PendingUploads:      e.pendingUploads.Load(),
		PendingDownloads:    e.pendingDownloads.Load(),
		WaitingForUnmetered: e.WaitingForUnmetered(),
	}
}

// GetStats returns sync statistics.
func (e *Engine) GetStats() map[string]*db.SyncStats {
	stats := make(map[string]*db.SyncStats)

	e.sharesMu.RLock()
	shares := e.shares
	e.sharesMu.RUnlock()

	for _, share := range shares {
		if s, err := e.database.GetStats(share.ID); err == nil {
			stats[share.ID] = s
		}
	}

	return stats
}

// GetRecentActivity returns recent activity.
func (e *Engine) GetRecentActivity(limit int) ([]db.Activity, error) {
	return e.database.GetRecentActivity(limit)
}

// Internal methods

func (e *Engine) getState() State {
	return State(e.state.Load())
}

func (e *Engine) setState(state State) {
	old := State(e.state.Swap(int32(state)))
	if old != state && e.onStateChange != nil {
		e.onStateChange(state)
	}
}

func (e *Engine) setError(err error) {
	e.lastError.Store(err)
	if e.onError != nil {
		e.onError(err)
	}
}

func (e *Engine) isShareEnabled(shareID string) bool {
	if len(e.cfg.SyncShares) == 0 {
		return true // Sync all shares if none specified
	}
	for _, id := range e.cfg.SyncShares {
		if id == shareID {
			return true
		}
	}
	return false
}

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
		e.pendingUploads.Add(1)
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

func (e *Engine) syncLoop() {
	// The interval is read for each wait, and a settings change starts the
	// wait again (pre-v1 #80: it was read once, at start).
	timer := time.NewTimer(e.pollInterval())
	defer timer.Stop()

	// Initial sync
	e.autoSync()

	for {
		select {
		case <-e.ctx.Done():
			return

		case <-e.settingsChanged:
			timer.Reset(e.pollInterval())
			if e.WaitingForUnmetered() { // metered connections may be allowed now
				e.autoSync()
			}

		case <-timer.C:
			timer.Reset(e.pollInterval())
			e.autoSync()

		case <-e.pauseChan:
			// Wait for resume
			<-e.resumeChan
		}
	}
}

// maxChangePages bounds the change pages fetched in one sync (the rest
// come with the next).
const maxChangePages = 100

func (e *Engine) syncShare(shareID, shareName string) {
	e.syncMu.Lock()
	defer e.syncMu.Unlock()

	if e.getState() == StatePaused || e.getState() == StateStopped {
		return
	}

	e.setState(StateSyncing)
	defer func() {
		if e.getState() == StateSyncing {
			e.setState(StateIdle)
		}
	}()

	e.logger.Debug().Str("share", shareName).Msg("Starting share sync")

	// Remote changes, page by page while the server has more (it sends at
	// most 1000 at a time; one page per poll left the rest for later polls).
	held, ok := e.pullRemoteChanges(shareID,
		func(cursor string) (*api.ChangesResponse, error) {
			return e.apiClient.GetChanges(e.ctx, shareID, cursor, 1000)
		},
		func(change api.FileChange) error { return e.processRemoteChange(shareID, shareName, change) })
	if !ok {
		return
	}

	// Local changes; those to a path whose server change didn't apply wait
	// for it (pre-v1 #69).
	e.processLocalOperations(shareID, shareName, held)

	e.logger.Debug().Str("share", shareName).Msg("Share sync completed")
}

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
	for _, p := range []string{change.Path, change.OldPath} {
		if p != "" {
			e.markOwnChange(shareName, p)
			defer e.markOwnChange(shareName, p)
		}
	}
	sharePath := filepath.Join(e.cfg.SyncFolder, shareName)
	// Only inside the share's folder (pre-v1 #76).
	localPath, err := shareLocalPath(sharePath, change.Path)
	if err != nil {
		return err
	}
	// A path left out here isn't downloaded, nor deleted (pre-v1 #81).
	if e.excluded(shareID, change.Path) {
		return nil
	}
	oldPath := ""
	if change.OldPath != "" {
		if oldPath, err = shareLocalPath(sharePath, change.OldPath); err != nil {
			return err
		}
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

	case api.ChangeRename:
		if oldPath != "" {
			if err := os.Rename(oldPath, localPath); err != nil {
				// If rename fails, download the file
				return e.downloadFile(shareID, shareName, change.Path, localPath)
			}
			e.dbErr("DeleteFile", e.database.DeleteFile(shareID, change.OldPath))
		}
		return nil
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
	retrying, dbErr := e.database.FailOperation(op, err.Error(), e.cfg.RetryAttempts, time.Duration(e.cfg.RetryDelaySecs)*time.Second)
	e.dbErr("FailOperation", dbErr)
	log := e.logger.Error().Err(err).Str("path", op.Path).Str("op", op.Operation)
	if retrying {
		log.Msg("Local change not synced; it will be retried")
	} else {
		log.Msg("Local change not synced after its retries; kept as failed")
	}
}

func (e *Engine) processOperation(ctx context.Context, shareID, shareName string, op db.QueueOperation) error {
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
	e.pendingUploads.Add(-1)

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

func (e *Engine) handleConflict(shareID, path string, localModTime time.Time, localHash string, remote api.FileChange) {
	e.logger.Warn().
		Str("share", shareID).
		Str("path", path).
		Msg("Conflict detected")

	shareName := e.getShareName(shareID)
	sharePath := filepath.Join(e.cfg.SyncFolder, shareName)
	localPath := filepath.Join(sharePath, path)

	logErr := func(what string, err error) {
		if err != nil {
			e.logger.Error().Err(err).Str("share", shareID).Str("path", path).Msg(what)
		}
	}
	// What was done, for the desktop app's list (pre-v1 #79).
	var kind, copyPath string
	switch e.cfg.ConflictPolicy {
	case "keep_local":
		// Upload local version
		kind = db.ConflictKeptLocal
		logErr("queue the local version for upload", e.database.EnqueueOperation(shareID, path, "upload", 2))

	case "keep_remote":
		// Download remote version
		kind = db.ConflictKeptRemote
		logErr("download the remote version", e.downloadFile(shareID, shareName, path, localPath))

	case "keep_both":
		fallthrough
	default:
		// Keep the local file as a conflict copy, then download the remote
		// version. If the local file can't be moved aside, nothing is
		// downloaded over it: the conflict stays recorded for the user.
		// (A failed rename used to be ignored and the download overwrote
		// the local edits.)
		ext := filepath.Ext(path)
		base := strings.TrimSuffix(path, ext)
		conflictPath := fmt.Sprintf("%s (Conflict %s)%s", base, time.Now().Format("2006-01-02 15-04-05"), ext)
		conflictLocalPath := filepath.Join(sharePath, conflictPath)
		if err := os.Rename(localPath, conflictLocalPath); err != nil {
			kind = db.ConflictNotResolved
			logErr("keep the local version as a conflict copy; the remote version was not downloaded", err)
			break
		}
		kind, copyPath = db.ConflictBothKept, conflictPath
		logErr("download the remote version", e.downloadFile(shareID, shareName, path, localPath))
		logErr("queue the conflict copy for upload", e.database.EnqueueOperation(shareID, conflictPath, "upload", 0))
		logErr("report the conflict to nOS", e.reportConflict(shareID, path, conflictPath, conflictLocalPath, localHash, localModTime, remote))
	}

	// Record conflict
	logErr("record the conflict", e.database.AddConflict(&db.Conflict{
		ShareID:      shareID,
		Path:         path,
		Kind:         kind,
		CopyPath:     copyPath,
		LocalHash:    localHash,
		RemoteHash:   remote.Hash,
		LocalModTime: localModTime,
	}))

	if e.onConflict != nil {
		e.onConflict(Conflict{
			ShareID:      shareID,
			Path:         path,
			LocalModTime: localModTime,
		})
	}
}

func (e *Engine) getShareName(shareID string) string {
	e.sharesMu.RLock()
	defer e.sharesMu.RUnlock()

	for _, share := range e.shares {
		if share.ID == shareID {
			return share.Name
		}
	}
	return shareID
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

// dbErr logs a failed write to the local sync database. (These errors were
// ignored: a change that couldn't be queued was silently never synced.)
func (e *Engine) dbErr(what string, err error) {
	if err != nil {
		e.logger.Error().Err(err).Str("op", what).Msg("sync database write failed")
	}
}
