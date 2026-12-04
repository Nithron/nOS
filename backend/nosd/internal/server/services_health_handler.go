package server

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"nos/backend/nosd/internal/config"
	"nos/backend/nosd/pkg/agentclient"
	"nos/backend/nosd/pkg/httpx"

	"github.com/go-chi/chi/v5"
)

// ServiceHealth represents the health status of a service
type ServiceHealth struct {
	Name        string    `json:"name"`
	DisplayName string    `json:"display_name"`
	Status      string    `json:"status"` // running, stopped, failed, unknown
	Enabled     bool      `json:"enabled"`
	Healthy     bool      `json:"healthy"`
	PID         int       `json:"pid,omitempty"`
	Memory      int64     `json:"memory_bytes,omitempty"`
	CPU         float64   `json:"cpu_percent,omitempty"`
	Uptime      int64     `json:"uptime_seconds,omitempty"`
	StartTime   time.Time `json:"start_time,omitempty"`
	Logs        []string  `json:"logs,omitempty"`
	LastError   string    `json:"last_error,omitempty"`
}

// ServiceHealthSummary represents overall service health
type ServiceHealthSummary struct {
	TotalServices   int             `json:"total_services"`
	RunningServices int             `json:"running_services"`
	FailedServices  int             `json:"failed_services"`
	Services        []ServiceHealth `json:"services"`
	LastCheck       time.Time       `json:"last_check"`
}

// serviceLogs is a service's recent journal lines; Lines counts them.
type serviceLogs struct {
	Service string   `json:"service"`
	Lines   int      `json:"lines"`
	Logs    []string `json:"logs"`
}

// serviceRestartResult answers a restart with the service's health after it.
type serviceRestartResult struct {
	Message string        `json:"message"`
	Status  ServiceHealth `json:"status"`
}

// Critical nOS services to monitor
var criticalServices = []string{
	"nosd",
	"nos-agent",
	"caddy",
	"smbd",
	"nfs-server",
	"docker",
	"snapd",
}

// handleServicesHealth returns the health status of all services
func handleServicesHealth(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		summary := ServiceHealthSummary{
			Services:  []ServiceHealth{},
			LastCheck: time.Now(),
		}

		for _, serviceName := range criticalServices {
			service := getServiceHealth(serviceName)
			summary.Services = append(summary.Services, service)
			summary.TotalServices++

			switch service.Status {
			case "running":
				summary.RunningServices++
			case "failed":
				summary.FailedServices++
			}
		}

		writeJSON(w, summary)
	}
}

// handleServiceHealth returns the health status of a specific service
func handleServiceHealth(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		serviceName := chi.URLParam(r, "service")
		if serviceName == "" {
			httpx.WriteTypedError(w, http.StatusBadRequest, "service.required", "Service name is required", 0)
			return
		}

		// Validate service name (security)
		isValid := false
		for _, allowed := range criticalServices {
			if serviceName == allowed {
				isValid = true
				break
			}
		}

		// Also allow checking any systemd service if it starts with "nos-"
		if !isValid && strings.HasPrefix(serviceName, "nos-") {
			isValid = true
		}

		if !isValid {
			httpx.WriteTypedError(w, http.StatusForbidden, "service.not_allowed", "Service monitoring not allowed for this service", 0)
			return
		}

		service := getServiceHealth(serviceName)
		writeJSON(w, service)
	}
}

// handleServiceLogs returns recent logs for a service
func handleServiceLogs(cfg config.Config) http.HandlerFunc {
	agent := agentclient.New(cfg.AgentSocket())
	return func(w http.ResponseWriter, r *http.Request) {
		service := chi.URLParam(r, "service")
		lines := 100
		if l, err := strconv.Atoi(r.URL.Query().Get("lines")); err == nil && l > 0 {
			lines = l
		}
		// nosd can't read the system journal: the agent reads it, for the
		// units it allows, at most 2000 lines (pre-v1 #27).
		var out struct {
			Lines []string `json:"lines"`
		}
		if err := agent.PostJSON(r.Context(), "/v1/journal", map[string]any{"unit": service, "lines": lines}, &out); err != nil {
			writeAgentServiceError(w, err, "service.logs_failed", "Couldn't read the service's log")
			return
		}
		writeJSON(w, serviceLogs{Service: service, Lines: len(out.Lines), Logs: out.Lines})
	}
}

// writeAgentServiceError answers an agent refusal (an unknown or a forbidden
// unit) as 403, anything else as 502.
func writeAgentServiceError(w http.ResponseWriter, err error, code, msg string) {
	var ae *agentclient.HTTPError
	if errors.As(err, &ae) && ae.Status == http.StatusBadRequest {
		httpx.WriteTypedError(w, http.StatusForbidden, "service.not_allowed", agentErrorMessage(err), 0)
		return
	}
	httpx.WriteTypedError(w, http.StatusBadGateway, code, msg+": "+err.Error(), 0)
}

