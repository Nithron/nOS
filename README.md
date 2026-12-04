<!-- The pictures are built by assets/readme/build.mjs from assets/readme/readme-data.json: edit those, run `node assets/readme/build.mjs`, and look at both themes. -->
<p><picture><source media="(max-width: 600px) and (prefers-color-scheme: dark)" srcset="assets/readme/hero-narrow-dark.svg"><source media="(max-width: 600px)" srcset="assets/readme/hero-narrow-light.svg"><source media="(prefers-color-scheme: dark)" srcset="assets/readme/hero-dark.svg"><img src="assets/readme/hero-light.svg" alt="A terminal window. nOS. A NAS operating system you can read. Base: Debian 13, Btrfs. Beside it, an example from the nOS page: an update installing, with a snapshot kept first." width="100%"></picture></p>

<p align="center"><a href="https://nithron.com/labs/nithronos/">nithron.com/labs/nithronos</a> · <a href="docs/">Docs</a> · <a href="https://github.com/Nithron/nOS/releases">Releases</a></p>

nOS is a Linux-based operating system for NAS and homelab machines, built on Debian 13 and Btrfs. Pools, snapshots, shares, file sync, backups and apps are run from a web interface served on your local network.

**Pre-alpha.** It is working toward 1.0 and is not ready for data you can't lose.

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-status-dark.svg"><img src="assets/readme/h-status-light.svg" alt="status" width="100%"></picture></p>

<p><picture><source media="(max-width: 600px) and (prefers-color-scheme: dark)" srcset="assets/readme/plate-status-narrow-dark.svg"><source media="(max-width: 600px)" srcset="assets/readme/plate-status-narrow-light.svg"><source media="(prefers-color-scheme: dark)" srcset="assets/readme/plate-status-dark.svg"><img src="assets/readme/plate-status-light.svg" alt="Version: v0.9.5-pre-alpha, tagged on 2 Sep 2025. State: pre-alpha, working toward 1.0. Licence: Nithron Community License v1.0, source-available." width="100%"></picture></p>

