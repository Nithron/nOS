# Backup & Replication Guide

## Overview

nOS provides comprehensive backup and replication capabilities using Btrfs snapshots. The system supports scheduled snapshots with retention policies, replication to other nOS or Linux systems over SSH or to cloud storage through rclone, and restores of single files or a whole share.

## Key Features

- **Instant Snapshots**: Near-instantaneous Btrfs snapshots with minimal storage overhead
- **GFS Retention**: Grandfather-Father-Son retention policies for efficient long-term storage
- **Remote Replication**: over SSH, or to S3, Backblaze B2, SFTP and WebDAV through rclone, encrypted (see [Cloud destinations](#cloud-destinations))
- **Restore**: single files into a new folder, or a whole share rolled back, from a local snapshot or one brought back from a destination
- **Scheduled Backups**: Cron-based scheduling with pre/post hooks
- **Job Management**: Track and monitor backup operations

## Snapshot Management

### Creating Manual Snapshots

Snapshots can be created manually through the web UI or API:

```bash
# Via API
curl -X POST https://localhost/api/v1/backup/snapshots/create \
  -H "Content-Type: application/json" \
  -d '{
    "subvolumes": ["/srv/shares/Documents"],
    "tag": "before-upgrade"
  }'
```

### Snapshot Storage

A snapshot can be of a share whose folder is a Btrfs subvolume, as shares
made by nOS on a Btrfs pool are (`GET /api/v1/backup/targets` lists them,
by name and path; the snapshot and schedule dialogs offer them). Each
snapshot is a read-only subvolume in the share's own `.snapshots` folder,
named for its time (UTC) and tag:

```
/srv/shares/Documents/.snapshots/
├── 20261203-120000-manual
├── 20261203-180000-before-upgrade
└── 20261204-093000-pre-restore
```

A restore takes a `pre-restore` snapshot of the share first.

### Snapshot Properties

- **Read-only**: All snapshots are created as read-only to prevent accidental modification
- **Incremental**: Only changed blocks are stored, minimizing storage usage
- **Atomic**: Snapshots are atomic and consistent at the filesystem level

## Backup Schedules

### Creating a Schedule

Schedules define when and what to backup:

1. Navigate to **Backup → Schedules** in the web UI
2. Click **Create Schedule**
3. Configure:
   - **Name**: Descriptive name for the schedule
   - **Shares**: which shares to snapshot (those that are Btrfs subvolumes)
   - **Frequency**: Hourly, daily, weekly, monthly, or custom cron
   - **Retention**: How many snapshots to keep

### Frequency Options

| Type | Configuration | Example |
|------|--------------|---------|
| Hourly | Minute of hour | Every hour at :30 |
| Daily | Time of day | Daily at 02:00 |
| Weekly | Day and time | Sundays at 03:00 |
| Monthly | Day of month and time | 1st of month at 04:00 |
| Cron | Cron expression | `0 */6 * * *` (every 6 hours) |

### GFS Retention Policy

The Grandfather-Father-Son retention policy optimizes storage by keeping:

- **Daily snapshots**: Recent backups for quick recovery
- **Weekly snapshots**: One per week for medium-term retention
- **Monthly snapshots**: One per month for longer-term
- **Yearly snapshots**: One per year for compliance/archival

Example retention policy:
- Minimum to keep: 3
- Daily: 7 (last week)
- Weekly: 4 (last month)
- Monthly: 6 (last 6 months)
- Yearly: 2 (last 2 years)

### Pre/Post Hooks

Hooks allow running commands before/after snapshots:

**Pre-hooks** (run before snapshot):
- Stop databases for consistency
- Flush application caches
- Create application-level backups

**Post-hooks** (run after snapshot):
- Restart services
- Send notifications
- Trigger replication

## Replication

### SSH Replication

Replicate snapshots to remote servers via SSH:

1. **Add Destination**:
   ```json
   {
     "name": "Remote Backup Server",
     "type": "ssh",
     "host": "backup.example.com",
     "port": 22,
     "user": "backup",
     "path": "/backups/nos",
     "bandwidth_limit": 10000
   }
   ```

2. **Store SSH Key**:
   ```bash
   curl -X POST https://localhost/api/v1/backup/destinations/{id}/key \
     -H "Content-Type: application/json" \
     -d '{"key": "-----BEGIN RSA PRIVATE KEY-----\n..."}'
   ```

3. **Test Connection**:
   ```bash
   curl -X POST https://localhost/api/v1/backup/destinations/{id}/test
   ```

4. **Start Replication**:
   ```bash
   curl -X POST https://localhost/api/v1/backup/replicate \
     -H "Content-Type: application/json" \
     -d '{
       "destination_id": "dest-123",
       "snapshot_id": "snap-456",
       "base_snapshot_id": "snap-455"
     }'
   ```

### Cloud destinations

nOS also sends snapshots to S3 or compatible storage (Amazon S3, Cloudflare
R2, MinIO, Wasabi), Backblaze B2, SFTP and WebDAV, through rclone. There the
copies are encrypted files, so the destination needs no Btrfs:

- nos-agent keeps the service's settings and secrets and the encryption keys
  in `/etc/nos/backup/`, readable by root only. nosd keeps none of them.
- When the destination is added, nOS tests the connection and shows the
  **recovery text** once. Nothing is sent there until you confirm it is
  saved. How to read the copies with it is in
  [Reading cloud copies without nOS](backup/cloud-recovery.md).
- Each snapshot is one file: only what changed since the newest one there,
  and a whole one at least every tenth time. A snapshot is brought back the
  same way as from an SSH destination, under **Backup > Off-site copies**.
- For SFTP, nOS reads the server's host key when the destination is added
  and checks it on every connection after that, as for SSH destinations. If
  the server's key changes on purpose, remove the destination and add it
  again.
- nOS does not remove files there; the service's own lifecycle rules can.

### Incremental Replication

Incremental sends transfer only changed blocks:

- **Initial**: Full snapshot transfer
- **Subsequent**: Only differences from parent snapshot
- **Benefits**: Reduced bandwidth and faster transfers

## Restore Operations

### Restore Types

#### Full Subvolume Restore

Replaces entire subvolume with snapshot:

- **Use when**: System corruption, major rollback needed
- **Downtime**: Requires stopping affected services
- **Process**:
  1. Safety snapshot created
  2. Services stopped
  3. Subvolume replaced atomically
  4. Services restarted

#### Restoring single files (not available yet)

Restoring chosen files from a snapshot is planned for nOS 1.0. Until then,
a local snapshot is a read-only folder in the subvolume's `.snapshots`:
copy files back from it by hand (`cp -a`).

### Creating a Restore Plan

Before executing a restore, create a plan to review:

```bash
curl -X POST https://localhost/api/v1/backup/restore/plan \
  -H "Content-Type: application/json" \
  -d '{
    "source_type": "local",
    "source_id": "snap-123",
    "restore_type": "full",
    "target_path": "/srv/pool/main/data"
  }'
```

The plan shows:
- Actions to be performed
- Services that will be stopped
- Estimated time
- Required permissions

### Restore from Remote

Restore from SSH destination:

```bash
curl -X POST https://localhost/api/v1/backup/restore/apply \
  -H "Content-Type: application/json" \
  -d '{
    "source_type": "ssh",
    "source_id": "destination-id:snapshot-name",
    "restore_type": "full",
    "target_path": "/"
  }'
```

## Job Management

### Job States

| State | Description |
|-------|------------|
| pending | Job queued but not started |
| running | Job actively executing |
| succeeded | Job completed successfully |
| failed | Job failed with error |
| canceled | Job canceled by user |

### Monitoring Jobs

View running and recent jobs:

```bash
# List recent jobs
curl https://localhost/api/v1/backup/jobs?limit=10

# Get specific job
curl https://localhost/api/v1/backup/jobs/{job-id}

# Cancel running job
curl -X POST https://localhost/api/v1/backup/jobs/{job-id}/cancel
```

### Job Progress

Jobs report progress for long-running operations:
- **Progress**: Percentage complete (0-100)
- **Bytes transferred**: For replication jobs
- **Log entries**: Detailed operation logs
- **ETA**: Estimated time remaining

## Best Practices

### Backup Strategy

1. **System Subvolumes** (`@`, `@var`):
   - Daily snapshots
   - Keep 7 days, 4 weeks, 6 months

2. **User Data** (`@home`):
   - Hourly during business hours
   - Daily after hours
   - Keep 24 hourly, 30 daily, 12 monthly

3. **Application Data** (`/srv/apps`):
   - Before and after updates
   - Daily with app-specific hooks
   - Coordinate with app maintenance windows

### Testing Restores

Regularly test restore procedures:

1. **Monthly**: restore a test subvolume from a snapshot
2. **Quarterly**: Full subvolume restore to test system
3. **Annually**: Complete disaster recovery drill

### Security

- **Encryption**: Use SSH for remote transfers
- **Key Management**: Store SSH keys securely
- **Access Control**: Limit restore permissions to admins
- **Audit**: Log all backup/restore operations

### Monitoring

Set up alerts for:
- Failed backup jobs
- Missed scheduled backups
- Low disk space for snapshots
- Replication lag
- Retention policy violations

## Troubleshooting

### Snapshot Creation Fails

**Error: "No space left on device"**
- Check available space: `btrfs filesystem df /`
- Clean old snapshots: Review retention policies
- Balance filesystem: `btrfs balance start -dusage=50 /`

**Error: "Read-only filesystem"**
- Check filesystem errors: `btrfs check /dev/sdX`
- Review system logs: `journalctl -xe`

### Replication Issues

**SSH Connection Failed**
- Verify SSH key permissions (600)
- Test manual SSH connection
- Check firewall rules
- Verify remote path exists

**Slow Transfer Speed**
- Check bandwidth limits
- Monitor network usage
- Consider incremental sends
- Optimize compression settings

### Restore Problems

**Service Won't Start After Restore**
- Check service logs
- Verify file permissions
- Ensure all subvolumes mounted
- Review configuration files

**Restore Takes Too Long**
- For a few files, copy them back from the snapshot folder (`.snapshots`) by hand
- Schedule during maintenance window
- Consider partial restore
- Optimize network for remote restores

## Advanced Topics

### Custom Retention Scripts

Create custom retention policies:

```python
#!/usr/bin/env python3
# Custom retention: Keep snapshots from specific dates

import json
import subprocess
from datetime import datetime, timedelta

def should_keep(snapshot_date):
    # Keep first of month
    if snapshot_date.day == 1:
        return True
    # Keep if Friday
    if snapshot_date.weekday() == 4:
        return True
    # Keep if less than 7 days old
    if (datetime.now() - snapshot_date).days < 7:
        return True
    return False

# Apply custom retention logic
snapshots = json.loads(subprocess.check_output(['nosd', 'snapshots', 'list']))
for snap in snapshots:
    if not should_keep(datetime.fromisoformat(snap['created_at'])):
        subprocess.run(['nosd', 'snapshot', 'delete', snap['id']])
```

### Btrfs Send Stream Format

Understanding the send stream for custom tools:

```bash
# Create send stream
btrfs send @snapshots/@/20240101-120000 > snapshot.send

# Examine stream
btrfs receive --dump < snapshot.send

# Stream to remote with compression
btrfs send @snapshots/@/20240101-120000 | \
  zstd -T0 | \
  ssh backup@remote "zstd -d | btrfs receive /backups"
```

### Snapshot Diff

Compare snapshots to see changes:

```bash
# Find changed files
btrfs send -p @snapshots/@/20240101-120000 @snapshots/@/20240102-120000 | \
  btrfs receive --dump | grep ^update_extent

# Get actual diff
diff -r @snapshots/@/20240101-120000 @snapshots/@/20240102-120000
```

## API Reference

See the [API Documentation](api/backup.yaml) for complete endpoint reference.

## See Also

- [Storage Pools](storage/pools.md)
- [Disaster Recovery](admin/recovery.md)
- [System Updates](updates.md)
