package engine

import (
	"path"

	"nos/clients/sync-core/api"
)

// Selective sync (pre-v1 F-13): a folder chosen again, or a share turned on
// again, is listed on the server and each file is treated as a change from
// it: missing here, it comes down; here too, it is decided as on the first
// sync. Nothing is deleted on either side.

func (e *Engine) bringDown(shareID, shareName string) {
	for _, folder := range e.cfg.GetResync(shareID) {
		err := e.walkRemote(shareID, folder, func(rel string, info api.RemoteFileInfo) error {
			return e.processRemoteChange(shareID, shareName, api.FileChange{
				Path: rel, Type: api.ChangeCreate, Size: info.Size, MTime: info.ModTime, IsDir: info.IsDir,
			})
		})
		if err != nil {
			e.logger.Warn().Err(err).Str("folder", folder).Msg("A chosen folder couldn't be brought down yet; tried again next time")
			continue
		}
		e.dbErr("ResyncDone", e.cfg.ResyncDone(shareID, folder))
	}
}

// walkRemote calls fn for each folder and file under dir on the server,
// a folder before what is in it.
func (e *Engine) walkRemote(shareID, dir string, fn func(rel string, info api.RemoteFileInfo) error) error {
	items, err := e.webdav.List(e.ctx, shareID, "/"+dir)
	if err != nil {
		return err
	}
	for _, it := range items {
		rel := path.Join(dir, it.Path)
		if err := fn(rel, it); err != nil {
			return err
		}
		if it.IsDir {
			if err := e.walkRemote(shareID, rel, fn); err != nil {
				return err
			}
		}
	}
	return nil
}
