package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
	"nos/backend/nosd/pkg/alerts"
	"nos/backend/nosd/pkg/monitor"
)

// MonitorHandler provides API handlers for monitoring
type MonitorHandler struct {
	logger      zerolog.Logger
	collector   *monitor.Collector
	storage     *monitor.TimeSeriesStorage
	alertEngine *alerts.Engine
	// checkNow runs the disk and pool checks at once (F-11; set in deps).
	checkNow func(context.Context)
}

// NewMonitorHandler creates a new monitor handler
func NewMonitorHandler(logger zerolog.Logger, collector *monitor.Collector, storage *monitor.TimeSeriesStorage, alertEngine *alerts.Engine) *MonitorHandler {
	return &MonitorHandler{
		logger:      logger.With().Str("component", "monitor-handler").Logger(),
		collector:   collector,
		storage:     storage,
		alertEngine: alertEngine,
	}
}

// Routes returns the monitoring API routes. Alert rules, channels (which
// hold SMTP passwords and webhook URLs) and events are for admins.
func (h *MonitorHandler) Routes(adminRequired func(http.Handler) http.Handler) chi.Router {
	r := chi.NewRouter()

	// Metrics
	r.Get("/overview", h.GetOverview)
	r.Post("/timeseries", h.QueryTimeSeries)
	r.Get("/devices", h.GetDevices)
	r.Get("/services", h.GetServices)
	r.Get("/btrfs", h.GetBtrfsMetrics)

	// Alerts
	r.Route("/alerts", func(r chi.Router) {
		r.Use(adminRequired)
		// Rules
		r.Get("/rules", h.ListAlertRules)
		r.Post("/rules", h.CreateAlertRule)
		r.Get("/rules/{id}", h.GetAlertRule)
		r.Patch("/rules/{id}", h.UpdateAlertRule)
		r.Delete("/rules/{id}", h.DeleteAlertRule)

		// Channels
		r.Get("/channels", h.ListChannels)
		r.Post("/channels", h.CreateChannel)
		r.Post("/channels/test", h.TestChannelForm)
		r.Get("/channels/{id}", h.GetChannel)
		r.Patch("/channels/{id}", h.UpdateChannel)
		r.Delete("/channels/{id}", h.DeleteChannel)
		r.Post("/channels/{id}/test", h.TestChannel)

		// Events
		r.Get("/events", h.ListAlertEvents)
		// Alerts as events (F-11): the open ones, and the settings.
		r.Get("/active", h.ListActiveAlerts)
		r.Get("/settings", h.GetAlertSettings)
		r.Put("/settings", h.PutAlertSettings)
		r.Post("/check", h.CheckAlertsNow)
	})

	return r
}

// The monitor's bodies (F-15).

// monitorDevices is GET /monitor/devices: the disks of the overview.
type monitorDevices struct {
	Disks []monitor.DiskMetrics `json:"disks"`
}

// monitorServices is GET /monitor/services: the services of the overview.
type monitorServices struct {
	Services []monitor.ServiceMetrics `json:"services"`
}

// monitorBtrfs is GET /monitor/btrfs: the btrfs metrics of the overview.
type monitorBtrfs struct {
	Btrfs []monitor.BtrfsMetrics `json:"btrfs"`
}

// alertRuleList is the alert rules.
type alertRuleList struct {
	Rules []*alerts.AlertRule `json:"rules"`
}

// alertChannelList is the notification channels, their secrets masked.
type alertChannelList struct {
	Channels []*alerts.NotificationChannel `json:"channels"`
}

// alertDeleted answers a rule or channel deleted.
type alertDeleted struct {
	Status string `json:"status"`
}

// alertTestResult is a test notification's outcome; Error is set when it failed.
type alertTestResult struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// alertEventList is the alert history, newest first.
type alertEventList struct {
	Events []alerts.AlertEvent `json:"events"`
}

// activeAlertList is the open alerts, the most severe first.
type activeAlertList struct {
	Alerts []alerts.Active `json:"alerts"`
}

