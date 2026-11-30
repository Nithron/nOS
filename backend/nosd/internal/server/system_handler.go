package server

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog/log"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
)

// SystemInfoBasic represents basic system information
type SystemInfoBasic struct {
	Hostname    string `json:"hostname"`
	Uptime      int64  `json:"uptime"`
	Kernel      string `json:"kernel"`
	Version     string `json:"version"`
	Arch        string `json:"arch,omitempty"`
	CPUCount    int    `json:"cpuCount,omitempty"`
	MemoryTotal uint64 `json:"memoryTotal,omitempty"`
	MemoryUsed  uint64 `json:"memoryUsed,omitempty"`
}

// ServiceStatus represents the status of a system service
type ServiceStatus struct {
	Name    string `json:"name"`
	Status  string `json:"status"` // running, stopped, failed, unknown
	Enabled bool   `json:"enabled"`
	Uptime  uint64 `json:"uptime,omitempty"`
}

// SystemHandler handles system-related endpoints
type SystemHandler struct{}

// NewSystemHandler creates a new system handler
func NewSystemHandler() *SystemHandler {
	return &SystemHandler{}
}

// Routes registers the system routes
func (h *SystemHandler) Routes() chi.Router {
	r := chi.NewRouter()

	r.Get("/info", h.GetSystemInfo)
	r.Get("/services", h.GetServices)

	return r
}

// GetSystemInfo returns system information
// GET /api/v1/system/info
func (h *SystemHandler) GetSystemInfo(w http.ResponseWriter, r *http.Request) {
	info := SystemInfoBasic{
		Arch: runtime.GOARCH,
	}

	// Get hostname
	hostname, err := os.Hostname()
	if err == nil {
		info.Hostname = hostname
	}

	// Get host info (uptime, kernel)
	if hostInfo, err := host.Info(); err == nil {
		info.Uptime = int64(hostInfo.Uptime)
		info.Kernel = hostInfo.KernelVersion
		info.Version = hostInfo.Platform + " " + hostInfo.PlatformVersion
	}

	// Get CPU count
	if cpuCount, err := cpu.Counts(true); err == nil {
		info.CPUCount = cpuCount
	}

	// Get memory info
	if memInfo, err := mem.VirtualMemory(); err == nil {
		info.MemoryTotal = memInfo.Total
		info.MemoryUsed = memInfo.Used
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(info); err != nil {
		log.Error().Err(err).Msg("Failed to encode system info")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

// GetServices returns the status of system services
// GET /api/v1/system/services
func (h *SystemHandler) GetServices(w http.ResponseWriter, r *http.Request) {
	services := []ServiceStatus{
		{
			Name:    "nosd",
			Status:  "running", // We're running if we're serving this request
			Enabled: h.isServiceEnabled("nosd"),
			Uptime:  uint64(time.Since(startTime).Seconds()),
		},
		{
			Name:    "nos-agent",
			Status:  h.checkServiceStatus("nos-agent"),
			Enabled: h.isServiceEnabled("nos-agent"),
		},
		{
			Name:    "caddy",
			Status:  h.checkServiceStatus("caddy"),
			Enabled: h.isServiceEnabled("caddy"),
		},
		{
			Name:    "docker",
			Status:  h.checkServiceStatus("docker"),
			Enabled: h.isServiceEnabled("docker"),
		},
		{
			Name:    "smbd",
			Status:  h.checkServiceStatus("smbd"),
			Enabled: h.isServiceEnabled("smbd"),
		},
		{
			Name:    "nfs-server",
			Status:  h.checkServiceStatus("nfs-server"),
			Enabled: h.isServiceEnabled("nfs-server"),
		},
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(services); err != nil {
		log.Error().Err(err).Msg("Failed to encode services")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

// systemctlQuery asks systemd about a unit (is-active, is-enabled): the
// word it prints, with an error when it exits non-zero, as it does for
// "inactive" or "disabled". Reading a unit's state needs no privileges.
// Tests replace it.
var systemctlQuery = func(args ...string) (string, error) {
	out, err := exec.Command("systemctl", args...).Output()
	return strings.TrimSpace(string(out)), err
}

// checkServiceStatus is a unit's state as the web shows it (pre-v1 #35: it
// was always "unknown").
func (h *SystemHandler) checkServiceStatus(service string) string {
	state, _ := systemctlQuery("is-active", service)
	switch state {
	case "active":
		return "running"
	case "inactive":
		return "stopped"
	case "failed":
		return "failed"
	default:
		return "unknown"
	}
}

// isServiceEnabled is whether the unit starts at boot (pre-v1 #35: true for
// Samba and NFS whatever they were, and assumed for the rest).
func (h *SystemHandler) isServiceEnabled(service string) bool {
	state, _ := systemctlQuery("is-enabled", service)
	return state == "enabled"
}

var startTime = time.Now()
