package server

// The audit log's bodies (F-15).
func init() {
	describe("GET", "/api/v1/audit", opTypes{Out: auditEntryList{}})
	// JSON lines by default; with format=csv the body is text/csv.
	describe("GET", "/api/v1/audit/export", opTypes{Out: notJSON{ContentType: "application/x-ndjson"}})
	describe("GET", "/api/v1/audit/verify", opTypes{Out: auditVerifyResult{}})
	describe("GET", "/api/v1/audit/settings", opTypes{Out: auditSettings{}})
	describe("PUT", "/api/v1/audit/settings", opTypes{In: auditSettings{}, Out: auditSettings{}})
}
