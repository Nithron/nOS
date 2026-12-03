// Package sync provides file synchronization functionality for nOS.
package sync

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"nos/backend/nosd/internal/fsatomic"
)

// Conflicts (pre-v1 #82). A sync client finds a conflict: a file changed on
// the device and on nOS since they last agreed. It keeps both: the device's
// version goes up beside the file as a conflict copy ("name (Conflict
// <time>).ext"), and nOS's version keeps the name. The client then reports
// it here, so every device of the user, and the web interface, can see it
// and choose. A choice acts on the two files on nOS, and each device follows
// through its change list. (The store had no caller: nothing was ever
// recorded, and resolving only set a flag.)

// ConflictResolution is what was kept.
type ConflictResolution string

const (
	// ResolutionKeepLocal keeps the device's version: the conflict copy's
	// content goes into the file, and the copy is deleted.
	ResolutionKeepLocal ConflictResolution = "keep_local"
	// ResolutionKeepRemote keeps nOS's version: the conflict copy is
	// deleted. Also how a conflict closes when someone deletes the copy.
	ResolutionKeepRemote ConflictResolution = "keep_remote"
	// ResolutionKeepBoth keeps both files as they are.
	ResolutionKeepBoth ConflictResolution = "keep_both"
)

// ResolvedByCopyRemoved is the resolver of a conflict that closed because
// its copy was deleted from nOS (in a synced folder or on a share).
const ResolvedByCopyRemoved = "copy_removed"

// resolvedKeep is how long a resolved conflict stays listed.
const resolvedKeep = 30 * 24 * time.Hour

// maxOpenPerDevice caps one device's open conflicts.
const maxOpenPerDevice = 1000

// ErrTooManyConflicts refuses a report from a device with maxOpenPerDevice
// open conflicts.
var ErrTooManyConflicts = errors.New("this device has too many open conflicts")

// FileVersion is one side of a conflict.
type FileVersion struct {
	Hash       string    `json:"hash"`
	Size       int64     `json:"size"`
	Modified   time.Time `json:"modified"`
	ModifiedBy string    `json:"modified_by,omitempty"`
}

// SyncConflict is a conflict a device reported. LocalVersion is the
// device's (now the copy at CopyPath), RemoteVersion nOS's under Path.
type SyncConflict struct {
	ID            string             `json:"id"`
	ShareID       string             `json:"share_id"`
	DeviceID      string             `json:"device_id"`
	Path          string             `json:"path"`
	CopyPath      string             `json:"copy_path"`
	LocalVersion  FileVersion        `json:"local_version"`
	RemoteVersion FileVersion        `json:"remote_version"`
	DetectedAt    time.Time          `json:"detected_at"`
	Resolved      bool               `json:"resolved"`
	Resolution    ConflictResolution `json:"resolution,omitempty"`
	ResolvedAt    *time.Time         `json:"resolved_at,omitempty"`
	ResolvedBy    string             `json:"resolved_by,omitempty"`
	// CopySeen is set once the copy has been on nOS: a copy that is gone
	// after that was deleted, one never seen may still be on its way up.
	CopySeen bool `json:"copy_seen,omitempty"`
}

// ConflictStore keeps the reported conflicts in conflicts/conflicts.json.
type ConflictStore struct {
	path      string
	conflicts map[string]*SyncConflict
	mu        sync.RWMutex
	now       func() time.Time
}

// NewConflictStore loads the store under dataDir.
func NewConflictStore(dataDir string) (*ConflictStore, error) {
	dir := filepath.Join(dataDir, "conflicts")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	s := &ConflictStore{
		path:      filepath.Join(dir, "conflicts.json"),
		conflicts: make(map[string]*SyncConflict),
		now:       time.Now,
	}
	var list []*SyncConflict
	if _, err := fsatomic.LoadJSON(s.path, &list); err != nil {
		return nil, err
	}
	for _, c := range list {
		s.conflicts[c.ID] = c
	}
	return s, nil
}

// ConflictReport is what a device reports.
type ConflictReport struct {
	ShareID, DeviceID, Path, CopyPath string
	Local, Remote                     FileVersion
	CopySeen                          bool
}

