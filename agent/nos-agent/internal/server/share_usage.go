package server

import (
	"context"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ShareUsage is a share subvolume's space against its quota.
type ShareUsage struct {
	// Quota: quotas are on for the pool and this subvolume has a qgroup.
	Quota bool  `json:"quota"`
	Used  int64 `json:"used"`
	// Limit is the quota; 0 = none.
	Limit int64 `json:"limit"`
}

var qgroupShow = func(ctx context.Context, path string) ([]byte, error) {
	return exec.CommandContext(ctx, "btrfs", "qgroup", "show", "-reF", "--raw", path).Output()
}

// parseQgroupShow reads the subvolume's own line (level 0) of
// `btrfs qgroup show -reF --raw`: qgroupid, referenced, exclusive, max
// referenced, max exclusive ("none" when unlimited), [path].
func parseQgroupShow(out string) (ShareUsage, bool) {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || !strings.HasPrefix(f[0], "0/") {
			continue
		}
		used, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			continue
		}
		u := ShareUsage{Quota: true, Used: used}
		for _, v := range f[3:5] {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 && (u.Limit == 0 || n < u.Limit) {
				u.Limit = n
			}
		}
		return u, true
	}
	return ShareUsage{}, false
}

// handleShareUsage answers GET /v1/shares/usage?path=<share folder>.
func handleShareUsage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	path := r.URL.Query().Get("path")
	if err := validateSharePath(path); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !btrfsSubvolume(path) {
		writeJSON(w, http.StatusOK, ShareUsage{})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	out, err := qgroupShow(ctx, path)
	if err != nil { // quotas off for this pool
		writeJSON(w, http.StatusOK, ShareUsage{})
		return
	}
	u, _ := parseQgroupShow(string(out))
	writeJSON(w, http.StatusOK, u)
}
