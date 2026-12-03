package server

import (
	"encoding/json"
	"net/http"
	"runtime"
	"strings"
	"time"

	"nos/backend/nosd/internal/config"
	"nos/backend/nosd/internal/disks"
	"nos/backend/nosd/pkg/httpx"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/load"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/net"
)

// SystemHealthResponse represents system health metrics
type SystemHealthResponse struct {
	CPU       float64     `json:"cpu"`
	Load1     float64     `json:"load1"`
	Load5     float64     `json:"load5"`
	Load15    float64     `json:"load15"`
	Memory    MemoryInfo  `json:"memory"`
	Swap      SwapInfo    `json:"swap"`
	Uptime    int64       `json:"uptimeSec"`
	TempCPU   *float64    `json:"tempCpu"`
	Timestamp int64       `json:"timestamp"`
	Network   NetworkInfo `json:"network"`
	DiskIO    DiskIOStats `json:"diskIO"`
}

// MemoryInfo represents memory usage
type MemoryInfo struct {
	Total     uint64  `json:"total"`
	Used      uint64  `json:"used"`
	Free      uint64  `json:"free"`
	Available uint64  `json:"available"`
	UsagePct  float64 `json:"usagePct"`
	Cached    uint64  `json:"cached"`
	Buffers   uint64  `json:"buffers"`
}

// SwapInfo represents swap usage
type SwapInfo struct {
	Total    uint64  `json:"total"`
	Used     uint64  `json:"used"`
	Free     uint64  `json:"free"`
	UsagePct float64 `json:"usagePct"`
}

// NetworkInfo represents network statistics
type NetworkInfo struct {
	BytesRecv   uint64 `json:"bytesRecv"`
	BytesSent   uint64 `json:"bytesSent"`
	PacketsRecv uint64 `json:"packetsRecv"`
	PacketsSent uint64 `json:"packetsSent"`
	RxSpeed     uint64 `json:"rxSpeed"`
	TxSpeed     uint64 `json:"txSpeed"`
}

// DiskIOStats represents disk I/O statistics
type DiskIOStats struct {
	ReadBytes  uint64 `json:"readBytes"`
	WriteBytes uint64 `json:"writeBytes"`
	ReadOps    uint64 `json:"readOps"`
	WriteOps   uint64 `json:"writeOps"`
	ReadSpeed  uint64 `json:"readSpeed"`
	WriteSpeed uint64 `json:"writeSpeed"`
}

// DiskHealthResponse represents a disk's health information
type DiskHealthResponse struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Model      string      `json:"model"`
	Serial     string      `json:"serial"`
	SizeBytes  uint64      `json:"sizeBytes"`
	State      string      `json:"state"`
	TempC      *float64    `json:"tempC"`
	UsagePct   float64     `json:"usagePct"`
	Smart      SmartStatus `json:"smart"`
	Filesystem string      `json:"filesystem"`
	MountPoint string      `json:"mountPoint"`
}

// SmartStatus represents SMART health status
type SmartStatus struct {
	Passed     bool                   `json:"passed"`
	Attributes map[string]interface{} `json:"attrs,omitempty"`
	TestStatus string                 `json:"testStatus"`
}

// Network speed calculation cache
var (
	lastNetStats      net.IOCountersStat
	lastNetStatsTime  time.Time
	lastDiskStats     disk.IOCountersStat
	lastDiskStatsTime time.Time
)