What is left before 1.0 is in [docs/dev/pre-v1-plan.md](docs/dev/pre-v1-plan.md), and ideas for after it in [docs/dev/v2-notes.md](docs/dev/v2-notes.md). Every change runs the [CI checks](https://github.com/Nithron/nOS/actions/workflows/ci.yml): the tests, and the live passes against a real nosd and nos-agent; a change to the packaging also installs the ISO in QEMU.

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-what-it-does-dark.svg"><img src="assets/readme/h-what-it-does-light.svg" alt="what it does" width="100%"></picture></p>

| Area | What nOS does |
|:--|:--|
| Pools and snapshots | Btrfs pools, snapshots, send and receive. ZFS is planned after 1.0. |
| Shares | Folders shared over SMB and NFS, and to Time Machine, with quotas. |
| File sync | NithronSync: a sync daemon, a desktop app for Linux, Windows and macOS, and apps for Android and iOS, plus WebDAV for file managers. None is signed or in a store yet. |
| Backups | Snapshots on a schedule, sent to another machine over SSH, or encrypted to S3, Backblaze B2, SFTP or WebDAV. Single files or a whole share come back from them. |
| Apps | Apps from a catalog, run with Docker and Compose. |
| Health and alerts | SMART self-tests, scrubs and pool space, with alerts by mail, webhook or ntfy. |
| Local network | The admin interface is served on your local network by default. Remote access is opt-in: WireGuard, or HTTPS with a Let's Encrypt certificate. |

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-quickstart-dark.svg"><img src="assets/readme/h-quickstart-light.svg" alt="quickstart" width="100%"></picture></p>

For working on nOS. It needs Go 1.24 or later, Node.js 20 or later and npm; Docker for the app catalog.

```sh
git clone https://github.com/Nithron/nOS.git
cd nOS
cd web && npm install && cd ..

make api-dev     # nosd, on 127.0.0.1:9000
make agent-dev   # nos-agent, in a second terminal (optional)
make web-dev     # the web interface, on http://127.0.0.1:5173
```

Keep nosd on 127.0.0.1 while developing.

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-first-boot-dark.svg"><img src="assets/readme/h-first-boot-light.svg" alt="first boot" width="100%"></picture></p>

On first boot nOS prints its address and a one-time setup code on the console. The code is valid for 15 minutes; when it expires, or after 5 wrong tries, a new one replaces it. The web interface then walks through setup:

1. The setup code.
2. The first administrator.
3. The system: host name, time zone, time sync.
4. The network.
5. Telemetry. nOS sends none yet, whatever this step is set to.
6. Two-factor sign-in, if chosen in step 2.
7. Done: sign in.

Once the first administrator exists, the setup endpoints answer 410 Gone. Details, and what to do when the code is lost, are in [docs/first-boot.md](docs/first-boot.md).

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-updates-and-rollback-dark.svg"><img src="assets/readme/h-updates-and-rollback-light.svg" alt="updates and rollback" width="100%"></picture></p>

Before an update nOS saves its configuration and keeps the installed package versions. If the update fails, or nOS does not work afterwards, it is rolled back automatically. Any update can be rolled back by hand later. The snapshots of the last updates are kept, 3 by default. Data pools are never touched.

Updates come from nOS's signed APT repository; the update channel, stable or beta, picks its suite. See [docs/updates.md](docs/updates.md).

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-how-it-fits-together-dark.svg"><img src="assets/readme/h-how-it-fits-together-light.svg" alt="how it fits together" width="100%"></picture></p>

Caddy serves the web interface and passes the API to nosd. nosd works with nos-agent. One package, `nos`, brings in nOS's own packages and the system tools they use.

| Part | What it is |
|:--|:--|
| `nosd` | The API server, in Go. Its description, generated from its router, is [docs/api/openapi.json](docs/api/openapi.json). |
| `nos-agent` | The service, in Go, that makes the system changes nosd asks for: disks, pools, shares, the firewall, updates. |
| Web interface | React and TypeScript, served by Caddy. |
| NithronSync | The sync engine (`clients/sync-core`), the desktop app and the phone apps. |

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-iso-build-dark.svg"><img src="assets/readme/h-iso-build-light.svg" alt="iso build" width="100%"></picture></p>

A bootable Debian live ISO with nOS installed:

```sh
bash packaging/build-all.sh                                # the .deb packages, into dist/deb
sudo bash packaging/iso/build.sh packaging/iso/local-debs  # the ISO, into dist/iso
```

CI installs it in QEMU with BIOS, UEFI, and UEFI with Secure Boot. Its boot menu offers nOS Live, the Debian installer in text mode, the installer with safe graphics or on a serial console, and a memory test. See [docs/installer.md](docs/installer.md).

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-firewall-dark.svg"><img src="assets/readme/h-firewall-light.svg" alt="firewall" width="100%"></picture></p>

nOS starts with a firewall that drops what comes in. It accepts these, from the local network only (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, fc00::/7, fe80::/10):

| Service | Ports |
|:--|:--|
| SSH | 22 |
| Web interface | 80, 443 |
| SMB | 139, 445; NetBIOS 137 and 138 over UDP |
| NFS | 111, 2049 |
| mDNS | 5353 over UDP |

Loopback, replies and ICMP are accepted too. Turning on remote access adds WireGuard's port or public HTTPS, once you confirm the change in time. The rules are nOS's own nftables table, `inet nos`, loaded before the network comes up; Docker's tables are left alone. Back to the defaults:

```sh
sudo rm /etc/nftables.d/nos.nft
sudo systemctl restart nos-firewall
```

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-repository-dark.svg"><img src="assets/readme/h-repository-light.svg" alt="repository" width="100%"></picture></p>

| Folder | What is in it |
|:--|:--|
| `backend/nosd` | The API server |
| `agent/nos-agent` | The service that makes system changes |
| `web` | The web interface |
| `clients/sync-core` | The sync engine and the sync daemon |
| `clients/desktop` | The desktop app (Wails) |
| `clients/mobile` | The Android and iOS apps (React Native) |
| `packaging` | The Debian packages and the ISO |
| `deploy` | Caddy, the firewall and other system files |
| `tests` | ISO install, upgrade and end-to-end tests |
| `scripts` | Build, release and live-test tools |
| `docs` | The documentation |

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-docs-dark.svg"><img src="assets/readme/h-docs-light.svg" alt="docs" width="100%"></picture></p>

| Using nOS | Running it | Working on it |
|:--|:--|:--|
| [First boot](docs/first-boot.md) | [Updates and rollback](docs/updates.md) | [API development](docs/dev/api.md) |
| [Shares and permissions](docs/user/shares-permissions.md) | [Storage pools](docs/storage/pools.md) | [Build and packaging](docs/dev/build-and-packaging.md) |
| [NithronSync](docs/sync/overview.md) | [Storage health](docs/storage/health.md) | [CI](docs/dev/ci.md) |
| [Sync clients](docs/sync/client-setup.md) | [Backups](docs/backup.md) | [Branching and releases](docs/dev/branching-release.md) |
| [Sync troubleshooting](docs/sync/troubleshooting.md) | [Networking and remote access](docs/networking.md) | [Recovery mode](docs/dev/recovery-mode.md) |
| [App catalog](docs/apps/catalog.md) | [Monitoring and alerts](docs/monitoring.md) | [The pre-1.0 plan](docs/dev/pre-v1-plan.md) |
| [System requirements](docs/requirements.md) | [Installer](docs/installer.md) | [Security model](docs/security-model.md) |

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-contributing-dark.svg"><img src="assets/readme/h-contributing-light.svg" alt="contributing" width="100%"></picture></p>

Read [CONTRIBUTING.md](CONTRIBUTING.md) first, and [SECURITY.md](SECURITY.md) to report a security issue. Contributions are made under the Nithron Community License v1.0.

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-licence-dark.svg"><img src="assets/readme/h-licence-light.svg" alt="licence" width="100%"></picture></p>

nOS is source-available under the Nithron Community License (NCL) v1.0, for non-commercial use: you can read, modify and contribute to the code. It is not open source. Commercial use, and selling, hosting or redistributing binaries, needs a commercial agreement.

| For | Read |
|:--|:--|
| The code | [LICENSE](LICENSE), [NOTICE](NOTICE) |
| Commercial use | [COMMERCIAL.md](COMMERCIAL.md) |
| Official builds | [BINARIES-EULA.md](BINARIES-EULA.md) |
| Names and marks | [TRADEMARK_POLICY.md](TRADEMARK_POLICY.md): "Nithron", "NithronOS" and "nOS" are trademarks of Nithron |

<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/readme/h-contact-dark.svg"><img src="assets/readme/h-contact-light.svg" alt="contact" width="100%"></picture></p>

| For | Write to |
|:--|:--|
| General | hello@nithron.com |
| Commercial use | licensing@nithron.com |
| Security | security@nithron.com, see [SECURITY.md](SECURITY.md) |
| Community | [Discord](https://discord.gg/qzB37WS5AT) |

<sub>nOS is made by <a href="https://nithron.com">Nithron</a>, founded by Thiago Benkendorf. Veurne, Belgium.</sub>
