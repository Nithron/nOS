package engine

import (
	"fmt"
	"path/filepath"
	"strings"
)

// shareLocalPath is where a path from the server lives under the share's
// folder root. A path that would land outside root, or on root itself, is
// refused: empty, absolute, with a ".." part, or one that a separator of
// this system turns into such (a "\" on Windows) (pre-v1 #76: server paths
// were joined as they came, before writes, renames and deletions).
func shareLocalPath(root, rel string) (string, error) {
	if rel == "" || strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", fmt.Errorf("unsafe path from the server: %q", rel)
	}
	for _, part := range strings.Split(rel, "/") {
		if part == ".." {
			return "", fmt.Errorf("unsafe path from the server: %q", rel)
		}
	}
	p := filepath.Join(root, filepath.FromSlash(rel))
	inside, err := filepath.Rel(root, p)
	if err != nil || inside == "." || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe path from the server: %q", rel)
	}
	return p, nil
}
