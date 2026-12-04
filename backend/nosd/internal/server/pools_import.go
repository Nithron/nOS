package server

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"nos/backend/nosd/internal/config"
	"nos/backend/nosd/pkg/agentclient"
	"nos/backend/nosd/pkg/httpx"

	"github.com/rs/zerolog/log"
)

type discoveredPool struct {
	Label   string   `json:"label"`
	UUID    string   `json:"uuid"`
	Devices []string `json:"devices"`
	Mount   string   `json:"mount,omitempty"`
}

// GET /api/v1/pools/discover
func handlePoolsDiscover(w http.ResponseWriter, r *http.Request) {
	list := discoverBtrfs()
	writeJSON(w, list)
}

func discoverBtrfs() []discoveredPool {
	out := []discoveredPool{}
	// Try `btrfs filesystem show --raw`
	if _, err := exec.LookPath("btrfs"); err == nil {
		if b, err := exec.Command("btrfs", "filesystem", "show", "--raw").CombinedOutput(); err == nil {
			out = parseBtrfsShow(string(b))
		}
	}
	// Best-effort mountpoint detection via /proc/mounts
	mounts := map[string]string{}
	if f, err := os.Open("/proc/mounts"); err == nil {
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			line := scan.Text()
			if strings.Contains(line, " btrfs ") {
				parts := strings.Fields(line)
				if len(parts) >= 2 {
					mounts[parts[0]] = parts[1]
				}
			}
		}
		_ = f.Close()
	}
	for i := range out {
		for _, d := range out[i].Devices {
			if m, ok := mounts[d]; ok {
				out[i].Mount = m
				break
			}
		}
	}
	return out
}

var reShow = regexp.MustCompile(`(?m)Label:\s+'([^']*)'.*?uuid:\s+([0-9a-fA-F-]+)`)

func parseBtrfsShow(s string) []discoveredPool {
	pools := []discoveredPool{}
	blocks := strings.Split(s, "\n\n")
	for _, blk := range blocks {
		blk = strings.TrimSpace(blk)
		if blk == "" {
			continue
		}
		m := reShow.FindStringSubmatch(blk)
		if len(m) < 3 {
			continue
		}
		label := strings.TrimSpace(m[1])
		uuid := strings.TrimSpace(m[2])
		devs := []string{}
		for _, ln := range strings.Split(blk, "\n") {
			ln = strings.TrimSpace(ln)
			if strings.HasPrefix(ln, "\tdevid") && strings.Contains(ln, " path ") {
				parts := strings.Split(ln, " path ")
				if len(parts) == 2 {
					devs = append(devs, strings.TrimSpace(parts[1]))
				}
			}
		}
		pools = append(pools, discoveredPool{Label: label, UUID: uuid, Devices: devs})
	}
	return pools
}

// POST /api/v1/pools/import: mount an existing btrfs filesystem as a pool.
// nos-agent mounts it, makes the pool subvolumes it lacks and adds the fstab
// line once the mount worked; only then is the pool recorded. (This used to
// send the steps one by one, ignore every error and answer "ok".)
func handlePoolsImport(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body poolImportRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			httpx.WriteTypedError(w, http.StatusBadRequest, "pool.import.invalid", "The request could not be read", 0)
			return
		}
		uuid := strings.ToLower(strings.TrimSpace(body.UUID))
		if uuid == "" {
			httpx.WriteTypedError(w, http.StatusBadRequest, "pool.import.invalid", "uuid required (see /api/v1/pools/discover)", 0)
			return
		}
		mount := strings.TrimSpace(body.Mountpoint)
		if mount == "" {
			name := strings.TrimSpace(body.Label)
			if name == "" {
				name = uuid
			}
			mount = filepath.Join("/mnt", poolDirName(name))
		}
		if cur := currentPoolTx(uuid); cur != "" {
			httpx.WriteTypedError(w, http.StatusConflict, "pool.busy", "The pool is busy (transaction "+cur+")", 0)
			return
		}
		opts := strings.TrimSpace(body.MountOptions)
		if opts == "" {
			opts = computeDefaultMountOpts(r.Context(), []string{"/dev/disk/by-uuid/" + uuid})
		}
		var reply struct {
			Device string `json:"device"`
			Fstab  string `json:"fstab"`
		}
		err := agentclient.New(cfg.AgentSocket()).PostJSON(r.Context(), "/v1/pools/import",
			map[string]string{"uuid": uuid, "mountpoint": mount, "mount_options": opts}, &reply)
		if err != nil {
			httpx.WriteTypedError(w, http.StatusBadGateway, "pool.import.failed", "Could not import the pool: "+err.Error(), 0)
			return
		}
		if err := recordPool(cfg, poolOptionsRecord{Name: body.Label, Mount: mount, UUID: uuid, MountOptions: opts}); err != nil {
			log.Error().Err(err).Str("mount", mount).Msg("pools: could not record the imported pool")
		}
		writeJSON(w, poolImportResult{OK: true, Mountpoint: mount, Device: reply.Device, Fstab: reply.Fstab})
	}
}

// poolImportRequest names the btrfs filesystem to import (from
// /api/v1/pools/discover) and where and how to mount it.
type poolImportRequest struct {
	UUID         string `json:"uuid"`
	Label        string `json:"label"`
	Mountpoint   string `json:"mountpoint"`
	MountOptions string `json:"mountOptions"`
}

// poolImportResult is where an imported pool is mounted, and its fstab line.
type poolImportResult struct {
	OK         bool   `json:"ok"`
	Mountpoint string `json:"mountpoint"`
	Device     string `json:"device"`
	Fstab      string `json:"fstab"`
}

// poolDirName makes a mount point name of letters, digits and . _ - only.
func poolDirName(name string) string {
	b := []byte(strings.ToLower(name))
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			b[i] = '_'
		}
	}
	if s := strings.Trim(string(b), "._-"); s != "" {
		return s
	}
	return "pool"
}
