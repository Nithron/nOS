# NithronSync Client Setup

How to connect a computer or an Android phone to nOS with NithronSync, or
reach a share with a file manager over WebDAV.

What exists today:

| Client | State |
|--------|-------|
| Sync daemon (`nithron-sync-daemon`, Linux, Windows, macOS) | Works; tested end to end in CI against a real nOS |
| Desktop app (Wails), Linux, Windows and macOS | Builds in CI (download the binary from a CI run's artifacts); no installer, macOS unsigned |
| iOS app | Builds in CI for the simulator; not signed yet, so it can't be installed on a phone until the signed release (planned) |
| Android app | A debug build from CI (download the APK from a CI run's artifacts): pairs by QR code or pasted link, browses shares, keeps chosen files on the phone and uploads new photos; there is no store release |
| iOS app | Not available yet |
| File managers over WebDAV | Work with a device token as the password |

## Before you start

1. The share must allow sync: it does unless **Sync** is turned off in the
   share's settings (**Shares → edit → Sync**). You can sync the shares you
   may read; you can upload to the shares you may change.
2. Pair the device: in the web interface open **Settings → Sync → Devices →
   Add Device**, give it a name, and copy the **pairing link**. It looks like
   `nos://sync?server=…&token=…&refresh=…&key=…` and is shown once.

The pairing link holds the device's tokens (keep it private) and, unless your
nOS uses a public domain with a Let's Encrypt certificate, the server's key:
nOS's own certificate is self-signed, so the client trusts exactly that key
instead of a certificate authority. The device token lasts 90 days and the
client renews it with the refresh token in the link. A device can be revoked
on the same page.

## Sync daemon

The daemon syncs every share you may read into `<folder>/<share name>`.
It reads the list of shares again every five minutes: a new share starts
syncing, a renamed one has its folder renamed, and one you may no longer
read stops syncing (its files stay in the folder). In a share you may only
read, changes you make on the computer stay there: they aren't sent, and
the desktop app lists them under **Needs attention**.

```bash
# Pair once (saves the configuration), then keep running.
# Paste the pairing link when it waits, and press Enter.
nithron-sync-daemon --pair - --folder ~/NithronSync
```

`--pair -` reads the link from standard input, and `--pair @file` from a
file, so the link and its tokens stay out of the shell's history and the
process list. (The link itself, `--pair 'nos://sync?…'`, still works, with
a warning.)

Later starts need no arguments. Options: `--config <file>` (another
configuration file), `--debug`. The configuration file also holds:

- `poll_interval_secs`: how often it asks nOS for changes (default 30,
  minimum 5);
- `bandwidth_limit_kbps`: the most it transfers per second, in KB, uploads
  and downloads together (0, the default, is no limit);
- `sync_on_metered`: `false` (the default) makes it wait while the
  connection is metered (see below);
- `sync_enabled`: with `false` the daemon says so and exits;
- `off_shares`: the IDs of shares not synced here, and `selections`: per
  share ID, the folders that sync (share-relative, for example
  `{"<share id>": ["Photos/2024", "Scans"]}`; a share not listed syncs
  whole). The desktop app writes both; edit them only while the daemon is
  stopped.

To run it at login on Linux, create `~/.config/systemd/user/nithron-sync.service`:

```ini
[Unit]
Description=NithronSync

[Service]
ExecStart=%h/.local/bin/nithron-sync-daemon
Restart=on-failure

[Install]
WantedBy=default.target
```

and enable it with `systemctl --user enable --now nithron-sync`
(`journalctl --user -u nithron-sync -f` for its log).

Build it from source: `cd clients/sync-core && go build -o nithron-sync-daemon ./cmd/daemon`
(needs a C compiler, for SQLite).

## Desktop app

Start NithronSync, paste the pairing link, and choose a folder (default
`~/NithronSync`). On Windows it keeps running in the notification area when
the window is closed; on Linux closing the window quits it (there is no tray
there yet; use the daemon for background sync).

**Settings** has the same switches, and a change takes effect when you save
it, without a restart:

- **Sync**: Off stops syncing (the window says "Sync is off"); On starts it
  again.
- **Sync on metered connections**: Off (the default) makes the automatic
  syncs wait while the system marks the connection as metered, such as a
  phone's hotspot; the window says "Waiting for an unmetered connection".
  **Sync now** and **Retry** still sync. The system says which connections
  are metered: NetworkManager on Linux, Windows 10 2004 and later, and
  macOS (an expensive connection or Low Data Mode). Where it doesn't say,
  nothing waits.
- **Bandwidth limit in KB/s**: uploads and downloads together; 0 is no
  limit.
- **Shares**: each share synced to this computer, with what syncs of it:
  "All folders", "3 folders chosen" or "Off". Its switch turns the share
  off or on with the other settings. **Choose folders** opens the share's
  folders, read from nOS one level at a time: "Sync all of <share>" or
  "Sync only the folders I choose", with a tick box per folder (a folder
  with only some folders inside chosen shows a bar). Its Save restarts the
  sync. Files at the top of a share always sync.

Turning a share off or leaving a folder out deletes nothing: the files stay
on this computer and on nOS, and NithronSync stops syncing them (it forgets
them, so deleting them here later doesn't delete them on nOS). A folder
chosen again, or a share turned on again, is compared with nOS as on the
first sync: files only on nOS come down, files only here go up, and a file
that differs on both sides keeps both versions as a conflict.

## Android app

The Android app pairs with nOS and browses its shares: the folders and
files of every share you may read, a file's details, deleting a file on a
share you may change, and the device's sync activity. It keeps the files
you choose on the phone, and uploads new photos and videos (see below). It
doesn't mirror whole folders both ways, as the desktop app does.

1. Get the APK: on GitHub, open a CI run of the branch you want (**Actions →
   CI**), and download the `nithronsync-android-debug-…` artifact (kept 14
   days). It is a debug build, signed with the shared debug key, for 64-bit
   ARM phones and x86_64 emulators.
2. Install it: allow installing apps from your browser or file manager when
   Android asks, then open the APK. (Or `adb install app-debug.apk`.)
3. In the web interface, **Settings → Sync → Devices → Add Device**: name the
   device, pick **Android**, and register it.
4. In the app, **Scan QR Code** and point the camera at the code the web
   interface shows; or copy the pairing link to the phone and use **Paste
   Pairing Link**. (The **Scan QR Code** button on the Devices page shows a
   different code that only names the server; it can't pair a device.)

The app keeps the tokens in a file sealed with a key in Android's keystore,
and trusts the server's key from the link instead of a certificate
authority, as the desktop clients do. **Unpair This Phone** (Settings)
removes the device in nOS, forgets the pairing, and deletes the files kept
on the phone.

### Keeping files on the phone

Open a file or a folder and turn on **Keep on this phone**. The app
downloads it, then checks it about every 15 minutes in the background, and
at once when you tap **Sync now** (**Files → On this phone**):

- **Changed on the NAS:** the new version is downloaded.
- **Changed on the phone** (you opened it in another app and saved it): the
  change is uploaded.
- **Changed on both:** the NAS copy keeps the name, and the phone's copy is
  uploaded beside it as `name (Conflict date time).ext`, as the desktop app
  does. The app's **Conflicts** tab lists it: choose which version to keep,
  or keep both.
- **Deleted on the NAS:** the phone's copy is deleted too, unless it changed
  on the phone; then it is uploaded again.

A folder kept on the phone includes the files added to it later. **Remove
from this phone** deletes only the phone's copy; the files stay on the NAS.

### Camera upload

**Settings → Camera upload:** new photos and videos go to a folder of a
share, by month (`Camera/2026/11/`). It starts with what you take from now
on; the photos already on the phone stay where they are. With **Wi-Fi only**
on (the default), uploads wait for Wi-Fi. Nothing is ever deleted from the
phone. The app asks to read photos and videos when you turn it on.

Build it yourself: `cd clients/mobile && npm ci && cd android && ./gradlew
assembleDebug` (Node, JDK 17 and the Android SDK; the APK is in
`android/app/build/outputs/apk/debug/`).

## How syncing behaves

- Changes are picked up from the folder at once and from the server on every
  poll.
- Large files go up as deltas: only the blocks (4 MiB) that changed are sent.
- If a file changed on both sides since the last sync, the server's version
  is downloaded and yours is kept next to it as a conflict copy (the default
  `conflict_policy`, `keep_both`). The desktop app lists it under **Needs
  attention**, and the web interface under **Settings → Sync → Conflicts**,
  where you can keep one version or both: the choice changes the files on
  nOS, and every device follows. Deleting the copy yourself settles it
  too.
- Some files are left alone on both sides: nOS's list, sent with each share
  (`*.tmp`, `*.temp`, `~*`, `.DS_Store`, `Thumbs.db`, `desktop.ini`,
  `.git`, `.svn`, `*.swp`, `*.bak`, `.env`, …). Add your own in the
  configuration's `exclude_patterns`, for example `"node_modules"` or
  `"build/*"`: a pattern without `/` matches a file or folder name
  anywhere, one with `/` matches from the share's root, and what is inside
  a left-out folder is left out too.
- Files larger than nOS syncs (50 GiB) aren't sent; the desktop app lists
  them under Needs attention.

## WebDAV (file managers)

```
https://<your nOS>/dav/<share id>/
```

The web interface doesn't show share ids yet; list them with the device
token: `curl -H 'Authorization: Bearer nos_dt_…' https://<your nOS>/api/v1/sync/shares`
(`share_id`; add `-k` or `--cacert` for a self-signed certificate). Sign in
with any user name and the **device token** (the `token=` part of the
pairing link, URL-decoded, `nos_dt_…`) as the password.

- **Windows Explorer:** This PC → Map network drive → the URL → Connect using
  different credentials. Windows refuses self-signed certificates for WebDAV:
  import nOS's certificate into the trusted root store first, or use a public
  domain.
- **macOS Finder:** Go → Connect to Server (⌘K) → the URL.
- **Linux (Files, Dolphin):** `davs://<your nOS>/dav/<share id>/`.

## Troubleshooting

**The client can't connect**
- Open the server address in a browser from the same machine.
- "the server's TLS key doesn't match": the server's key changed (a new
  installation) or you are connecting to another machine. Pair the device
  again.
- Without a key in the pairing link, the server needs a certificate from a
  public authority (a public domain).
- Android: "the camera" is only for the QR code; if you refused it, allow it
  in Android's app settings, or paste the link instead.

**Nothing syncs**
- Is the share's sync turned on, and may you read it?
- Was the device revoked? Pair it again.
- Look at the log (below) for "Local change not synced" or "Failed to fetch
  changes".

**Logs and configuration**

| | Configuration | Logs |
|---|---|---|
| Linux | `~/.config/NithronSync/config.json` | `~/.local/share/nithron-sync/logs/` |
| Windows | `%APPDATA%\NithronSync\config.json` | `%LOCALAPPDATA%\NithronSync\logs\` |
| macOS | `~/Library/Application Support/NithronSync/config.json` | `~/Library/Logs/NithronSync/` |
