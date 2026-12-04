package server

import (
	"net/http"

	"nos/backend/nosd/pkg/alerts"
	"nos/backend/nosd/pkg/monitor"
)

// The monitor's bodies: metrics, alert rules, channels and events (F-15).
func init() {
	describe("GET", "/api/v1/monitor/overview", opTypes{Out: monitor.MonitorOverview{}})
	describe("POST", "/api/v1/monitor/timeseries", opTypes{In: monitor.TimeSeriesQuery{}, Out: monitor.TimeSeries{}})
	describe("GET", "/api/v1/monitor/devices", opTypes{Out: monitorDevices{}})
	describe("GET", "/api/v1/monitor/services", opTypes{Out: monitorServices{}})
	describe("GET", "/api/v1/monitor/btrfs", opTypes{Out: monitorBtrfs{}})

	describe("GET", "/api/v1/monitor/alerts/rules", opTypes{Out: alertRuleList{}})
	describe("POST", "/api/v1/monitor/alerts/rules", opTypes{In: alerts.AlertRule{}, Out: alerts.AlertRule{}, Status: http.StatusCreated})
	describe("GET", "/api/v1/monitor/alerts/rules/{id}", opTypes{Out: alerts.AlertRule{}})
	describe("PATCH", "/api/v1/monitor/alerts/rules/{id}", opTypes{In: alerts.AlertRule{}, Out: alerts.AlertRule{}})
	describe("DELETE", "/api/v1/monitor/alerts/rules/{id}", opTypes{Out: alertDeleted{}})

	describe("GET", "/api/v1/monitor/alerts/channels", opTypes{Out: alertChannelList{}})
	describe("POST", "/api/v1/monitor/alerts/channels", opTypes{In: alerts.NotificationChannel{}, Out: alerts.NotificationChannel{}, Status: http.StatusCreated})
	describe("POST", "/api/v1/monitor/alerts/channels/test", opTypes{In: alerts.NotificationChannel{}, Out: alertTestResult{}})
	describe("GET", "/api/v1/monitor/alerts/channels/{id}", opTypes{Out: alerts.NotificationChannel{}})
	describe("PATCH", "/api/v1/monitor/alerts/channels/{id}", opTypes{In: alerts.NotificationChannel{}, Out: alerts.NotificationChannel{}})
	describe("DELETE", "/api/v1/monitor/alerts/channels/{id}", opTypes{Out: alertDeleted{}})
	describe("POST", "/api/v1/monitor/alerts/channels/{id}/test", opTypes{Out: alertTestResult{}})

	describe("GET", "/api/v1/monitor/alerts/events", opTypes{Out: alertEventList{}})
	describe("GET", "/api/v1/monitor/alerts/active", opTypes{Out: activeAlertList{}})
	describe("GET", "/api/v1/monitor/alerts/settings", opTypes{Out: alertSettingsView{}})
	describe("PUT", "/api/v1/monitor/alerts/settings", opTypes{In: alerts.Settings{}, Out: alertSettingsView{}})
	describe("POST", "/api/v1/monitor/alerts/check", opTypes{Out: activeAlertList{}})
}
