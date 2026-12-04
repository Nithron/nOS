// Package engine provides the main sync engine.
package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
	"nos/clients/sync-core/db"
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
	watchers  map[string]*watcher.Watcher // shareID -> watcher (watchersMu)
	// watchersMu guards watchers: the share refresh changes it while the
	// engine runs (pre-v1 #85).
	watchersMu sync.Mutex
	// sharesRefreshed is when the share list was last read (UnixNano).
	sharesRefreshed atomic.Int64
	// activityPruned is when the activity log was last pruned (UnixNano).
	activityPruned atomic.Int64
	logger         zerolog.Logger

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
	pendingDownloads atomic.Int64

	// Control
	ctx    context.Context
	cancel context.CancelFunc
	// syncRequests asks the sync worker for a pass (one waits at most:
	// more requests while one waits are the same pass); syncPass is the
	// pass, which tests replace.
	syncRequests chan struct{}
	syncPass     func()
	// throttle is the bandwidth limit of every transfer; settingsChanged
	// tells the sync loop to read the poll interval again (ApplySettings).
	throttle        *api.Throttle
	settingsChanged chan struct{}
	// meteredHold: the loop's syncs wait for a connection that isn't
	// metered (holdForMetered).
	meteredHold atomic.Bool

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
		cfg:          cfg,
		apiClient:    api.NewClient(cfg),
		webdav:       api.NewWebDAVClient(cfg),
		database:     database,
		watchers:     make(map[string]*watcher.Watcher),
		logger:       logger.With().Str("component", "sync-engine").Logger(),
		ctx:          ctx,
		cancel:       cancel,
		syncRequests: make(chan struct{}, 1),

		throttle:        newThrottleFor(cfg),
		settingsChanged: make(chan struct{}, 1),
	}
	e.apiClient.UseThrottle(e.throttle)
	e.webdav.UseThrottle(e.throttle)

	e.state.Store(int32(StateStopped))
	e.currentFile.Store("")
	e.syncPass = e.syncAll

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
		if e.isShareEnabled(share.ID) {
			e.startShare(share)
		}
	}
	e.sharesRefreshed.Store(time.Now().UnixNano())

	// Ready before the first pass, which syncs only from Idle.
	e.setState(StateIdle)

	// Start main sync loop, and the worker that runs its passes
	go e.syncWorker()
	go e.syncLoop()

	e.watchersMu.Lock()
	watching := len(e.watchers)
	e.watchersMu.Unlock()
	e.logger.Info().Int("shares", watching).Msg("Sync engine started")

	return nil
}

// Stop stops the sync engine.
func (e *Engine) Stop() error {
	e.cancel()

	// Stop all watchers
	e.watchersMu.Lock()
	for shareID, w := range e.watchers {
		if err := w.Stop(); err != nil {
			e.logger.Error().Err(err).Str("shareID", shareID).Msg("Failed to stop watcher")
		}
		delete(e.watchers, shareID)
	}
	e.watchersMu.Unlock()

	// Close database
	if err := e.database.Close(); err != nil {
		e.logger.Error().Err(err).Msg("Failed to close database")
	}

	e.setState(StateStopped)
	e.logger.Info().Msg("Sync engine stopped")

	return nil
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
		PendingUploads:      e.pendingUploadCount(),
		PendingDownloads:    e.pendingDownloads.Load(),
		WaitingForUnmetered: e.WaitingForUnmetered(),
	}
}

// pendingUploadCount is how many local changes wait to go to the server:
// the queue's count, so it is never off (pre-v1 #86: a counter went up for
// each event and down only on some paths).
func (e *Engine) pendingUploadCount() int64 {
	if e.database == nil {
		return 0
	}
	n, _, err := e.database.QueueCounts("")
	if err != nil {
		e.logger.Debug().Err(err).Msg("Could not count the waiting uploads")
	}
	return n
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
	if e.cfg.ShareOff(shareID) {
		return false // turned off in the app (F-13)
	}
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

	// Never over a pause that came meanwhile (pre-v1 #83: the pass set
	// Syncing over it and then Idle, so the pause was lost).
	if !e.transition(StateSyncing, StateIdle, StateSyncing, StateError) {
		return
	}
	defer e.transition(StateIdle, StateSyncing)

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

	// Folders chosen again (or the share turned on again) come down first
	// (F-13).
	e.bringDown(shareID, shareName)

	// Local changes; those to a path whose server change didn't apply wait
	// for it (pre-v1 #69).
	e.processLocalOperations(shareID, shareName, held)

	e.logger.Debug().Str("share", shareName).Msg("Share sync completed")
}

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
		conflictPath := freeConflictName(sharePath, path, time.Now())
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

// dbErr logs a failed write to the local sync database. (These errors were
// ignored: a change that couldn't be queued was silently never synced.)
func (e *Engine) dbErr(what string, err error) {
	if err != nil {
		e.logger.Error().Err(err).Str("op", what).Msg("sync database write failed")
	}
}
