package server

import (
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"nos/backend/nosd/internal/config"
)

// Event represents a system event
type Event struct {
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Level     string    `json:"level"` // info, warning, error, critical
	Category  string    `json:"category"`
	Message   string    `json:"message"`
	Details   any       `json:"details,omitempty"`
}

// Alert represents a system alert
type Alert struct {
	ID          string     `json:"id"`
	Timestamp   time.Time  `json:"timestamp"`
	Severity    string     `json:"severity"` // low, medium, high, critical
	Category    string     `json:"category"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Resolved    bool       `json:"resolved"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
}

// Service represents a system service status
type Service struct {
	Name        string  `json:"name"`
	DisplayName string  `json:"display_name"`
	Status      string  `json:"status"` // running, stopped, failed, unknown
	Enabled     bool    `json:"enabled"`
	Memory      int64   `json:"memory_bytes,omitempty"`
	CPU         float64 `json:"cpu_percent,omitempty"`
	Uptime      int64   `json:"uptime_seconds,omitempty"`
}

// SystemMetrics represents system resource usage
type SystemMetrics struct {
	Timestamp   time.Time `json:"timestamp"`
	CPUPercent  float64   `json:"cpu_percent"`
	MemoryUsed  int64     `json:"memory_used_bytes"`
	MemoryTotal int64     `json:"memory_total_bytes"`
	DiskUsed    int64     `json:"disk_used_bytes"`
	DiskTotal   int64     `json:"disk_total_bytes"`
	LoadAverage []float64 `json:"load_average"`
	Uptime      int64     `json:"uptime_seconds"`
}

