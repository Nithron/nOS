package server

import "nos/backend/nosd/internal/policy"

// The system, telemetry, about, support, appearance, policy and OpenAPI
// document's bodies (F-15).
func init() {
	describe("GET", "/api/v1/system/info", opTypes{Out: SystemInfoBasic{}})
	describe("GET", "/api/v1/system/services", opTypes{Out: []ServiceStatus{}})
	describe("GET", "/api/v1/system/metrics", opTypes{Out: SystemHealthResponse{}})
	describe("GET", "/api/v1/system/hostname", opTypes{Out: HostnameConfig{}})
	describe("POST", "/api/v1/system/hostname", opTypes{In: HostnameConfig{}, Out: systemConfigOK{}})
	describe("GET", "/api/v1/system/timezone", opTypes{Out: TimezoneConfig{}})
	describe("POST", "/api/v1/system/timezone", opTypes{In: TimezoneConfig{}, Out: systemConfigOK{}})
	describe("GET", "/api/v1/system/timezones", opTypes{Out: timezoneList{}})
	describe("GET", "/api/v1/system/ntp", opTypes{Out: NTPConfig{}})
	describe("POST", "/api/v1/system/ntp", opTypes{In: NTPConfig{}, Out: systemConfigOK{}})
	// JSON, sent as an attachment (nos-config-<time>.json).
	describe("GET", "/api/v1/system/export", opTypes{Out: configFile{}})
	describe("POST", "/api/v1/system/import", opTypes{In: configFile{}, Out: importResult{}})

	describe("GET", "/api/v1/telemetry/consent", opTypes{Out: TelemetryConsent{}})
	describe("POST", "/api/v1/telemetry/consent", opTypes{In: TelemetryConsent{}, Out: systemConfigOK{}})

	describe("GET", "/api/v1/about", opTypes{Out: AboutInfo{}})
	describe("GET", "/api/v1/support/bundle", opTypes{Out: notJSON{ContentType: "application/gzip"}})
	describe("GET", "/api/v1/settings/appearance", opTypes{Out: AppearanceSettings{}})
	describe("PUT", "/api/v1/settings/appearance", opTypes{In: AppearanceSettings{}, Out: AppearanceSettings{}})
	describe("GET", "/api/v1/policy", opTypes{Out: policy.Policy{}})
	describe("PUT", "/api/v1/policy", opTypes{In: policy.Policy{}, Out: policy.Policy{}})

	describe("GET", "/api/v1/openapi.json", opTypes{Out: map[string]any{}, Free: "The OpenAPI document itself (this document)"})
}
