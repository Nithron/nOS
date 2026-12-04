package server

import (
	"net/http"

	"nos/backend/nosd/internal/updates"
)

// The updates' bodies (F-15).
func init() {
	describe("GET", "/api/v1/updates/version", opTypes{Out: updates.SystemVersion{}})
	describe("GET", "/api/v1/updates/channel", opTypes{Out: updateChannel{}})
	describe("POST", "/api/v1/updates/channel", opTypes{In: updateChannel{}, Out: updateChannelSet{}})
	describe("GET", "/api/v1/updates/config", opTypes{Out: updates.Config{}})
	describe("PUT", "/api/v1/updates/config", opTypes{In: updates.Config{}, Out: updates.Config{}})
	describe("GET", "/api/v1/updates/check", opTypes{Out: updates.CheckResponse{}})
	describe("POST", "/api/v1/updates/check", opTypes{Out: updates.CheckResponse{}})
	// The body may be empty: everything upgradable is upgraded.
	describe("POST", "/api/v1/updates/apply", opTypes{In: updates.ApplyRequest{}, Out: updateStarted{}, Status: http.StatusAccepted})
	describe("GET", "/api/v1/updates/progress", opTypes{Out: updates.Progress{}})
	// Each event's data is an updates.Progress as JSON.
	describe("GET", "/api/v1/updates/progress/stream", opTypes{Out: notJSON{ContentType: "text/event-stream"}})
	describe("POST", "/api/v1/updates/rollback", opTypes{In: updateRollbackRequest{}, Out: updateStarted{}, Status: http.StatusAccepted})
	describe("GET", "/api/v1/updates/snapshots", opTypes{Out: updateSnapshotList{}})
	describe("DELETE", "/api/v1/updates/snapshots/{id}", opTypes{Out: updateSnapshotDeleted{}})
}
