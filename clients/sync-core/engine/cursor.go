package engine

import (
	"nos/clients/sync-core/api"
)

// maxRemoteChangeTries is how many rounds a page with a failed change is
// fetched again before the cursor moves past it anyway.
const maxRemoteChangeTries = 5

// remoteTry counts the rounds a share's cursor has stayed on one page.
type remoteTry struct {
	cursor string
	tries  int
}

// pullRemoteChanges applies the server's changes since the share's cursor,
// page by page, and returns the paths whose change failed (with ok false
// when the server couldn't be asked). The cursor doesn't move past a page
// with a failed change: the page is fetched again next round, so the change
// is applied before a local edit of its path can overwrite the server's
// newer version (pre-v1 #69: the cursor moved on and the change was never
// applied). After maxRemoteChangeTries rounds on one page it moves on
// anyway, and says so, so one broken change can't stop every later one.
func (e *Engine) pullRemoteChanges(shareID string, fetch func(cursor string) (*api.ChangesResponse, error), apply func(api.FileChange) error) (held map[string]bool, ok bool) {
	held = map[string]bool{}
	cursor, _ := e.database.GetCursor(shareID)
	for page := 0; page < maxChangePages; page++ {
		changes, err := fetch(cursor)
		if err != nil {
			e.logger.Error().Err(err).Str("share", shareID).Msg("Failed to fetch changes")
			return held, false
		}
		failed := map[string]error{}
		for _, change := range changes.Changes {
			if err := apply(change); err != nil {
				failed[change.Path] = err
				e.logger.Error().Err(err).Str("share", shareID).Str("path", change.Path).Msg("Failed to apply a change from the server")
			}
		}
		if len(failed) > 0 && e.retryRemotePage(shareID, cursor) {
			for p := range failed {
				held[p] = true
			}
			return held, true
		}
		for p, err := range failed {
			e.logger.Error().Err(err).Str("share", shareID).Str("path", p).Int("rounds", maxRemoteChangeTries).
				Msg("Giving up on a change from the server; it may need a manual sync")
			e.dbErr("LogActivity", e.database.LogActivity(shareID, p, "download", "error", "gave up: "+err.Error(), 0))
		}
		if changes.Cursor != "" {
			cursor = changes.Cursor
			e.dbErr("SetCursor", e.database.SetCursor(shareID, cursor))
		}
		if !changes.HasMore {
			break
		}
	}
	return held, true
}

// retryRemotePage counts one more round on the share's page at cursor and
// says whether to keep the cursor there.
func (e *Engine) retryRemotePage(shareID, cursor string) bool {
	e.remoteTriesMu.Lock()
	defer e.remoteTriesMu.Unlock()
	if e.remoteTries == nil {
		e.remoteTries = map[string]remoteTry{}
	}
	t := e.remoteTries[shareID]
	if t.cursor != cursor {
		t = remoteTry{cursor: cursor}
	}
	t.tries++
	if t.tries >= maxRemoteChangeTries {
		delete(e.remoteTries, shareID)
		return false
	}
	e.remoteTries[shareID] = t
	return true
}
