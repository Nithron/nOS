package server

import (
	"encoding/json"
	"net/http"

	pkgapps "nos/backend/nosd/pkg/apps"
)

// The app catalog and installed apps' bodies (F-15).
func init() {
	describe("GET", "/api/v1/apps/catalog", opTypes{Out: pkgapps.Catalog{}})
	describe("GET", "/api/v1/apps/catalog/{id}/schema", opTypes{
		Out:  json.RawMessage{},
		Free: "The app's own install form schema, as its catalog entry ships it.",
	})
	describe("POST", "/api/v1/apps/catalog/sync", opTypes{Out: appMessage{}})
	describe("GET", "/api/v1/apps/installed", opTypes{Out: appList{}})
	describe("POST", "/api/v1/apps/install", opTypes{In: pkgapps.InstallRequest{}, Out: appInstallResult{}, Status: http.StatusCreated})

	describe("GET", "/api/v1/apps/{id}", opTypes{Out: appView{}})
	// keep_data is a query parameter; a body {"keep_data": bool}
	// (pkgapps.DeleteRequest) is read too when one is sent.
	describe("DELETE", "/api/v1/apps/{id}", opTypes{Out: appMessage{}})
	describe("GET", "/api/v1/apps/{id}/events", opTypes{Out: appEventList{}})
	// Plain text; with follow=true (or 1), a text/event-stream of one line
	// per event instead.
	describe("GET", "/api/v1/apps/{id}/logs", opTypes{Out: notJSON{ContentType: "text/plain"}})

	describe("POST", "/api/v1/apps/{id}/start", opTypes{Out: appMessage{}})
	describe("POST", "/api/v1/apps/{id}/stop", opTypes{Out: appMessage{}})
	describe("POST", "/api/v1/apps/{id}/restart", opTypes{Out: appMessage{}})
	describe("POST", "/api/v1/apps/{id}/upgrade", opTypes{In: pkgapps.UpgradeRequest{}, Out: appUpgradeResult{}})
	describe("POST", "/api/v1/apps/{id}/rollback", opTypes{In: pkgapps.RollbackRequest{}, Out: appMessage{}})
	describe("POST", "/api/v1/apps/{id}/snapshots", opTypes{Out: pkgapps.AppSnapshot{}, Status: http.StatusCreated})
	describe("POST", "/api/v1/apps/{id}/health", opTypes{Out: appHealthResult{}})
}
