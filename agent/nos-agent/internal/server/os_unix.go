//go:build !windows

package server

import (
	"errors"
	"os"
	"syscall"
)

func mustBeRoot() error {
	if os.Geteuid() != 0 {
		return errors.New("nos-agent must run as root")
	}
	_ = syscall.Umask(0o002)
	return nil
}

// isSubvolume reports whether p is the root of a btrfs subvolume (its inode
// number is 256).
func isSubvolume(p string) (bool, error) {
	info, err := os.Lstat(p)
	if err != nil || !info.IsDir() {
		return false, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Ino == 256, nil
}
