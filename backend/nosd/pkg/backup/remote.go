package backup

import (
	"fmt"

	"github.com/google/uuid"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Replicas on a destination (pre-v1 F-10, part b): <path>/<share>/<snapshot>,
// one folder per share so two shares' snapshots of the same second can't
// collide. A replication sends incrementally from the newest snapshot of
// the share already on that destination; retention keeps that one.

var reFolderChar = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// ShareFolder is a share's folder on a destination: its subvolume's name,
// with any other character as "-", never starting with a dot.
func ShareFolder(subvolume string) string {
	name := reFolderChar.ReplaceAllString(filepath.Base(subvolume), "-")
	if name == "" || strings.HasPrefix(name, ".") {
		name = "s" + name
	}
	if len(name) > 64 {
		name = name[:64]
	}
	return name
}

// RemoteSnapshot is a snapshot on a destination, as nos-agent lists it.
type RemoteSnapshot struct {
	Share string `json:"share"`
	Name  string `json:"name"`
}

// RemoteRequest is a destination as nos-agent takes it.
type RemoteRequest struct {
	Target string `json:"target"`
	Host   string `json:"host,omitempty"`
	Port   int    `json:"port,omitempty"`
	User   string `json:"user,omitempty"`
	Key    string `json:"key,omitempty"`
	Path   string `json:"path"`
}

// ReceiveRequest brings a destination's snapshot back into a share.
type ReceiveRequest struct {
	RemoteRequest
	Job   string `json:"job"`
	Share string `json:"share"`
	Name  string `json:"name"`
	Into  string `json:"into"`
}

func remoteRequest(dest *Destination) (RemoteRequest, error) {
	switch dest.Type {
	case "ssh":
		return RemoteRequest{Target: "ssh", Host: dest.Host, Port: dest.Port, User: dest.User, Key: dest.KeyRef, Path: dest.Path}, nil
	case "local":
		return RemoteRequest{Target: "local", Path: dest.Path}, nil
	}
	return RemoteRequest{}, fmt.Errorf("%s destinations are not supported; use ssh or local", dest.Type)
}

// snapshotTime reads the time in a snapshot's name (UTC).
func snapshotTime(name string) time.Time {
	if len(name) >= 15 {
		if t, err := time.ParseInLocation("20060102-150405", name[:15], time.UTC); err == nil {
			return t
		}
	}
	return time.Time{}
}

// parentFor is the newest snapshot of snap's subvolume, older than it,
// already on dest; nil when none is.
func parentFor(all []*Snapshot, snap *Snapshot, destID string) *Snapshot {
	var best *Snapshot
	for _, s := range all {
		if s.Subvolume != snap.Subvolume || !s.CreatedAt.Before(snap.CreatedAt) || !hasDest(s, destID) {
			continue
		}
		if best == nil || s.CreatedAt.After(best.CreatedAt) {
			best = s
		}
	}
	return best
}

func hasDest(s *Snapshot, destID string) bool {
	for _, d := range s.ReplicatedTo {
		if d == destID {
			return true
		}
	}
	return false
}

// replicaParents: for each destination, the newest of snaps on it. They
// are the parents of the next incremental send, so retention keeps them.
func replicaParents(snaps []*Snapshot) map[string]bool {
	newest := map[string]*Snapshot{}
	for _, s := range snaps {
		for _, d := range s.ReplicatedTo {
			if n := newest[d]; n == nil || s.CreatedAt.After(n.CreatedAt) {
				newest[d] = s
			}
		}
	}
	keep := map[string]bool{}
	for _, s := range newest {
		keep[s.ID] = true
	}
	return keep
}

// ListRemotePoints are the snapshots on every enabled destination, newest
// first; local subvolumes are matched by their share folder.
func (r *Restorer) ListRemotePoints() ([]RestorePoint, []error) {
	subvols := map[string]string{} // share folder -> subvolume
	for _, s := range r.scheduler.ListSnapshots() {
		subvols[ShareFolder(s.Subvolume)] = s.Subvolume
	}
	var points []RestorePoint
	var errs []error
	for _, dest := range r.replicator.ListDestinations() {
		if !dest.Enabled {
			continue
		}
		list, err := r.listDestination(dest)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", dest.Name, err))
			continue
		}
		for _, rs := range list {
			points = append(points, RestorePoint{
				ID: dest.ID + ":" + rs.Share + "/" + rs.Name, Type: dest.Type, Subvolume: subvols[rs.Share],
				Timestamp: snapshotTime(rs.Name), Source: dest.Name, Path: filepath.Join(dest.Path, rs.Share, rs.Name),
				DestinationID: dest.ID, Share: rs.Share, Name: rs.Name,
			})
		}
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].Timestamp.After(points[j].Timestamp) })
	return points, errs
}

