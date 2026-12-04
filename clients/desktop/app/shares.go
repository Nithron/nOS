package app

// Selective sync in the app (pre-v1 F-13): the shares with their state,
// one folder level of a share read from nOS, and the folders chosen.

import (
	"context"
	"path"
	"sort"
	"time"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/db"
	"nos/clients/sync-core/selection"
)

// ShareInfo is one share as the Settings view lists it.
type ShareInfo struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Off      bool     `json:"off"`
	Folders  []string `json:"folders"` // none: all of it
	ReadOnly bool     `json:"read_only"`
}

// FolderInfo is one folder of a share.
type FolderInfo struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// ShareToggle turns a share on or off (with the Settings view's save).
type ShareToggle struct {
	ID  string `json:"id"`
	Off bool   `json:"off"`
}

const listTimeout = 20 * time.Second

// GetShares lists the shares on nOS with their state here.
func (a *App) GetShares() ([]ShareInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	shares, err := api.NewClient(a.cfg).ListShares(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ShareInfo, 0, len(shares))
	for _, s := range shares {
		out = append(out, ShareInfo{ID: s.ID, Name: s.Name, Off: a.cfg.ShareOff(s.ID), Folders: a.cfg.GetSelection(s.ID), ReadOnly: s.ReadOnly})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ListFolders reads the folders in one folder of a share on nOS.
func (a *App) ListFolders(shareID, dir string) ([]FolderInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	items, err := api.NewWebDAVClient(a.cfg).List(ctx, shareID, "/"+dir)
	if err != nil {
		return nil, err
	}
	out := []FolderInfo{}
	for _, it := range items {
		if it.IsDir {
			out = append(out, FolderInfo{Name: it.Path, Path: path.Join(dir, it.Path)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// SetShareFolders chooses a share's folders (none: all of it) and restarts
// the sync. Folders newly chosen come down; nothing is deleted.
func (a *App) SetShareFolders(shareID string, folders []string) error {
	next := selection.Normalize(folders)
	added := selection.Added(a.cfg.GetSelection(shareID), next)
	if err := a.cfg.SetShare(shareID, a.cfg.ShareOff(shareID), next, added); err != nil {
		return err
	}
	return a.restartIfConfigured()
}

// setSharesOff applies the Settings view's share switches. A share turned
// off is forgotten by the sync (its files stay on both sides), so files
// deleted here meanwhile are never deleted on nOS; turned on again, it
// comes down as on the first sync.
func (a *App) setSharesOff(toggles []ShareToggle) (bool, error) {
	changed := false
	for _, t := range toggles {
		if a.cfg.ShareOff(t.ID) == t.Off {
			continue
		}
		changed = true
		var added []string
		if !t.Off {
			added = []string{""}
		}
		if err := a.cfg.SetShare(t.ID, t.Off, a.cfg.GetSelection(t.ID), added); err != nil {
			return changed, err
		}
		if t.Off {
			if err := a.forgetShare(t.ID); err != nil {
				return changed, err
			}
		}
	}
	return changed, nil
}

// forgetShare drops a share's entries from the sync database.
func (a *App) forgetShare(shareID string) error {
	if eng := a.eng(); eng != nil {
		return eng.ForgetShare(shareID)
	}
	database, err := db.Open()
	if err != nil {
		return err
	}
	defer database.Close()
	return database.DeleteFilesByShare(shareID)
}

func (a *App) restartIfConfigured() error {
	if !a.cfg.IsConfigured() || !a.cfg.GetSyncEnabled() {
		return nil
	}
	return a.initEngine()
}