// alertSettingsView is the alert settings with every kind there is.
type alertSettingsView struct {
	Settings alerts.Settings `json:"settings"`
	Kinds    []string        `json:"kinds"`
}

// Metrics handlers

func (h *MonitorHandler) GetOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := h.collector.GetOverview()
	if err != nil {
		h.logger.Error().Err(err).Msg("Failed to get overview")
		respondError(w, http.StatusInternalServerError, "Failed to get overview")
		return
	}

	// Add active alerts count
	events := h.alertEngine.ListEvents(100)
	activeCount := 0
	for _, event := range events {
		if event.State == "firing" && event.ClearedAt == nil {
			activeCount++
		}
	}
	overview.AlertsActive = activeCount

	respondJSON(w, http.StatusOK, overview)
}

func (h *MonitorHandler) QueryTimeSeries(w http.ResponseWriter, r *http.Request) {
	var query monitor.TimeSeriesQuery
	if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Default time range if not specified
	if query.EndTime.IsZero() {
		query.EndTime = time.Now()
	}
	if query.StartTime.IsZero() {
		query.StartTime = query.EndTime.Add(-1 * time.Hour)
	}

	// Default step if not specified
	if query.Step == 0 {
		duration := query.EndTime.Sub(query.StartTime)
		if duration <= time.Hour {
			query.Step = time.Minute
		} else if duration <= 24*time.Hour {
			query.Step = 5 * time.Minute
		} else {
			query.Step = time.Hour
		}
	}

	ts, err := h.storage.Query(query)
	if err != nil {
		h.logger.Error().Err(err).Msg("Failed to query time series")
		respondError(w, http.StatusInternalServerError, "Failed to query metrics")
		return
	}

	respondJSON(w, http.StatusOK, ts)
}

func (h *MonitorHandler) GetDevices(w http.ResponseWriter, r *http.Request) {
	// Get disk metrics with SMART data
	overview, err := h.collector.GetOverview()
	if err != nil {
		h.logger.Error().Err(err).Msg("Failed to get devices")
		respondError(w, http.StatusInternalServerError, "Failed to get devices")
		return
	}

	respondJSON(w, http.StatusOK, monitorDevices{Disks: overview.Disks})
}

func (h *MonitorHandler) GetServices(w http.ResponseWriter, r *http.Request) {
	overview, err := h.collector.GetOverview()
	if err != nil {
		h.logger.Error().Err(err).Msg("Failed to get services")
		respondError(w, http.StatusInternalServerError, "Failed to get services")
		return
	}

	respondJSON(w, http.StatusOK, monitorServices{Services: overview.Services})
}

func (h *MonitorHandler) GetBtrfsMetrics(w http.ResponseWriter, r *http.Request) {
	overview, err := h.collector.GetOverview()
	if err != nil {
		h.logger.Error().Err(err).Msg("Failed to get btrfs metrics")
		respondError(w, http.StatusInternalServerError, "Failed to get btrfs metrics")
		return
	}

	respondJSON(w, http.StatusOK, monitorBtrfs{Btrfs: overview.Btrfs})
}

// Alert handlers

func (h *MonitorHandler) ListAlertRules(w http.ResponseWriter, r *http.Request) {
	rules := h.alertEngine.ListRules()
	respondJSON(w, http.StatusOK, alertRuleList{Rules: rules})
}

func (h *MonitorHandler) CreateAlertRule(w http.ResponseWriter, r *http.Request) {
	var rule alerts.AlertRule
	if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := h.alertEngine.CreateRule(&rule); err != nil {
		h.logger.Error().Err(err).Msg("Failed to create alert rule")
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusCreated, rule)
}

func (h *MonitorHandler) GetAlertRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	rule, err := h.alertEngine.GetRule(id)
	if err != nil {
		respondError(w, http.StatusNotFound, "Rule not found")
		return
	}

	respondJSON(w, http.StatusOK, rule)
}

func (h *MonitorHandler) UpdateAlertRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var rule alerts.AlertRule
	if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := h.alertEngine.UpdateRule(id, &rule); err != nil {
		h.logger.Error().Err(err).Msg("Failed to update alert rule")
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, rule)
}