// Fetch brings a destination's snapshot back as a local snapshot of
// subvolume (a job); the restore dialog then opens it like any other.
func (r *Restorer) Fetch(destID, share, name, subvolume string) (*BackupJob, error) {
	dest, err := r.replicator.GetDestination(destID)
	if err != nil {
		return nil, err
	}
	if ShareFolder(subvolume) != share {
		return nil, fmt.Errorf("the snapshot is of the share folder %q, not of %s", share, subvolume)
	}
	job := &BackupJob{ID: uuid.New().String(), Type: "restore", State: JobStatePending, SourceType: dest.Type,
		RestoreType: "fetch", RestorePath: subvolume, DestinationID: destID, StartedAt: time.Now()}
	r.jobManager.AddJob(job)
	go func() {
		job.State = JobStateRunning
		r.jobManager.UpdateJob(job)
		err := r.fetchFrom(job, dest, share, name, subvolume)
		now := time.Now()
		job.FinishedAt = &now
		if err != nil {
			job.State, job.Error = JobStateFailed, err.Error()
			r.jobManager.AddLogEntry(job.ID, "error", err.Error())
		} else {
			snap := r.scheduler.AddSnapshot(subvolume, name, snapshotTime(name), "from "+dest.Name)
			job.State, job.Progress, job.SnapshotID = JobStateSucceeded, 100, snap.ID
			r.jobManager.AddLogEntry(job.ID, "info", "Received "+name+" as a local snapshot")
		}
		r.jobManager.UpdateJob(job)
	}()
	return job, nil
}

func (r *Restorer) receive(job *BackupJob, req ReceiveRequest) error {
	if err := r.agentClient.Receive(req); err != nil {
		return err
	}
	return r.followReceive(job)
}

// followReceive follows a receive unit until it ends.
func (r *Restorer) followReceive(job *BackupJob) error {
	seen := 0
	start := time.Now()
	for {
		st, err := r.agentClient.SendStatus(job.ID)
		if err == nil {
			for _, line := range st.Log[min(seen, len(st.Log)):] {
				r.jobManager.AddLogEntry(job.ID, "info", line)
			}
			seen = len(st.Log)
			switch st.State {
			case "succeeded":
				return nil
			case "failed":
				return fmt.Errorf("btrfs receive exited with status %d; see the job log", st.ExitStatus)
			case "none":
				if time.Since(start) > time.Minute {
					return fmt.Errorf("the restore did not start")
				}
			}
		}
		time.Sleep(r.poll)
	}
}

// DestinationSnapshots lists one destination's snapshots (the web asks each
// destination on its own, so a slow one holds nothing else back).
func (r *Restorer) DestinationSnapshots(destID string) (*Destination, []RemoteSnapshot, error) {
	dest, err := r.replicator.GetDestination(destID)
	if err != nil {
		return nil, nil, err
	}
	list, err := r.listDestination(dest)
	return dest, list, err
}

// listDestination: SSH and local disks are listed by name, rclone by stream.
func (r *Restorer) listDestination(dest *Destination) ([]RemoteSnapshot, error) {
	if dest.Type == "rclone" {
		list, _, err := r.rcloneSnapshots(dest)
		return list, err
	}
	req, err := remoteRequest(dest)
	if err != nil {
		return nil, err
	}
	return r.agentClient.ListRemote(req)
}

// SnapshotTime reads the time in a snapshot's name (UTC).
func SnapshotTime(name string) time.Time { return snapshotTime(name) }

// fetchFrom receives a destination's snapshot: by name over SSH or from a
// local disk, through its chain of streams from rclone.
func (r *Restorer) fetchFrom(job *BackupJob, dest *Destination, share, name, subvolume string) error {
	if dest.Type == "rclone" {
		_, streams, err := r.rcloneSnapshots(dest)
		if err != nil {
			return err
		}
		files, err := streamChain(streams, share, name)
		if err != nil {
			return err
		}
		r.jobManager.AddLogEntry(job.ID, "info", fmt.Sprintf("Receiving %d stream(s)", len(files)))
		if err := r.agentClient.RcloneReceive(RcloneReceiveRequest{Job: job.ID, Remote: dest.RemoteName, Share: share, Files: files, Into: subvolume}); err != nil {
			return err
		}
		return r.followReceive(job)
	}
	req, err := remoteRequest(dest)
	if err != nil {
		return err
	}
	return r.receive(job, ReceiveRequest{RemoteRequest: req, Job: job.ID, Share: share, Name: name, Into: subvolume})
}
