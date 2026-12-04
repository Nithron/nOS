package engine

// The share list while the engine runs (pre-v1 #85). It was read once, at
// start: a share made, renamed or taken away later, or one whose exclude
// list changed, wasn't noticed until a restart. And a share the user may
// only read was synced as if writable: every local change was sent, refused
// (403), retried and then failed. Now the list is read again every few
// minutes, and a read-only share's local changes are never sent.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/exclude"
	"nos/clients/sync-core/watcher"
)

// shareRefreshInterval is how often the share list is read again. Each
// read makes nosd count the files of every share, so not on every poll.
const shareRefreshInterval = 5 * time.Minute

// errReadOnly fails a local change to a share the user may only read.
var errReadOnly = errors.New("read-only on nos: you may only read this share; the change stays on this computer")

// startShare makes the share's folder, starts its watcher, and looks for
// what changed while nothing watched.
func (e *Engine) startShare(share api.SyncShare) {
	sharePath := filepath.Join(e.cfg.SyncFolder, share.Name)
	if err := os.MkdirAll(sharePath, 0o755); err != nil {
		e.logger.Error().Err(err).Str("share", share.Name).Msg("Failed to create share folder")
		return
	}
	watcherCfg := watcher.DefaultConfig(sharePath)
	// The share's list from the server and the user's own (pre-v1 #81).
	watcherCfg.ExcludePatterns = exclude.ForShare(share.ExcludePatterns, e.cfg.GetExcludePatterns())
	// And the folders not chosen (F-13).
	shareID := share.ID
	watcherCfg.Skip = func(rel string, isDir bool) bool { return !e.inScope(shareID, rel, isDir) }
	e.forgetOutOfScope(share.ID)
	w, err := watcher.New(watcherCfg, e.logger)
	if err != nil {
		e.logger.Error().Err(err).Str("share", share.Name).Msg("Failed to create watcher")
		return
	}
	if err := w.Start(); err != nil {
		e.logger.Error().Err(err).Str("share", share.Name).Msg("Failed to start watcher")
		return
	}
	e.watchersMu.Lock()
	e.watchers[share.ID] = w
	e.watchersMu.Unlock()
	go e.processWatcherEvents(share.ID, share.Name, w)
	// And what changed while nothing watched (pre-v1 #67).
	go e.scanShare(share.ID, sharePath, w.Excluded)
}

// stopShare stops the share's watcher. Its folder and files stay.
func (e *Engine) stopShare(shareID string) {
	e.watchersMu.Lock()
	w := e.watchers[shareID]
	delete(e.watchers, shareID)
	e.watchersMu.Unlock()
	if w == nil {
		return
	}
	if err := w.Stop(); err != nil {
		e.logger.Error().Err(err).Str("share", shareID).Msg("Failed to stop watcher")
	}
}

// refreshSharesIfDue reads the share list again when shareRefreshInterval
// has passed since the last time.
func (e *Engine) refreshSharesIfDue() {
	if time.Since(time.Unix(0, e.sharesRefreshed.Load())) < shareRefreshInterval {
		return
	}
	if err := e.refreshShares(); err != nil {
		e.logger.Warn().Err(err).Msg("Could not read the share list again; keeping the last one")
	}
}

// refreshShares reads the share list and follows it: a new share starts
// syncing; one no longer listed (taken away, or its sync turned off) stops,
// its files staying here; a renamed one has its folder renamed; one whose
// exclude list changed has its watcher started again with the new one.
func (e *Engine) refreshShares() error {
	ctx, cancel := context.WithTimeout(e.ctx, 30*time.Second)
	defer cancel()
	fresh, err := e.apiClient.ListShares(ctx)
	if err != nil {
		return err
	}
	e.sharesRefreshed.Store(time.Now().UnixNano())

	e.sharesMu.Lock()
	old := e.shares
	e.shares = fresh
	e.sharesMu.Unlock()

	before := map[string]api.SyncShare{}
	for _, s := range old {
		before[s.ID] = s
	}
	now := map[string]bool{}
	for _, s := range fresh {
		now[s.ID] = true
		was, known := before[s.ID]
		switch {
		case !e.isShareEnabled(s.ID):
			continue
		case !known:
			e.logger.Info().Str("share", s.Name).Msg("New share: syncing it")
			e.startShare(s)
		case was.Name != s.Name:
			e.stopShare(s.ID)
			e.renameShareFolder(was.Name, s.Name)
			e.startShare(s)
		case !slices.Equal(was.ExcludePatterns, s.ExcludePatterns):
			e.logger.Info().Str("share", s.Name).Msg("The share's exclude list changed")
			e.stopShare(s.ID)
			e.startShare(s)
		}
	}
	for id, s := range before {
		if !now[id] {
			e.logger.Info().Str("share", s.Name).Msg("The share is no longer synced to this device; its files stay here")
			e.stopShare(id)
		}
	}
	return nil
}

// renameShareFolder moves a renamed share's folder to its new name, unless
// something is in the way (then the new folder fills from nOS).
func (e *Engine) renameShareFolder(from, to string) {
	oldPath, newPath := filepath.Join(e.cfg.SyncFolder, from), filepath.Join(e.cfg.SyncFolder, to)
	if _, err := os.Lstat(newPath); err == nil {
		e.logger.Warn().Str("from", from).Str("to", to).Msg("The share was renamed, but a folder has its new name; leaving both")
		return
	}
	if err := os.Rename(oldPath, newPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		e.logger.Warn().Err(err).Str("from", from).Str("to", to).Msg("Could not rename the share's folder")
		return
	}
	e.logger.Info().Str("from", from).Str("to", to).Msg("The share was renamed; so is its folder")
}

// readOnly reports whether the user may only read the share.
func (e *Engine) readOnly(shareID string) bool {
	e.sharesMu.RLock()
	defer e.sharesMu.RUnlock()
	for _, s := range e.shares {
		if s.ID == shareID {
			return s.ReadOnly
		}
	}
	return false
}