func (h *MonitorHandler) DeleteAlertRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.alertEngine.DeleteRule(id); err != nil {
		h.logger.Error().Err(err).Msg("Failed to delete alert rule")
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, alertDeleted{Status: "deleted"})
}

func (h *MonitorHandler) ListChannels(w http.ResponseWriter, r *http.Request) {
	channels := h.alertEngine.ListChannels()
	respondJSON(w, http.StatusOK, alertChannelList{Channels: channels})
}

func (h *MonitorHandler) CreateChannel(w http.ResponseWriter, r *http.Request) {
	var channel alerts.NotificationChannel
	if err := json.NewDecoder(r.Body).Decode(&channel); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := h.alertEngine.CreateChannel(&channel); err != nil {
		h.logger.Error().Err(err).Msg("Failed to create channel")
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusCreated, channel)
}

func (h *MonitorHandler) GetChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	channel, err := h.alertEngine.GetChannel(id)
	if err != nil {
		respondError(w, http.StatusNotFound, "Channel not found")
		return
	}

	// The engine masks the secrets (found 143).
	respondJSON(w, http.StatusOK, channel)
}

func (h *MonitorHandler) UpdateChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var channel alerts.NotificationChannel
	if err := json.NewDecoder(r.Body).Decode(&channel); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// The engine keeps secrets sent back masked or left out (found 143).
	if err := h.alertEngine.UpdateChannel(id, &channel); err != nil {
		h.logger.Error().Err(err).Msg("Failed to update channel")
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, channel)
}

func (h *MonitorHandler) DeleteChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.alertEngine.DeleteChannel(id); err != nil {
		h.logger.Error().Err(err).Msg("Failed to delete channel")
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, alertDeleted{Status: "deleted"})
}

func (h *MonitorHandler) TestChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.alertEngine.TestChannel(id); err != nil {
		h.logger.Error().Err(err).Msg("Test notification failed")
		respondJSON(w, http.StatusOK, alertTestResult{Success: false, Error: err.Error()})
		return
	}

	respondJSON(w, http.StatusOK, alertTestResult{Success: true})
}

func (h *MonitorHandler) ListAlertEvents(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	events := h.alertEngine.ListEvents(limit)
	respondJSON(w, http.StatusOK, alertEventList{Events: events})
}

// ListActiveAlerts answers the open alerts, the most severe first (F-11).
func (h *MonitorHandler) ListActiveAlerts(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, activeAlertList{Alerts: h.alertEngine.ActiveAlerts()})
}

// GetAlertSettings answers which kinds are on and the thresholds, with
// the kinds there are.
func (h *MonitorHandler) GetAlertSettings(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, alertSettingsView{Settings: h.alertEngine.GetSettings(), Kinds: alerts.Kinds})
}

// PutAlertSettings replaces them; a kind turned off drops its open alerts.
func (h *MonitorHandler) PutAlertSettings(w http.ResponseWriter, r *http.Request) {
	var s alerts.Settings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&s); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.alertEngine.SetSettings(s); err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, alertSettingsView{Settings: h.alertEngine.GetSettings(), Kinds: alerts.Kinds})
}

// CheckAlertsNow runs the disk and pool checks now instead of at the next
// 10 minutes, and answers the open alerts.
func (h *MonitorHandler) CheckAlertsNow(w http.ResponseWriter, r *http.Request) {
	if h.checkNow == nil {
		respondError(w, http.StatusServiceUnavailable, "The alert checks are not running")
		return
	}
	h.checkNow(r.Context())
	h.ListActiveAlerts(w, r)
}

// TestChannelForm sends a test with a channel's settings as the form has
// them, before they are saved (F-11).
func (h *MonitorHandler) TestChannelForm(w http.ResponseWriter, r *http.Request) {
	var ch alerts.NotificationChannel
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&ch); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.alertEngine.TestChannelConfig(&ch); err != nil {
		respondJSON(w, http.StatusOK, alertTestResult{Success: false, Error: err.Error()})
		return
	}
	respondJSON(w, http.StatusOK, alertTestResult{Success: true})
}
