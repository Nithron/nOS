package server

import (
	"context"
	"net/url"
	"time"

	"nos/backend/nosd/pkg/backup"
)

// backupAgent runs the backup module's privileged steps through nos-agent:
// snapshots in a subvolume's .snapshots folder (/v1/snapshot/*) and btrfs
// send to another system (/v1/backup/*). Snapshots are always Btrfs: a
// folder that isn't a subvolume is refused rather than copied with tar.
type backupAgent struct{ agent AgentClient }

// agentTimeout bounds one agent call (sending runs in its own unit).
const agentTimeout = 10 * time.Minute

func (b backupAgent) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), agentTimeout)
}

func (b backupAgent) CreateSnapshot(subvolume, tag string) (backup.SnapshotInfo, error) {
	ctx, cancel := b.ctx()
	defer cancel()
	if tag == "" {
		tag = "backup"
	}
	var resp struct {
		ID       string `json:"id"`
		Location string `json:"location"`
	}
	if err := b.agent.PostJSON(ctx, "/v1/snapshot/create", map[string]any{"path": subvolume, "mode": "btrfs", "reason": tag}, &resp); err != nil {
		return backup.SnapshotInfo{}, err
	}
	return backup.SnapshotInfo{ID: resp.ID, Path: resp.Location, Subvolume: subvolume, CreatedAt: time.Now().UTC()}, nil
}

func (b backupAgent) DeleteSnapshot(snap *backup.Snapshot) error {
	ctx, cancel := b.ctx()
	defer cancel()
	return b.agent.PostJSON(ctx, "/v1/snapshot/delete", map[string]any{"path": snap.Subvolume, "snapshot_id": snap.AgentID, "type": "btrfs"}, nil)
}

func (b backupAgent) RollbackSnapshot(snap *backup.Snapshot, stopServices []string) (string, error) {
	ctx, cancel := b.ctx()
	defer cancel()
	var out struct {
		PreRollback string `json:"pre_rollback"`
	}
	err := b.agent.PostJSON(ctx, "/v1/snapshot/rollback", map[string]any{
		"path": snap.Subvolume, "snapshot_id": snap.AgentID, "type": "btrfs", "stop_services": stopServices,
	}, &out)
	return out.PreRollback, err
}

func (b backupAgent) NestedSubvolumes(path string) ([]string, error) {
	ctx, cancel := b.ctx()
	defer cancel()
	var out struct {
		Nested []string `json:"nested"`
	}
	err := b.agent.GetJSON(ctx, "/v1/snapshot/nested?path="+url.QueryEscape(path), &out)
	return out.Nested, err
}

func (b backupAgent) Send(req backup.SendRequest) error {
	ctx, cancel := b.ctx()
	defer cancel()
	return b.agent.PostJSON(ctx, "/v1/backup/send", req, nil)
}

func (b backupAgent) SendStatus(job string) (backup.SendStatus, error) {
	ctx, cancel := b.ctx()
	defer cancel()
	var st backup.SendStatus
	err := b.agent.GetJSON(ctx, "/v1/backup/status?job="+url.QueryEscape(job), &st)
	return st, err
}

func (b backupAgent) ListRemote(dest backup.RemoteRequest) ([]backup.RemoteSnapshot, error) {
	ctx, cancel := b.ctx()
	defer cancel()
	var out struct {
		Snapshots []backup.RemoteSnapshot `json:"snapshots"`
	}
	err := b.agent.PostJSON(ctx, "/v1/backup/remote/list", dest, &out)
	return out.Snapshots, err
}

func (b backupAgent) Receive(req backup.ReceiveRequest) error {
	ctx, cancel := b.ctx()
	defer cancel()
	return b.agent.PostJSON(ctx, "/v1/backup/receive", req, nil)
}

func (b backupAgent) RcloneSetup(dest *backup.Destination) (string, error) {
	ctx, cancel := b.ctx()
	defer cancel()
	var out struct {
		Recovery string `json:"recovery"`
	}
	err := b.agent.PostJSON(ctx, "/v1/backup/rclone/remote", map[string]any{
		"name": dest.RemoteName, "label": dest.Name, "backend": dest.Backend, "params": dest.Params, "path": dest.RemotePath,
	}, &out)
	return out.Recovery, err
}

func (b backupAgent) RcloneSend(req backup.RcloneSendRequest) error {
	ctx, cancel := b.ctx()
	defer cancel()
	return b.agent.PostJSON(ctx, "/v1/backup/rclone/send", req, nil)
}

func (b backupAgent) RcloneList(remote string) ([]backup.RcloneStream, error) {
	ctx, cancel := b.ctx()
	defer cancel()
	var out struct {
		Streams []backup.RcloneStream `json:"streams"`
	}
	err := b.agent.GetJSON(ctx, "/v1/backup/rclone/list?remote="+url.QueryEscape(remote), &out)
	return out.Streams, err
}

func (b backupAgent) RcloneReceive(req backup.RcloneReceiveRequest) error {
	ctx, cancel := b.ctx()
	defer cancel()
	return b.agent.PostJSON(ctx, "/v1/backup/rclone/receive", req, nil)
}

func (b backupAgent) RcloneDelete(remote string) error {
	ctx, cancel := b.ctx()
	defer cancel()
	return b.agent.PostJSON(ctx, "/v1/backup/rclone/remote", map[string]any{"name": remote, "delete": true}, nil)
}
