package server

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// A pool's health for the alerts (pre-v1 F-11): whether a device is
// missing, and each device's error counters, which only root can read.

var reDevStat = regexp.MustCompile(`^\[([^\]]+)\]\.(\w+)\s+(\d+)$`)

// parseDeviceStats sums `btrfs device stats` per device, keeping only the
// devices with errors.
func parseDeviceStats(out string) map[string]int64 {
	errs := map[string]int64{}
	for _, line := range strings.Split(out, "\n") {
		m := reDevStat.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		n, _ := strconv.ParseInt(m[3], 10, 64)
		if n > 0 {
			errs[m[1]] += n
		}
	}
	return errs
}

// showsMissing reads `btrfs filesystem show`: a missing device is said as
// "*** Some devices missing" or a "<missing disk>" line.
func showsMissing(out string) bool {
	l := strings.ToLower(out)
	return strings.Contains(l, "devices missing") || strings.Contains(l, "<missing disk>")
}

func handleBtrfsHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	mount := r.URL.Query().Get("mount")
	if !isBtrfsMount(mount) {
		writeErr(w, http.StatusBadRequest, "not a Btrfs mount point")
		return
	}
	show, err := btrfsCommand("filesystem", "show", mount)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, strings.TrimSpace(string(show)))
		return
	}
	stats, err := btrfsCommand("device", "stats", mount)
	if err != nil && len(stats) == 0 {
		writeErr(w, http.StatusInternalServerError, "btrfs device stats failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"missing": showsMissing(string(show)), "errors": parseDeviceStats(string(stats))})
}
