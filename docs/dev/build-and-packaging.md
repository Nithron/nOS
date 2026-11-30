# Build & Packaging

## Build (dev)
```bash
# backend
make api-dev
# agent
make agent-dev
# web
make web-dev
```

## Debian packages
- Sysusers and tmpfiles are included in `nosd` package
- `postinst` chowns `/etc/nos` and `/var/lib/nos` to `nos:nos`
- `postrm` removes state only on purge

### Web reverse proxy (Caddy conf.d)

nos-web ships a snippet to `/etc/caddy/conf.d/nos.caddy` (HTTP-only). The package postinst ensures `/etc/caddy/Caddyfile` exists and imports `conf.d/*.caddy` if not already present. This avoids overwriting admin-managed Caddyfiles.

Snippet content:
```
@api path /api/* /metrics /debug/*
handle @api {
  reverse_proxy 127.0.0.1:9000
}
root * /usr/share/nos/web
try_files {path} /index.html
file_server
```

Notes:
- Enable service: `systemctl enable --now caddy`
- Optional: add `nithron.os` to your hosts file pointing at the device IP

### Deps
- Runtime tools installed by default via meta `nos`:
  - btrfs-progs, smartmontools, cryptsetup, util-linux, coreutils, findutils
- Suggested (pulled on ISO, optional in package mgr):
  - mdadm, lvm2
- Recommended:
  - nvme-cli (NVMe SMART/health)
- On first boot, a oneshot unit logs detected versions to the journal.

### Runtime dependencies
- btrfs-progs: filesystem creation and management
- smartmontools: disk health (SMART)
- cryptsetup: LUKS encryption support
- util-linux: core block tools (lsblk, mount)
- coreutils, findutils: base utilities used by scripts
- nvme-cli (Recommended): extended NVMe health/maintenance

Build `.deb` outputs under `dist/deb`:
```bash
bash packaging/build-all.sh
```

## ISO build
```bash
sudo bash packaging/iso/build.sh packaging/iso/local-debs
```

### Tests on real devices
Pools, snapshots and restores are tested on real Btrfs loop devices by the
live tests (`scripts/live-ui/run.sh`, `ONLY=storage`) and by the install test
in CI. (The `devdevice` test that only formatted a loop device, without any
nOS code, is removed.)

## System user and permissions
- `nosd` runs as `nos` system user
- Systemd unit uses hardened settings and restricts write paths to `/etc/nos` and `/var/lib/nos`
