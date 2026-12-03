package engine

import (
	"context"
	"os"
	"time"

	"nos/clients/sync-core/api"
)

// reportTimeout bounds a conflict report, so a slow server doesn't hold up
// the sync.
const reportTimeout = 15 * time.Second

// reportConflict tells nOS about a conflict this device kept both versions
// of, so the user's other devices and the web interface list it and a
// choice there acts on the two files (pre-v1 #82: nOS never heard of one).
// The copy is still on its way up: nOS takes this device's version from
// the report until the copy arrives. A report that fails is logged; the
// conflict stays on this device's own list.
func (e *Engine) reportConflict(shareID, path, copyPath, copyLocal, localHash string, localModTime time.Time, remote api.FileChange) error {
	local := api.FileVersion{Hash: localHash, Modified: localModTime}
	if info, err := os.Stat(copyLocal); err == nil {
		local.Size = info.Size()
	}
	parent := e.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, reportTimeout)
	defer cancel()
	return e.apiClient.ReportConflict(ctx, api.ConflictReport{
		ShareID:       shareID,
		Path:          path,
		CopyPath:      copyPath,
		LocalVersion:  local,
		RemoteVersion: api.FileVersion{Hash: remote.Hash, Size: remote.Size, Modified: remote.MTime},
	})
}
