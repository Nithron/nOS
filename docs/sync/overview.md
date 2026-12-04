# NithronSync Overview

NithronSync is nOS's built-in file synchronization system, providing OneDrive-like functionality for your self-hosted storage. It syncs files with Windows, Linux and macOS computers; an early Android app browses the shares.

## Key Features

- **Desktop sync** — Windows, Linux and macOS (the desktop app and a sync daemon)
- **Android app** — browse shares, keep chosen files and folders on the phone (both ways), upload new photos and videos; the iOS app does the same and is built in CI, not yet signed for phones
- **Delta sync** — only changed parts of a file are sent
- **Device management** — pair, monitor and revoke devices from the web UI
- **WebDAV access** — file managers connect with a device token
- **Desktop settings** — a Sync switch, a bandwidth limit (uploads and downloads together), and waiting on a metered connection
- **Selective sync** — in the desktop app, a share can be turned off or synced only in the folders chosen; nothing left out is deleted on either side
- **Not available yet:** file versioning (planned for 1.0)

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                        nOS Server                         │
├─────────────────────────────────────────────────────────────────┤
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────────────┐ │
│  │  Sync API   │  │   WebDAV    │  │    Change Tracker       │ │
│  │  /api/v1/   │  │   /dav/     │  │  (fsnotify + cursors)   │ │
│  │   sync/*    │  │  {share}/   │  │                         │ │
│  └──────┬──────┘  └──────┬──────┘  └───────────┬─────────────┘ │
│         │                │                      │               │
│  ┌──────┴────────────────┴──────────────────────┴─────────────┐ │
│  │                    Device Manager                           │ │
│  │  • Token generation & validation                           │ │
│  │  • Device registration & lifecycle                         │ │
│  │  • Scope-based permissions                                 │ │
│  └─────────────────────────────────────────────────────────────┘ │
│  ┌─────────────────────────────────────────────────────────────┐ │
│  │                    Delta Sync Engine                        │ │
│  │  • Block-based hashing (SHA-256 + Adler-32)                │ │
│  │  • Rolling checksum for efficient diff                     │ │
│  │  • Transfer plan generation                                │ │
│  └─────────────────────────────────────────────────────────────┘ │
│  ┌─────────────────────────────────────────────────────────────┐ │
│  │                    Storage Layer                            │ │
│  │  • Sync-enabled shares                                     │ │
│  │  • Device & configuration storage                          │ │
│  │  • Sync state per device/share                             │ │
│  └─────────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────┘
                              ▲
                              │ HTTPS
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                       Sync Clients                              │
├───────────┬───────────┬───────────┬───────────┬─────────────────┤
│  Windows  │   Linux   │   macOS   │  Android           │          │
│  Desktop  │  Desktop  │  Desktop  │   App     │     App         │
└───────────┴───────────┴───────────┴───────────┴─────────────────┘
```

## Quick Start

### 1. Enable Sync on a Share

1. Go to **Shares** in the web UI
2. Create or edit a share
3. Navigate to the **Sync** tab
4. Toggle **Enable NithronSync**
5. Save

### 2. Register a Device

1. Go to **Settings → Sync → Devices**
2. Click **Register Device**
3. Enter a device name and select the type
4. Copy the generated token or scan the QR code
5. Enter the token in your sync client

### 3. Connect Client

Download the appropriate client for your platform:

| Platform | Download | Notes |
|----------|----------|-------|
| Windows | from the nOS release (GitHub) | Windows 10/11, 64-bit |
| Linux | from the nOS release (GitHub) | |
| macOS | from the nOS release (GitHub) | not signed yet |
| Android | from the nOS release (GitHub) | Android 10+ |

There are no store listings yet; the iOS app is not signed yet.

## Security Model

### Device Tokens

Each registered device receives:
- **Access Token** — Short-lived (24h), used for API requests
- **Refresh Token** — Long-lived (90 days), used to obtain new access tokens

Tokens are:
- Generated with cryptographic randomness
- Stored hashed (bcrypt) on the server
- Scoped to specific permissions (`sync.read`, `sync.write`)
- Revocable from the web UI

### API Scopes

| Scope | Description |
|-------|-------------|
| `sync.read` | Read files via sync API |
| `sync.write` | Write files via sync API |
| `sync.devices` | Manage own devices |
| `sync.admin` | Full sync administration |

### Network Security

- All sync traffic uses HTTPS (TLS 1.3)
- Device tokens are transmitted via `Authorization: Bearer` header
- WebDAV requests require device token authentication
- Rate limiting protects against brute-force attacks

## API Endpoints

All sync endpoints are prefixed with `/api/v1/sync`:

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/devices/register` | Register new device |
| POST | `/devices/refresh` | Refresh access token |
| GET | `/devices` | List registered devices |
| DELETE | `/devices/{id}` | Revoke device |
| GET | `/shares` | List sync-enabled shares |
| GET | `/config` | Get device sync configuration |
| PUT | `/config` | Update sync configuration |
| GET | `/changes` | Get file changes (delta) |
| GET | `/files/{share}/metadata` | Get file/folder metadata |
| POST | `/files/{share}/hash` | Get block hashes for delta sync |
| GET | `/state/{share}` | Get sync state for share |
| PUT | `/state/{share}` | Update sync state |

WebDAV access is available at `/dav/{share_id}/`.

## Related Documentation

- [API Reference](./api.md) — Detailed API documentation
- [Client Setup](./client-setup.md) — Platform-specific client installation
- [Troubleshooting](./troubleshooting.md) — Common issues and solutions
- [Security](./security.md) — Security considerations and best practices

## Roadmap

What works today is listed above. What is still to come before nOS 1.0
(signed phone apps, client-side encryption, signed builds) is tracked in
[docs/dev/pre-v1-plan.md](../dev/pre-v1-plan.md).
