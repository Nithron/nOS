# Moving settings to a new install

**Settings → Export and import** (administrators only).

## Export

**Export the settings** saves a file (`nos-settings-<date>.json`) with:

- **Users:** names and roles.
- **Groups**, with their members.
- **Shares:** description, SMB and NFS, who may read and change, the apps
  that may read, sync on or off, the quota.
- **Schedules:** SMART checks, scrubs, TRIM.
- **System:** the host name, the time zone and the time servers.
- **Settings:** the policy and the appearance.
- **Apps:** the installed apps and their settings.

It never holds passwords, two-factor keys, API tokens, sync device tokens or
app secrets. Network interfaces, the firewall, HTTPS certificates and
WireGuard are left out: they belong to the old machine. Pools and the data
in them aren't in it either; move those by moving the disks (**Storage →
Import a pool**) or with a backup.

## Import

On the new install, after setup, choose the file. The page first shows what
importing it would do; nothing changes until you press **Import these
settings**. Things are added in order (users, groups, shares, schedules,
system, policy, appearance, apps). Each goes through the same checks as when
it's set by hand, and each is in the audit log.

- **A user** who doesn't exist yet is made with a new password, shown once
  on the page: copy it, give it to them, and have them change it. A user who
  is already there is left as they are.
- **A group or share** that exists is updated to the file's settings.
- **An app** that isn't installed is installed, with new secrets.

Anything that can't be taken over is marked **Failed**, with the reason; the
rest is imported. The API is `GET /api/v1/system/export` and
`POST /api/v1/system/import` (`?dry_run=1` for the preview).
