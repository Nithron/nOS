package sync

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// OpenInShare opens rel inside the share at sharePath with every part of the
// path resolved inside the share in the same call (openat2 with
// RESOLVE_BENEATH): a link anywhere on the path that leads out, even one made
// after ResolveInShare checked it, is refused (pre-v1 found 136: the open
// followed it). Where the kernel has no openat2, the last part is opened
// without following a link (O_NOFOLLOW) after ResolveInShare's check.
func OpenInShare(sharePath, rel string, flag int, perm os.FileMode) (*os.File, error) {
	full, err := ResolveInShare(sharePath, rel)
	if err != nil {
		return nil, err
	}
	return openBeneath(sharePath, rel, full, flag, perm)
}

// openBeneath is OpenInShare's open: rel resolved inside sharePath by the
// kernel itself, whatever changed since the check.
func openBeneath(sharePath, rel, full string, flag int, perm os.FileMode) (*os.File, error) {
	root, err := os.Open(sharePath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	inside := strings.TrimPrefix(filepath.Clean("/"+rel), "/")
	if inside == "" {
		inside = "."
	}
	how := &unix.OpenHow{
		Flags:   uint64(flag) | unix.O_CLOEXEC,
		Mode:    uint64(perm.Perm()),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS,
	}
	fd, err := unix.Openat2(int(root.Fd()), inside, how)
	switch {
	case err == nil:
		return os.NewFile(uintptr(fd), full), nil
	case errors.Is(err, unix.ENOSYS):
		return os.OpenFile(full, flag|unix.O_NOFOLLOW, perm)
	case errors.Is(err, unix.EXDEV):
		return nil, ErrOutsideShare // the path left the share
	default:
		return nil, &os.PathError{Op: "open", Path: full, Err: err}
	}
}
