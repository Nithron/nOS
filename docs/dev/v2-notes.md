# nOS v2: notes

Ideas and decisions moved past v1. Nothing here is planned in detail yet;
each item says where it came from. The v1 work is in
[pre-v1-plan.md](pre-v1-plan.md).

## End-to-end encrypted sync shares (F-1)

From Thiago's answers to the F-1 design review, 2026-12-04
([f1-e2e-encryption.md](f1-e2e-encryption.md), D-20).

- **Recovery by an administrator (key escrow), for a possible enterprise
  edition.** In v1 a share's recovery key is the only way back: lose every
  device and that key, and the files are gone. An enterprise edition could
  let an organisation recover them. That means the organisation (not nOS's
  server on its own) holds a key that can open the shares, which has to be
  stated as plainly as v1's promise that nobody can. Open questions: who
  holds the escrow key (an offline key, a hardware key, several people
  together), how a recovery is logged, and whether it is chosen per share or
  for the whole server.
- **Converting an existing share to an encrypted one.** v1 encrypts only new,
  empty shares. A conversion would have a device read every file, encrypt
  and upload it, and nOS swap the share once it is done. To settle: the old
  plain copies in snapshots and backups (delete them, or say clearly that
  they stay), what happens to SMB, NFS and apps using the share meanwhile,
  and a conversion that stops halfway. Turning encryption off again belongs
  to the same work.
- **Review what the server still sees.** v1 states it: file sizes, the
  number of files and folders, when files change, equal names, and that a
  server can serve an older version of a file. For v2, look again at:
  - a signed per-share manifest, so a device notices an older version;
  - padding sizes (a cost in space and bandwidth to weigh);
  - hiding the folder structure, against what it costs deltas and per-file
    sync.
