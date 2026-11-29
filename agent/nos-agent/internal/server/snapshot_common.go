package server

import (
	"os"
	"path/filepath"
)

func snapshotsBaseDir() string {
	if v := os.Getenv("NOS_SNAPSHOT_BASE"); v != "" {
		return v
	}
	// nos-agent's own, root-only: the archives hold nOS's secret key, and
	// /var/lib/nos belongs to the nos user (nosd could replace an archive
	// that a rollback then extracts as root).
	return "/var/lib/nos-agent/snapshots"
}

func snapshotsTarDirForPath(path string) string {
	return filepath.Join(snapshotsBaseDir(), slugify(path))
}
