package db

import (
	"database/sql"
	"fmt"
	"time"
)

// What the engine did about a conflict (Conflict.Kind).
const (
	// ConflictBothKept: this computer's version was moved to CopyPath and
	// the server's put in its place; both sync.
	ConflictBothKept = "both_kept"
	// ConflictNotResolved: this computer's version couldn't be moved aside,
	// so the server's wasn't downloaded over it.
	ConflictNotResolved = "not_resolved"
	// ConflictKeptLocal: this computer's version went to the server (the
	// keep_local policy).
	ConflictKeptLocal = "kept_local"
	// ConflictKeptRemote: the server's version replaced this computer's (the
	// keep_remote policy).
	ConflictKeptRemote = "kept_remote"
	// ConflictCaseClash: the server has a file whose name differs from one
	// here only in case, which this file system can't hold; it stays on the
	// server.
	ConflictCaseClash = "case_clash"
)

// Conflict represents a sync conflict.
type Conflict struct {
	ID            int64
	ShareID       string
	Path          string
	Kind          string // ConflictBothKept, ... ("" for one recorded before)
	CopyPath      string // the conflict copy, for ConflictBothKept
	LocalHash     string
	RemoteHash    string
	LocalModTime  time.Time
	RemoteModTime time.Time
	Resolution    string
	ResolvedAt    time.Time
	CreatedAt     time.Time
}

// addConflictColumns adds kind and copy_path (pre-v1 #79) to a conflicts
// table made before.
func (d *Database) addConflictColumns() error {
	have, err := d.columns("conflicts")
	if err != nil {
		return err
	}
	for _, col := range []string{"kind", "copy_path"} {
		if !have[col] {
			if _, err := d.db.Exec(`ALTER TABLE conflicts ADD COLUMN ` + col + ` TEXT NOT NULL DEFAULT ''`); err != nil {
				return fmt.Errorf("add %s to the conflicts: %w", col, err)
			}
		}
	}
	return nil
}

// columns lists a table's columns.
func (d *Database) columns(table string) (map[string]bool, error) {
	rows, err := d.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		have[name] = true
	}
	return have, rows.Err()
}

// AddConflict records a sync conflict. A path has one open conflict: a new
// one replaces it (the latest is what the user needs to see).
func (d *Database) AddConflict(c *Conflict) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(`UPDATE conflicts SET kind = ?, copy_path = ?, local_hash = ?, remote_hash = ?,
		local_mod_time = ?, remote_mod_time = ?, created_at = CURRENT_TIMESTAMP
		WHERE share_id = ? AND path = ? AND resolution IS NULL`,
		c.Kind, c.CopyPath, c.LocalHash, c.RemoteHash, c.LocalModTime, c.RemoteModTime, c.ShareID, c.Path)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := tx.Exec(`INSERT INTO conflicts (share_id, path, kind, copy_path, local_hash, remote_hash, local_mod_time, remote_mod_time)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			c.ShareID, c.Path, c.Kind, c.CopyPath, c.LocalHash, c.RemoteHash, c.LocalModTime, c.RemoteModTime); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// OpenConflicts lists the unresolved conflicts of every share, newest first.
func (d *Database) OpenConflicts() ([]Conflict, error) {
	return d.queryConflicts(`resolution IS NULL`)
}

// ListConflicts lists a share's unresolved conflicts, newest first.
func (d *Database) ListConflicts(shareID string) ([]Conflict, error) {
	return d.queryConflicts(`resolution IS NULL AND share_id = ?`, shareID)
}

func (d *Database) queryConflicts(where string, args ...any) ([]Conflict, error) {
	rows, err := d.db.Query(`SELECT id, share_id, path, kind, copy_path, local_hash, remote_hash, local_mod_time,
		remote_mod_time, resolution, resolved_at, created_at
		FROM conflicts WHERE `+where+` ORDER BY created_at DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var conflicts []Conflict
	for rows.Next() {
		var c Conflict
		var localHash, remoteHash, resolution sql.NullString
		var localMod, remoteMod, resolvedAt sql.NullTime
		if err := rows.Scan(&c.ID, &c.ShareID, &c.Path, &c.Kind, &c.CopyPath, &localHash, &remoteHash,
			&localMod, &remoteMod, &resolution, &resolvedAt, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.LocalHash, c.RemoteHash, c.Resolution = localHash.String, remoteHash.String, resolution.String
		c.LocalModTime, c.RemoteModTime, c.ResolvedAt = localMod.Time, remoteMod.Time, resolvedAt.Time
		conflicts = append(conflicts, c)
	}
	return conflicts, rows.Err()
}

// ResolveConflict marks a conflict as resolved.
func (d *Database) ResolveConflict(id int64, resolution string) error {
	_, err := d.db.Exec(`UPDATE conflicts SET resolution = ?, resolved_at = CURRENT_TIMESTAMP WHERE id = ?`, resolution, id)
	return err
}

// AllFailedOperations lists the operations of every share that failed after
// their retries, by share and path.
func (d *Database) AllFailedOperations() ([]QueueOperation, error) {
	rows, err := d.db.Query(`SELECT id, share_id, path, operation, priority, retry_count, last_error, created_at
		FROM sync_queue WHERE failed = 1 ORDER BY share_id, path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []QueueOperation
	for rows.Next() {
		var op QueueOperation
		var lastError sql.NullString
		if err := rows.Scan(&op.ID, &op.ShareID, &op.Path, &op.Operation, &op.Priority, &op.RetryCount, &lastError, &op.CreatedAt); err != nil {
			return nil, err
		}
		op.LastError = lastError.String
		out = append(out, op)
	}
	return out, rows.Err()
}

// RetryFailed makes a failed operation due now, its retries back to zero.
func (d *Database) RetryFailed(id int64) error {
	_, err := d.db.Exec(`UPDATE sync_queue SET failed = 0, retry_count = 0, claim = 0,
		scheduled_at = CURRENT_TIMESTAMP WHERE id = ? AND failed = 1`, id)
	return err
}

// RetryAllFailed makes every failed operation due now; it returns how many.
func (d *Database) RetryAllFailed() (int64, error) {
	res, err := d.db.Exec(`UPDATE sync_queue SET failed = 0, retry_count = 0, claim = 0,
		scheduled_at = CURRENT_TIMESTAMP WHERE failed = 1`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
