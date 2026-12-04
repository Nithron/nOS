# Reading cloud copies without nOS

A cloud destination (S3 or compatible, Backblaze B2, SFTP, WebDAV) holds
encrypted files, not Btrfs snapshots. nOS makes the encryption keys when the
destination is added and shows them once, as the **recovery text**. With that
text and [rclone](https://rclone.org), the copies can be read on any computer,
for example after the NAS is lost.

## What is on the destination

Under the bucket and folder you chose, one folder per share, and in it one
file per snapshot, all encrypted by rclone's `crypt` (names too):

- `<snapshot>.full.btrfs`: a whole snapshot, as `btrfs send` wrote it.
- `<snapshot>.from-<parent>.btrfs`: only what changed since `<parent>`.

At least every tenth file is whole, so bringing a snapshot back never needs
more than ten files.

## Steps

1. Install rclone, and on Linux btrfs-progs. To get the snapshot back as a
   folder you need a Btrfs file system to receive it into.
2. Save the config part of the recovery text (from `[nos-recovery-base]` to
   the end) as `recovery.conf`.
3. Add the service's secret to the `[nos-recovery-base]` section, the one nOS
   leaves out: `secret_access_key` for S3, `key` for B2, and for SFTP or
   WebDAV `pass`, written as `rclone obscure` prints it.
4. List what is there, with the names decrypted:

   ```bash
   rclone --config recovery.conf lsf -R nos-recovery:
   ```

5. Receive a snapshot: its newest whole file first, then each increment up to
   the one you want, in order. For example:

   ```bash
   mkdir -p /mnt/btrfs/restore
   for f in 20261201-180000-daily.full.btrfs \
            20261202-180000-daily.from-20261201-180000-daily.btrfs; do
     rclone --config recovery.conf cat "nos-recovery:family/$f" | sudo btrfs receive /mnt/btrfs/restore
   done
   ```

   Each file becomes a read-only folder in `/mnt/btrfs/restore`; the last one
   is the snapshot you wanted. The others can be deleted with
   `btrfs subvolume delete`.

## If the recovery text is lost

nOS keeps the keys on the NAS, readable by root only, and does not show them
again. While the NAS works, remove the destination and add it again: nOS makes
new keys and shows the new recovery text, and the next copy there is whole.
The files made with the old keys can then only be deleted.