// handleServiceRestart restarts a service
func handleServiceRestart(cfg config.Config) http.HandlerFunc {
	agent := agentclient.New(cfg.AgentSocket())
	return func(w http.ResponseWriter, r *http.Request) {
		service := chi.URLParam(r, "service")
		// nosd can't restart a service: the agent does, for the units it
		// allows, never nosd or itself (pre-v1 #28).
		if err := agent.PostJSON(r.Context(), "/v1/service/restart", map[string]any{"unit": service}, nil); err != nil {
			writeAgentServiceError(w, err, "service.restart_failed", "Couldn't restart the service")
			return
		}
		writeJSON(w, serviceRestartResult{
			Message: fmt.Sprintf("Service %s restarted", service),
			Status:  getServiceHealth(service),
		})
	}
}

// getServiceHealth gets the health status of a single service
func getServiceHealth(serviceName string) ServiceHealth {
	service := ServiceHealth{
		Name:        serviceName,
		DisplayName: getServiceDisplayName(serviceName),
		Status:      "unknown",
		Enabled:     false,
		Healthy:     false,
	}

	if runtime.GOOS == "linux" {
		// Get service status from systemd
		if output, err := exec.Command("systemctl", "show", serviceName, "--no-page").Output(); err == nil {
			props := parseSystemdShow(string(output))

			// Parse status
			if state, ok := props["ActiveState"]; ok {
				switch state {
				case "active":
					service.Status = "running"
					service.Healthy = true
				case "inactive":
					service.Status = "stopped"
				case "failed":
					service.Status = "failed"
				case "activating":
					service.Status = "starting"
				case "deactivating":
					service.Status = "stopping"
				}
			}

			// Parse enabled state
			if enabled, ok := props["UnitFileState"]; ok {
				service.Enabled = enabled == "enabled" || enabled == "enabled-runtime"
			}

			// Parse PID
			if mainPID, ok := props["MainPID"]; ok {
				if pid, err := strconv.Atoi(mainPID); err == nil && pid > 0 {
					service.PID = pid
				}
			}

			// Parse memory usage
			if mem, ok := props["MemoryCurrent"]; ok && mem != "[not set]" {
				if memBytes, err := strconv.ParseInt(mem, 10, 64); err == nil {
					service.Memory = memBytes
				}
			}

			// CPU time used since start (systemd counts nanoseconds).
			var cpuNSec int64
			if cpuUsage, ok := props["CPUUsageNSec"]; ok && cpuUsage != "[not set]" {
				cpuNSec, _ = strconv.ParseInt(cpuUsage, 10, 64)
			}

			// Parse uptime
			if timestamp, ok := props["ActiveEnterTimestamp"]; ok && timestamp != "" {
				// Parse systemd timestamp format
				if t, err := parseSystemdTimestamp(timestamp); err == nil {
					service.StartTime = t
					service.Uptime = int64(time.Since(t).Seconds())
				}
			}
			// The CPU share is the average since the service started (one
			// core = 100%). It was a fixed 0.1 for any service that had used
			// the CPU at all.
			if service.Uptime > 0 && cpuNSec > 0 {
				service.CPU = averageCPUPercent(cpuNSec, service.Uptime)
			}

			// Get last error if failed
			if service.Status == "failed" {
				if result, ok := props["Result"]; ok {
					service.LastError = fmt.Sprintf("Service failed with result: %s", result)
				}
			}
		}

	} else {
		// Fallback for non-Linux systems
		service.Status = "unknown"
		service.Logs = []string{"Service monitoring not available on this platform"}
	}

	return service
}

// parseSystemdTimestamp parses systemd timestamp format
func parseSystemdTimestamp(timestamp string) (time.Time, error) {
	// Systemd format: "Mon 2024-01-15 10:30:45 UTC"
	// Try multiple formats
	formats := []string{
		"Mon 2006-01-02 15:04:05 MST",
		"Mon 2006-01-02 15:04:05.000000 MST",
		time.RFC3339,
	}

	for _, format := range formats {
		if t, err := time.Parse(format, timestamp); err == nil {
			return t, nil
		}
	}

	// If none work, try to parse as Unix timestamp
	if strings.HasPrefix(timestamp, "n/a") || timestamp == "" {
		return time.Time{}, fmt.Errorf("no timestamp available")
	}

	return time.Time{}, fmt.Errorf("unable to parse timestamp: %s", timestamp)
}

// These functions are already defined in monitoring_handler.go
// We'll use those instead

// averageCPUPercent is CPU time over wall time since start, as a percentage
// of one core, to one decimal.
func averageCPUPercent(cpuNSec, uptimeSec int64) float64 {
	pct := float64(cpuNSec) / 1e9 / float64(uptimeSec) * 100
	return math.Round(pct*10) / 10
}
