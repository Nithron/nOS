package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// freeConflictName is the conflict copy's name for path: "name (Conflict
// <time>).ext", and " 2", " 3", ... before the closing bracket when that is
// taken in the share's folder (pre-v1 #90: two conflicts on a file within a
// second got the same name, and the second copy replaced the first).
func freeConflictName(sharePath, path string, at time.Time) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	stamp := at.Format("2006-01-02 15-04-05")
	name := fmt.Sprintf("%s (Conflict %s)%s", base, stamp, ext)
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(sharePath, filepath.FromSlash(name))); errors.Is(err, os.ErrNotExist) {
			return name
		}
		name = fmt.Sprintf("%s (Conflict %s %d)%s", base, stamp, n, ext)
	}
}