// Report records a conflict. A device's open conflict on the same file is
// updated (the newest copy and versions) rather than listed twice; created
// says which happened.
func (s *ConflictStore) Report(r ConflictReport) (c *SyncConflict, created bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	openCount := 0
	for _, c := range s.conflicts {
		if !c.Resolved && c.DeviceID == r.DeviceID {
			openCount++
		}
	}
	for _, open := range s.conflicts {
		if c := open; !c.Resolved && c.DeviceID == r.DeviceID && c.ShareID == r.ShareID && c.Path == r.Path {
			before := *c
			c.CopyPath, c.LocalVersion, c.RemoteVersion = r.CopyPath, r.Local, r.Remote
			c.DetectedAt, c.CopySeen = s.now(), r.CopySeen
			if err := s.save(); err != nil {
				*c = before
				return nil, false, err
			}
			return copyOf(c), false, nil
		}
	}
	if openCount >= maxOpenPerDevice {
		return nil, false, ErrTooManyConflicts
	}
	c = &SyncConflict{
		ID:            uuid.New().String(),
		ShareID:       r.ShareID,
		DeviceID:      r.DeviceID,
		Path:          r.Path,
		CopyPath:      r.CopyPath,
		LocalVersion:  r.Local,
		RemoteVersion: r.Remote,
		DetectedAt:    s.now(),
		CopySeen:      r.CopySeen,
	}
	s.conflicts[c.ID] = c
	if err := s.save(); err != nil {
		delete(s.conflicts, c.ID)
		return nil, false, err
	}
	return copyOf(c), true, nil
}

// GetConflict returns a copy of the conflict with id.
func (s *ConflictStore) GetConflict(id string) (*SyncConflict, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.conflicts[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	return copyOf(c), nil
}

// ListConflicts lists the conflicts of the given devices, newest first
// (never nil).
func (s *ConflictStore) ListConflicts(shareID string, deviceIDs []string, unresolvedOnly bool) []*SyncConflict {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []*SyncConflict{}
	for _, c := range s.conflicts {
		if shareID != "" && c.ShareID != shareID {
			continue
		}
		if !slices.Contains(deviceIDs, c.DeviceID) {
			continue
		}
		if unresolvedOnly && c.Resolved {
			continue
		}
		result = append(result, copyOf(c))
	}
	slices.SortFunc(result, func(a, b *SyncConflict) int { return b.DetectedAt.Compare(a.DetectedAt) })
	return result
}

// ResolveConflict marks an open conflict resolved. Resolving one that is
// already resolved returns it unchanged, except one that closed because its
// copy went: a resolution that deleted the copy itself may have raced the
// sweep, and its own record is the true one.
func (s *ConflictStore) ResolveConflict(id string, resolution ConflictResolution, resolvedBy string) (*SyncConflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.conflicts[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	if c.Resolved && c.ResolvedBy != ResolvedByCopyRemoved {
		return copyOf(c), nil
	}
	before := *c
	now := s.now()
	c.Resolved, c.Resolution, c.ResolvedAt, c.ResolvedBy = true, resolution, &now, resolvedBy
	if err := s.save(); err != nil {
		*c = before
		return nil, err
	}
	return copyOf(c), nil
}

// CopyState is whether an open conflict's copy is on nOS now.
type CopyState func(*SyncConflict) (exists bool, known bool)

// Sweep looks at each open conflict's copy: one that is there is marked
// seen, and one that was seen and is gone closes the conflict (someone
// deleted the copy: nOS's version is the one kept). known false (the share
// is gone or unreadable) changes nothing.
func (s *ConflictStore) Sweep(state CopyState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := s.pruneLocked()
	now := s.now()
	for _, c := range s.conflicts {
		if c.Resolved {
			continue
		}
		exists, known := state(copyOf(c))
		switch {
		case !known:
		case exists && !c.CopySeen:
			c.CopySeen, changed = true, true
		case !exists && c.CopySeen:
			at := now
			c.Resolved, c.Resolution, c.ResolvedAt, c.ResolvedBy = true, ResolutionKeepRemote, &at, ResolvedByCopyRemoved
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.save()
}

// pruneLocked drops conflicts resolved more than resolvedKeep ago and says
// whether it dropped any. Callers hold s.mu and save.
func (s *ConflictStore) pruneLocked() bool {
	pruned := false
	now := s.now()
	for id, c := range s.conflicts {
		if c.Resolved && c.ResolvedAt != nil && now.Sub(*c.ResolvedAt) > resolvedKeep {
			delete(s.conflicts, id)
			pruned = true
		}
	}
	return pruned
}

func copyOf(c *SyncConflict) *SyncConflict {
	cc := *c
	if c.ResolvedAt != nil {
		at := *c.ResolvedAt
		cc.ResolvedAt = &at
	}
	return &cc
}

// save writes the store (0600, atomically). Callers hold s.mu.
func (s *ConflictStore) save() error {
	list := make([]*SyncConflict, 0, len(s.conflicts))
	for _, c := range s.conflicts {
		list = append(list, c)
	}
	slices.SortFunc(list, func(a, b *SyncConflict) int { return a.DetectedAt.Compare(b.DetectedAt) })
	return fsatomic.SaveJSON(s.path, list, 0o600)
}
