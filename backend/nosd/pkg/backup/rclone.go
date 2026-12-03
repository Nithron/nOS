package backup

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// rclone destinations (pre-v1 F-10, part c). nos-agent keeps the backend's
// settings and secrets and the crypt keys, root-only; nosd keeps the
// destination's backend, path and the remote's name. Each snapshot is a
// btrfs send stream there, whole or an increment; at least every tenth is
// whole, so a restore never needs a long chain.

const maxIncrements = 9

var reRcloneBackend = regexp.MustCompile(`^(s3|b2|sftp|webdav)$`)

// RcloneStream is one stream on an rclone destination.
type RcloneStream struct {
	Share  string `json:"share"`
	Name   string `json:"name"`
	File   string `json:"file"`
	Parent string `json:"parent,omitempty"` // empty: a whole stream
}

// RcloneSendRequest sends a snapshot to an rclone destination.
type RcloneSendRequest struct {
	Job      string `json:"job"`
	Remote   string `json:"remote"`
	Snapshot string `json:"snapshot"`
	Parent   string `json:"parent,omitempty"`
	Share    string `json:"share"`
}

// RcloneReceiveRequest brings a snapshot back through its streams.
type RcloneReceiveRequest struct {
	Job    string   `json:"job"`
	Remote string   `json:"remote"`
	Share  string   `json:"share"`
	Files  []string `json:"files"`
	Into   string   `json:"into"`
}

func rcloneRemoteName(destID string) string {
	id := strings.ToLower(strings.ReplaceAll(destID, "-", ""))
	if len(id) > 12 {
		id = id[:12]
	}
	return "nos-" + id
}

// chainLength is how many increments lead from snap to a whole stream on
// dest (0 when snap's own stream there is whole).
func chainLength(all []*Snapshot, snap *Snapshot, destID string) int {
	byName := map[string]*Snapshot{}
	for _, s := range all {
		if s.Subvolume == snap.Subvolume {
			byName[s.AgentID] = s
		}
	}
	n, cur := 0, snap
	for cur != nil && n <= maxIncrements+1 {
		parent, ok := cur.StreamParents[destID]
		if !ok || parent == "" {
			return n
		}
		n++
		cur = byName[parent]
	}
	return n
}

// streamChain is the files to receive for name, the whole stream first.
func streamChain(streams []RcloneStream, share, name string) ([]string, error) {
	byName := map[string]RcloneStream{}
	for _, s := range streams {
		if s.Share != share {
			continue
		}
		// A whole stream wins over an increment of the same snapshot.
		if old, ok := byName[s.Name]; !ok || (old.Parent != "" && s.Parent == "") {
			byName[s.Name] = s
		}
	}
	var chain []string
	for cur := name; ; {
		s, ok := byName[cur]
		if !ok {
			return nil, fmt.Errorf("the stream of %s is not on the destination", cur)
		}
		chain = append([]string{s.File}, chain...)
		if s.Parent == "" {
			return chain, nil
		}
		if len(chain) > 64 {
			return nil, fmt.Errorf("the chain of %s is too long", name)
		}
		cur = s.Parent
	}
}

// sendRclone sends snap to an rclone destination as a stream: an increment
// from parent unless the chain there is long, then a whole one.
func (r *Replicator) sendRclone(job *BackupJob, dest *Destination, snap *Snapshot, parent string) error {
	if parent != "" && r.snapshots != nil {
		if base := snapshotByPath(r.snapshots(), parent); base != nil && chainLength(r.snapshots(), base, dest.ID) >= maxIncrements {
			parent = ""
			job.Incremental, job.BaseSnapshot = false, ""
			job.WholeReason = "a whole copy is sent at least every ten"
		}
	}
	req := RcloneSendRequest{Job: job.ID, Remote: dest.RemoteName, Snapshot: snap.Path, Parent: parent, Share: ShareFolder(snap.Subvolume)}
	if err := r.agent.RcloneSend(req); err != nil {
		return err
	}
	if err := r.follow(job); err != nil {
		return err
	}
	if r.markedStream != nil {
		p := ""
		if parent != "" {
			p = filepath.Base(parent)
		}
		r.markedStream(snap.ID, dest.ID, p)
	}
	return nil
}

func snapshotByPath(all []*Snapshot, path string) *Snapshot {
	for _, s := range all {
		if s.Path == path {
			return s
		}
	}
	return nil
}

// SetStreamMarker gives the replicator what records an rclone stream.
func (r *Replicator) SetStreamMarker(f func(snapID, destID, parent string)) { r.markedStream = f }

// rcloneSnapshots lists an rclone destination's snapshots (one per name).
func (r *Restorer) rcloneSnapshots(dest *Destination) ([]RemoteSnapshot, []RcloneStream, error) {
	streams, err := r.agentClient.RcloneList(dest.RemoteName)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	var out []RemoteSnapshot
	for _, s := range streams {
		if k := s.Share + "/" + s.Name; !seen[k] {
			seen[k] = true
			out = append(out, RemoteSnapshot{Share: s.Share, Name: s.Name})
		}
	}
	return out, streams, nil
}