// handleMonitoringSystem returns system metrics in the format expected by frontend
func handleMonitoringSystem(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Create response structure matching frontend expectations
		response := map[string]any{
			"timestamp": time.Now().Unix() * 1000, // JavaScript expects milliseconds
			"cpu":       0.0,
			"load1":     0.0,
			"load5":     0.0,
			"load15":    0.0,
			"uptimeSec": int64(0),
			"memory": map[string]any{
				"total":     int64(0),
				"used":      int64(0),
				"free":      int64(0),
				"available": int64(0),
				"usagePct":  0.0,
				"cached":    int64(0),
				"buffers":   int64(0),
			},
			"swap": map[string]any{
				"total":    int64(0),
				"used":     int64(0),
				"free":     int64(0),
				"usagePct": 0.0,
			},
			"network": map[string]any{
				"bytesRecv":   int64(0),
				"bytesSent":   int64(0),
				"packetsRecv": int64(0),
				"packetsSent": int64(0),
				"rxSpeed":     0.0,
				"txSpeed":     0.0,
			},
			"diskIO": map[string]any{
				"readBytes":  int64(0),
				"writeBytes": int64(0),
				"readOps":    int64(0),
				"writeOps":   int64(0),
				"readSpeed":  0.0,
				"writeSpeed": 0.0,
			},
		}

		// Get CPU usage
		if runtime.GOOS == "linux" {
			if output, err := exec.Command("top", "-bn1").Output(); err == nil {
				lines := strings.Split(string(output), "\n")
				for _, line := range lines {
					if strings.Contains(line, "Cpu(s)") || strings.Contains(line, "%Cpu") {
						// Parse CPU line
						fields := strings.Fields(line)
						for i, field := range fields {
							if strings.HasSuffix(field, "id,") || strings.HasSuffix(field, "id") {
								if i > 0 {
									if idle, err := parseFloat(strings.TrimSuffix(fields[i-1], ",")); err == nil {
										response["cpu"] = 100.0 - idle
									}
								}
							}
						}
						break
					}
				}
			}

			// Get memory info
			memInfo := response["memory"].(map[string]any)
			swapInfo := response["swap"].(map[string]any)

			if data, err := os.ReadFile("/proc/meminfo"); err == nil {
				lines := strings.Split(string(data), "\n")
				for _, line := range lines {
					fields := strings.Fields(line)
					if len(fields) >= 2 {
						switch fields[0] {
						case "MemTotal:":
							if val, err := parseInt64(fields[1]); err == nil {
								memInfo["total"] = val * 1024 // Convert KB to bytes
							}
						case "MemFree:":
							if val, err := parseInt64(fields[1]); err == nil {
								memInfo["free"] = val * 1024
							}
						case "MemAvailable:":
							if val, err := parseInt64(fields[1]); err == nil {
								memInfo["available"] = val * 1024
							}
						case "Buffers:":
							if val, err := parseInt64(fields[1]); err == nil {
								memInfo["buffers"] = val * 1024
							}
						case "Cached:":
							if val, err := parseInt64(fields[1]); err == nil {
								memInfo["cached"] = val * 1024
							}
						case "SwapTotal:":
							if val, err := parseInt64(fields[1]); err == nil {
								swapInfo["total"] = val * 1024
							}
						case "SwapFree:":
							if val, err := parseInt64(fields[1]); err == nil {
								swapInfo["free"] = val * 1024
							}
						}
					}
				}

				// Calculate used and percentages
				if total := memInfo["total"].(int64); total > 0 {
					if available := memInfo["available"].(int64); available > 0 {
						memInfo["used"] = total - available
						memInfo["usagePct"] = float64(total-available) / float64(total) * 100
					} else if free := memInfo["free"].(int64); free > 0 {
						memInfo["used"] = total - free
						memInfo["usagePct"] = float64(total-free) / float64(total) * 100
					}
				}

				if swapTotal := swapInfo["total"].(int64); swapTotal > 0 {
					if swapFree := swapInfo["free"].(int64); swapFree > 0 {
						swapInfo["used"] = swapTotal - swapFree
						swapInfo["usagePct"] = float64(swapTotal-swapFree) / float64(swapTotal) * 100
					}
				}
			}

			// Get load average
			if data, err := os.ReadFile("/proc/loadavg"); err == nil {
				fields := strings.Fields(string(data))
				if len(fields) >= 3 {
					if load1, err := parseFloat(fields[0]); err == nil {
						response["load1"] = load1
					}
					if load5, err := parseFloat(fields[1]); err == nil {
						response["load5"] = load5
					}
					if load15, err := parseFloat(fields[2]); err == nil {
						response["load15"] = load15
					}
				}
			}

			// Get uptime
			if data, err := os.ReadFile("/proc/uptime"); err == nil {
				fields := strings.Fields(string(data))
				if len(fields) > 0 {
					if uptime, err := parseFloat(fields[0]); err == nil {
						response["uptimeSec"] = int64(uptime)
					}
				}
			}

			// Get network stats
			netInfo := response["network"].(map[string]any)
			if data, err := os.ReadFile("/proc/net/dev"); err == nil {
				lines := strings.Split(string(data), "\n")
				for _, line := range lines {
					if strings.Contains(line, ":") && !strings.HasPrefix(strings.TrimSpace(line), "lo:") {
						fields := strings.Fields(line)
						if len(fields) >= 10 {
							// fields[1] = rx bytes, fields[2] = rx packets
							// fields[9] = tx bytes, fields[10] = tx packets
							if rxBytes, err := parseInt64(fields[1]); err == nil {
								netInfo["bytesRecv"] = netInfo["bytesRecv"].(int64) + rxBytes
							}
							if rxPackets, err := parseInt64(fields[2]); err == nil {
								netInfo["packetsRecv"] = netInfo["packetsRecv"].(int64) + rxPackets
							}
							if txBytes, err := parseInt64(fields[9]); err == nil {
								netInfo["bytesSent"] = netInfo["bytesSent"].(int64) + txBytes
							}
							if txPackets, err := parseInt64(fields[10]); err == nil {
								netInfo["packetsSent"] = netInfo["packetsSent"].(int64) + txPackets
							}
						}
					}
				}
			}

			// Get disk I/O stats
			diskInfo := response["diskIO"].(map[string]any)
			if data, err := os.ReadFile("/proc/diskstats"); err == nil {
				lines := strings.Split(string(data), "\n")
				for _, line := range lines {
					fields := strings.Fields(line)
					if len(fields) >= 14 {
						// Only count physical disks (sd*, nvme*, hd*)
						devName := fields[2]
						if strings.HasPrefix(devName, "sd") || strings.HasPrefix(devName, "nvme") || strings.HasPrefix(devName, "hd") {
							// Skip partitions (e.g., sda1, sda2)
							if !strings.ContainsAny(devName[len(devName)-1:], "0123456789") {
								// fields[5] = reads completed, fields[6] = sectors read
								// fields[9] = writes completed, fields[10] = sectors written
								if reads, err := parseInt64(fields[3]); err == nil {
									diskInfo["readOps"] = diskInfo["readOps"].(int64) + reads
								}
								if sectorsRead, err := parseInt64(fields[5]); err == nil {
									diskInfo["readBytes"] = diskInfo["readBytes"].(int64) + (sectorsRead * 512)
								}
								if writes, err := parseInt64(fields[7]); err == nil {
									diskInfo["writeOps"] = diskInfo["writeOps"].(int64) + writes
								}
								if sectorsWritten, err := parseInt64(fields[9]); err == nil {
									diskInfo["writeBytes"] = diskInfo["writeBytes"].(int64) + (sectorsWritten * 512)
								}
							}
						}
					}
				}
			}
		} else {
			// Fallback for non-Linux systems - provide some default values
			response["cpu"] = 10.0
			memInfo := response["memory"].(map[string]any)
			memInfo["total"] = int64(8 * 1024 * 1024 * 1024) // 8GB
			memInfo["used"] = int64(4 * 1024 * 1024 * 1024)  // 4GB
			memInfo["free"] = int64(4 * 1024 * 1024 * 1024)  // 4GB
			memInfo["available"] = int64(4 * 1024 * 1024 * 1024)
			memInfo["usagePct"] = 50.0

			response["load1"] = 0.5
			response["load5"] = 0.5
			response["load15"] = 0.5
			response["uptimeSec"] = int64(86400) // 1 day
		}

		writeJSON(w, response)
	}
}

// Helper functions

func getServiceDisplayName(name string) string {
	displayNames := map[string]string{
		"nosd":       "nOS Daemon",
		"nos-agent":  "nOS Agent",
		"caddy":      "Web Server (Caddy)",
		"smbd":       "SMB/CIFS Server",
		"nfs-server": "NFS Server",
		"docker":     "Docker Engine",
	}
	if display, ok := displayNames[name]; ok {
		return display
	}
	return name
}

func parseSystemdShow(output string) map[string]string {
	props := make(map[string]string)
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			props[parts[0]] = parts[1]
		}
	}
	return props
}

func parseInt(s string) (int, error) {
	return strconv.Atoi(strings.TrimSpace(s))
}

func parseIntWithDefault(s string, defaultVal int) int {
	if s == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return defaultVal
	}
	return v
}

func parseInt64(s string) (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(s), 10, 64)
}

func parseFloat(s string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}
