package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Pool import as one operation: nosd names an existing btrfs filesystem by
// UUID and where to mount it; the agent checks both, mounts it (nosuid,
// nodev), makes the pool subvolumes it lacks, and adds the fstab line only
// once the mount worked. nosd used to do this through /v1/fstab/ensure and
// /v1/run, ignoring every error: the fstab line was written before anything
// was known to work, and /v1/run refused "btrfs subvolume create".

type poolImportRequest struct {
	UUID         string `json:"uuid"`
	Mountpoint   string `json:"mountpoint"`
	MountOptions string `json:"mount_options"`
}

type poolImportResponse struct {
	OK         bool   `json:"ok"`
	Device     string `json:"device"`
	Mountpoint string `json:"mountpoint"`
	Fstab      string `json:"fstab"`
}

var btrfsUUIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// poolSubvolumes are the subvolumes every nOS pool has (pool create makes
// them too).
var poolSubvolumes = []string{"data", "snaps", "apps"}

func handlePoolImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req poolImportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	req.UUID = strings.ToLower(strings.TrimSpace(req.UUID))
	if !btrfsUUIDRe.MatchString(req.UUID) {
		writeErr(w, http.StatusBadRequest, "uuid: the filesystem's UUID")
		return
	}
	if !validPoolMountpoint(req.Mountpoint) {
		writeErr(w, http.StatusBadRequest, "mountpoint: a path below /srv or /mnt")
		return
	}
	if err := noSymlinkOnPath(req.Mountpoint); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.MountOptions) == "" {
		req.MountOptions = defaultPoolMountOptions
	}
	opts, err := validPoolOptions(req.MountOptions)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	mountOpts := strings.Join(append(append([]string{}, opts...), poolAlwaysOptions...), ",")

	poolOpMu.Lock()
	defer poolOpMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), poolOpTimeout)
	defer cancel()

	if tabHas("fstab", 1, func(v string) bool { return v == req.Mountpoint }) ||
		tabHas("fstab", 0, func(v string) bool { return strings.EqualFold(v, "UUID="+req.UUID) }) {
		writeErr(w, http.StatusConflict, "/etc/fstab already has a line for this pool or mount point")
		return
	}
	if mounted, err := isMountedBtrfs(req.Mountpoint); err != nil || mounted {
		writeErr(w, http.StatusConflict, req.Mountpoint+" is already a mount point")
		return
	}
	dev, err := poolCommand(ctx, "blkid", "-U", req.UUID)
	if err != nil || !validDevice(dev) {
		writeErr(w, http.StatusNotFound, "no filesystem with UUID "+req.UUID)
		return
	}
	if fstype, _ := poolCommand(ctx, "blkid", "-s", "TYPE", "-o", "value", dev); fstype != "btrfs" {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("%s is %q, not btrfs", dev, fstype))
		return
	}
	if err := makeMountpoint(req.Mountpoint); err != nil {
		writeErr(w, http.StatusInternalServerError, "mount point: "+err.Error())
		return
	}
	if out, err := poolCommand(ctx, "mount", "-t", "btrfs", "-o", mountOpts, "UUID="+req.UUID, req.Mountpoint); err != nil {
		writeErr(w, http.StatusInternalServerError, "mount: "+truncate(out, 300))
		return
	}
	unmount := func() { _, _ = poolCommand(context.Background(), "umount", req.Mountpoint) }
	for _, sv := range poolSubvolumes {
		p := filepath.Join(req.Mountpoint, sv)
		if _, err := os.Lstat(p); err == nil {
			continue
		}
		if out, err := poolCommand(ctx, "btrfs", "subvolume", "create", p); err != nil {
			unmount()
			writeErr(w, http.StatusInternalServerError, "subvolume "+sv+": "+truncate(out, 300))
			return
		}
	}
	line := fmt.Sprintf("UUID=%s %s btrfs %s,nofail 0 0", req.UUID, req.Mountpoint, mountOpts)
	if err := editTab("fstab", func(lines []string) []string { return append(lines, line) }); err != nil {
		unmount()
		writeErr(w, http.StatusInternalServerError, "add to /etc/fstab: "+err.Error())
		return
	}
	logAuthPriv("pools.import " + req.UUID + " " + req.Mountpoint)
	writeJSON(w, http.StatusOK, poolImportResponse{OK: true, Device: dev, Mountpoint: req.Mountpoint, Fstab: line})
}
