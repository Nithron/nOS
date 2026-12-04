# NithronSync Desktop Client

The desktop app for NithronSync, nOS's file sync: a window (Wails, Go and
React) around the sync engine in `clients/sync-core`. For setting it up and
what it does, see the [client guide](../../docs/sync/client-setup.md).

## What it does

- Syncs the shares you may read on nOS into a folder on this computer, both
  ways, as files change (a watcher on the folder, and nOS's changes every
  poll).
- Sends large files as deltas: only the changed blocks.
- Keeps both versions when a file changed on both sides (the default
  `conflict_policy`, `keep_both`), and lists it under **Needs attention**
  with the files that didn't sync.
- **Settings:** a Sync switch, waiting on a metered connection, and a
  bandwidth limit for uploads and downloads together.
- **Selective sync** (Settings → Shares): turn a share off, or sync only
  the folders you choose in it. Nothing left out is deleted, here or on
  nOS.
- On Windows it keeps running in the notification area when the window is
  closed. Linux and macOS have no tray yet: closing the window quits the
  app (use the sync daemon for background sync there).

## Building

### Prerequisites

- Go 1.24 or later
- Node.js 20 or later
- The Wails CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`

### Per system

**Linux** (Debian 13, Ubuntu 24.04 and later ship WebKitGTK 4.1):

```bash
sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev
```

The build needs the `webkit2_41` tag (`make build-linux` passes it).

**Windows:** nothing more; WebView2 comes with Windows 10 and 11.

**macOS:** the Xcode command line tools (`xcode-select --install`).

### Commands

```bash
make install-deps    # the Wails CLI and the frontend's packages
make dev             # development mode, reloading on changes
make build           # this system
make build-linux     # build/bin/NithronSync
make build-windows   # build/bin/NithronSync.exe
make build-darwin    # build/bin/NithronSync.app
```

There are no installers or signed packages yet; signed builds are part of
the release work (`docs/dev/pre-v1-plan.md`, issue 20). CI builds the app
for Linux, Windows and macOS on every change to it.

## Pairing

1. In the web interface: **Settings → Sync → Devices → Add Device**, and
   copy the pairing link (it holds the device's tokens: keep it private).
2. Start NithronSync, paste the link, and choose the sync folder (default
   `~/NithronSync`).

## Files

| | Configuration | Database | Log |
|---|---|---|---|
| Windows | `%APPDATA%\NithronSync\config.json` | `%LOCALAPPDATA%\NithronSync\` | `%LOCALAPPDATA%\NithronSync\logs\nithron-sync.log` |
| Linux | `~/.config/NithronSync/config.json` | `~/.local/share/NithronSync/` | `~/.local/share/nithron-sync/logs/nithron-sync.log` |
| macOS | `~/Library/Application Support/NithronSync/config.json` | `~/Library/Application Support/NithronSync/` | `~/Library/Logs/NithronSync/nithron-sync.log` |

Set `NITHRON_DEBUG=1` before starting it for a detailed log.

## The tray (Windows)

The tray icon's menu: **Open NithronSync**, **Open Sync Folder**, **Open Web
UI**, the status, **Pause Sync** or **Resume Sync**, **Sync Now**,
**Settings** (opens the window on Settings), **Quit**. The icon is the app's
own; the status is in the menu and the tooltip.

## Development

```
clients/desktop/
├── app/          Go: the methods the window calls (app.go), the problems
│                 list (problems.go), the keychain and the tray (Windows)
├── frontend/     React: App.tsx, Problems.tsx, the identity's styles
├── build/        the app icon
├── scripts/      build-linux.sh
├── main.go       entry point
├── wails.json
└── Makefile
```

A method added to `app/app.go` is callable from the frontend as
`window.go.app.App.<Method>`. The desktop app's tests: `go test -tags
webkit2_41 ./app/...` on Linux.

## License

Nithron Community License (NCL). See the LICENSE file.
