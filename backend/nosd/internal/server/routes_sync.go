package server

import (
	"github.com/go-chi/chi/v5"

	"errors"
)

// registerSync serves NithronSync (on pr, signed-in users) and WebDAV (on root; it checks sync device tokens itself).
func (d *routeDeps) registerSync(pr, root chi.Router) {
	cfg := d.cfg
	sharesStore := d.sharesStore
	// Sync endpoints (for NithronSync clients)
	var syncHandler *SyncHandler
	syncErr := errors.New("the shares store could not be loaded")
	if sharesStore != nil && d.groupsStore != nil {
		syncHandler, syncErr = NewSyncHandler(cfg, sharesStore, d.accounts, *Logger(cfg))
	}
	if syncErr != nil {
		Logger(cfg).Error().Err(syncErr).Msg("Failed to create sync handler")
	} else {
		// The sync API authenticates itself (device token or session), so
		// it is mounted outside the session-only group.
		root.Mount("/api/v1/sync", syncHandler.Routes())

		// Mount WebDAV endpoint for file access
		webdavHandler := NewWebDAVHandler(sharesStore, syncHandler.DeviceManager(), d.accounts, *Logger(cfg))
		webdavHandler.fileHash = syncHandler.changeTracker.FileHash // X-Nos-If-Hash (pre-v1 #70)
		webdavHandler.writes = syncHandler.writes                   // and conflict resolutions (pre-v1 #82)
		root.Mount("/dav", webdavHandler)

		Logger(cfg).Info().Msg("NithronSync API initialized")
	}

	// No realtime WebSocket: it took the user from headers the client sent,
	// accepted any origin, and nothing published to it (pre-v1 #25).

	// No sync encryption API: the one here encrypted nothing (it made a key on
	// the server and said shares were encrypted), with no admin check. Real
	// client-side encryption is feature F-1 of docs/dev/pre-v1-plan.md.

	// (Offline mode and smart sync's placeholder files are client work: the
	// sync client keeps its own queue. The server-side versions, at
	// /api/v1/sync/offline and /sync/smartsync, kept bookkeeping nothing
	// used, and "processing" the offline queue marked uploads done without
	// uploading anything; they are gone.)

}
