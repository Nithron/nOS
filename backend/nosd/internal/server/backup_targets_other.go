//go:build !linux

package server

// btrfsSubvolume: Btrfs is Linux's; elsewhere nothing is one.
func btrfsSubvolume(string) bool { return false }
