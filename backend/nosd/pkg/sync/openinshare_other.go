//go:build !linux

package sync

import "os"

// OpenInShare opens rel inside the share at sharePath (see the Linux file:
// there every part of the path is resolved inside the share).
func OpenInShare(sharePath, rel string, flag int, perm os.FileMode) (*os.File, error) {
	full, err := ResolveInShare(sharePath, rel)
	if err != nil {
		return nil, err
	}
	return os.OpenFile(full, flag, perm)
}
