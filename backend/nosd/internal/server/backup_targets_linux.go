package server

import "golang.org/x/sys/unix"

// btrfsSubvolumeRootIno is the inode number of every Btrfs subvolume's root.
const btrfsSubvolumeRootIno = 256

// btrfsSubvolume reports whether path is the root of a Btrfs subvolume: on
// Btrfs, with the inode number subvolume roots have.
func btrfsSubvolume(path string) bool {
	var fs unix.Statfs_t
	if err := unix.Statfs(path, &fs); err != nil || int64(fs.Type) != unix.BTRFS_SUPER_MAGIC {
		return false
	}
	var st unix.Stat_t
	return unix.Stat(path, &st) == nil && st.Ino == btrfsSubvolumeRootIno
}
