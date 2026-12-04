package server

import "nos/backend/nosd/internal/api"

// The health, dashboard, events, metrics stream and jobs bodies (F-15).
func init() {
	describe("GET", "/api/v1/health", opTypes{Out: healthStatus{}})
	describe("GET", "/api/v1/health/system", opTypes{Out: SystemHealthResponse{}})
	describe("GET", "/api/v1/health/disks", opTypes{Out: []DiskHealthResponse{}})
	describe("GET", "/api/v1/health/disks/summary", opTypes{Out: api.DisksSummary{}})
	describe("GET", "/api/v1/health/services", opTypes{Out: ServiceHealthSummary{}})
	describe("GET", "/api/v1/health/services/{service}", opTypes{Out: ServiceHealth{}})
	describe("GET", "/api/v1/health/services/{service}/logs", opTypes{Out: serviceLogs{}})
	describe("POST", "/api/v1/health/services/{service}/restart", opTypes{Out: serviceRestartResult{}})

	describe("GET", "/api/v1/dashboard", opTypes{Out: api.DashboardResponse{}})
	describe("GET", "/api/v1/events/recent", opTypes{Out: []api.EventInfo{}})
	describe("GET", "/api/v1/metrics/stream", opTypes{Out: notJSON{ContentType: "text/event-stream"}})

	describe("GET", "/api/v1/jobs/recent", opTypes{Out: []Job{}})
	describe("GET", "/api/v1/jobs/{id}", opTypes{Out: Job{}})
}