// handleSystemHealth handles GET /api/health/system
func handleSystemHealth(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		health := SystemHealthResponse{
			Timestamp: time.Now().Unix(),
		}

		// CPU usage
		if cpuPercent, err := cpu.Percent(100*time.Millisecond, false); err == nil && len(cpuPercent) > 0 {
			health.CPU = cpuPercent[0]
		}

		// Load averages
		if loadAvg, err := load.Avg(); err == nil {
			health.Load1 = loadAvg.Load1
			health.Load5 = loadAvg.Load5
			health.Load15 = loadAvg.Load15
		}

		// Memory
		if vmStat, err := mem.VirtualMemory(); err == nil {
			health.Memory = MemoryInfo{
				Total:     vmStat.Total,
				Used:      vmStat.Used,
				Free:      vmStat.Free,
				Available: vmStat.Available,
				UsagePct:  vmStat.UsedPercent,
				Cached:    vmStat.Cached,
				Buffers:   vmStat.Buffers,
			}
		}

		// Swap
		if swapStat, err := mem.SwapMemory(); err == nil {
			health.Swap = SwapInfo{
				Total:    swapStat.Total,
				Used:     swapStat.Used,
				Free:     swapStat.Free,
				UsagePct: swapStat.UsedPercent,
			}
		}

		// Uptime
		if uptime, err := host.Uptime(); err == nil {
			health.Uptime = int64(uptime)
		}

		// Network stats with speed calculation
		if netStats, err := net.IOCounters(false); err == nil && len(netStats) > 0 {
			current := netStats[0]
			now := time.Now()

			health.Network = NetworkInfo{
				BytesRecv:   current.BytesRecv,
				BytesSent:   current.BytesSent,
				PacketsRecv: current.PacketsRecv,
				PacketsSent: current.PacketsSent,
			}

			// Calculate speed if we have previous stats
			if !lastNetStatsTime.IsZero() {
				duration := now.Sub(lastNetStatsTime).Seconds()
				if duration > 0 {
					health.Network.RxSpeed = uint64(float64(current.BytesRecv-lastNetStats.BytesRecv) / duration)
					health.Network.TxSpeed = uint64(float64(current.BytesSent-lastNetStats.BytesSent) / duration)
				}
			}

			lastNetStats = current
			lastNetStatsTime = now
		}

		// Disk I/O stats with speed calculation
		if diskStats, err := disk.IOCounters(); err == nil {
			var totalRead, totalWrite, totalReadOps, totalWriteOps uint64
			for _, stat := range diskStats {
				totalRead += stat.ReadBytes
				totalWrite += stat.WriteBytes
				totalReadOps += stat.ReadCount
				totalWriteOps += stat.WriteCount
			}

			now := time.Now()
			health.DiskIO = DiskIOStats{
				ReadBytes:  totalRead,
				WriteBytes: totalWrite,
				ReadOps:    totalReadOps,
				WriteOps:   totalWriteOps,
			}

			// Calculate speed if we have previous stats
			if !lastDiskStatsTime.IsZero() {
				duration := now.Sub(lastDiskStatsTime).Seconds()
				if duration > 0 {
					health.DiskIO.ReadSpeed = uint64(float64(totalRead-lastDiskStats.ReadBytes) / duration)
					health.DiskIO.WriteSpeed = uint64(float64(totalWrite-lastDiskStats.WriteBytes) / duration)
				}
			}

			lastDiskStats = disk.IOCountersStat{
				ReadBytes:  totalRead,
				WriteBytes: totalWrite,
			}
			lastDiskStatsTime = now
		}

		// CPU temperature (platform-specific, may not be available)
		if runtime.GOOS == "linux" {
			if temps, err := host.SensorsTemperatures(); err == nil {
				for _, temp := range temps {
					if temp.SensorKey == "coretemp_core_0" || temp.SensorKey == "cpu_thermal" {
						health.TempCPU = &temp.Temperature
						break
					}
				}
			}
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(health); err != nil {
			http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		}
	}
}

// handleDiskHealth handles GET /api/health/disks
// handleDiskHealth lists the physical disks with their SMART health, read
// through nos-agent. It listed mounted partitions instead, with SMART always
// "passed" and the model "Unknown": every disk looked healthy whatever its
// drive reported. A disk without SMART data is "unknown", never "healthy".
func handleDiskHealth(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := disks.Collect(r.Context())
		if err != nil {
			httpx.WriteTypedError(w, http.StatusInternalServerError, "disks.list_failed", "Could not list the disks: "+err.Error(), 0)
			return
		}
		out := []DiskHealthResponse{}
		for _, d := range list {
			if d.Type != "disk" || d.Path == "" {
				continue
			}
			out = append(out, diskHealthOf(d, disks.SmartSummaryFor(r.Context(), cfg.AgentSocket(), d.Path)))
		}
		writeJSON(w, out)
	}
}

// diskHealthOf is a disk's entry: its state from SMART (critical when the
// drive reports a failure or media errors, warning on reallocated sectors or
// above 55 °C, unknown without SMART data).
func diskHealthOf(d disks.Disk, sum *disks.SmartSummary) DiskHealthResponse {
	h := DiskHealthResponse{ID: d.Name, Name: d.Path, Model: strings.TrimSpace(d.Vendor + " " + d.Model), Serial: d.Serial, State: "unknown"}
	if d.SizeBytes > 0 {
		h.SizeBytes = uint64(d.SizeBytes)
	}
	if sum == nil {
		h.Smart.TestStatus = "unavailable"
		return h
	}
	if sum.TempCelsius != nil {
		t := float64(*sum.TempCelsius)
		h.TempC = &t
	}
	h.Smart.Attributes = map[string]interface{}{}
	if sum.PowerOnHours != nil {
		h.Smart.Attributes["power_on_hours"] = *sum.PowerOnHours
	}
	if sum.Reallocated != nil {
		h.Smart.Attributes["reallocated_sectors"] = *sum.Reallocated
	}
	if sum.MediaErrors != nil {
		h.Smart.Attributes["media_errors"] = *sum.MediaErrors
	}
	if sum.LastSelfTest != "" {
		h.Smart.Attributes["last_self_test"] = sum.LastSelfTest
	}
	switch {
	// A failed self-test is a failing drive, even when its overall SMART
	// status still says passed (F-2).
	case sum.Healthy != nil && !*sum.Healthy, sum.MediaErrors != nil && *sum.MediaErrors > 0, sum.LastSelfTest == "failed":
		h.State, h.Smart.TestStatus = "critical", "failed"
	case sum.Reallocated != nil && *sum.Reallocated > 0, h.TempC != nil && *h.TempC > 55:
		h.State, h.Smart.TestStatus = "warning", "passed"
		h.Smart.Passed = sum.Healthy != nil && *sum.Healthy
	case sum.Healthy != nil && *sum.Healthy:
		h.State, h.Smart.Passed, h.Smart.TestStatus = "healthy", true, "passed"
	default:
		h.Smart.TestStatus = "unknown"
	}
	return h
}
