package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// What the snapshot operations may touch. They took any directory and any
// snapshot id: nosd could archive /etc or /root into a folder it could read,
// extract any tarball as root over any folder, snapshot the system into a
// share, or stop any unit (nos-agent included).

// configSnapshotPath is the one folder snapshotted as a tar archive (nOS's
// configuration, before an update). A variable so tests can use another.
var configSnapshotPath = "/etc/nos"

// reSnapshotID: the ids the agent makes (UTC time, then the reason).
var reSnapshotID = regexp.MustCompile(`^\d{8}-\d{6}-[a-z0-9-]{1,64}$`)

// snapshotTarget checks that path may be snapshotted or restored as typ:
// tar only for nOS's configuration; btrfs only for a clean pool path below
// /srv or /mnt, never through a symbolic link.
func snapshotTarget(path, typ string) error {
	switch strings.ToLower(typ) {
	case "tar":
		if path != configSnapshotPath {
			return fmt.Errorf("tar snapshots are of %s only", configSnapshotPath)
		}
		return nil
	case "btrfs":
		if !isAllowedMountPath(path) || filepath.Clean(path) != path || strings.ContainsAny(path, "\n\r\x00") {
			return errors.New("path: a pool subvolume below /srv or /mnt")
		}
		return noSymlinkOnPath(path)
	default:
		return errors.New("type must be tar or btrfs")
	}
}

// restoreStopUnits are the services a restore may stop while it swaps a
// pool subvolume: the ones that can hold its files open.
var restoreStopUnits = regexp.MustCompile(`^(smbd|nmbd|nfs-server|docker|nos-app@[a-z0-9][a-z0-9-]{0,62})(\.service)?$`)

func checkStopServices(units []string) error {
	for _, u := range units {
		if !restoreStopUnits.MatchString(strings.TrimSpace(u)) {
			return fmt.Errorf("service %q can't be stopped for a restore", u)
		}
	}
	return nil
}
