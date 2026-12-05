# nOS pre-v1 plan

Everything below must be resolved before nOS 1.0. It comes from the
whole-repository audit of 2026-11-29 (`docs/dev/audit-2026-11-29.md`): five
reviews (backend, agent and packaging, web, sync clients, docs against code)
and the automated checks. Every issue is listed, whether it was re-checked
after the reviews (**verified**) or only reported by a reviewer (**reported**).
A reported issue is confirmed in the code before it is worked on; if it turns
out not to exist, it is closed with that evidence, not silently dropped.

The issues are worked in the order they appear, starting at 1.

## How each issue is worked

1. **Before:** confirm the issue in the code (and reproduce it when it can be
   run: a test that fails, a request that misbehaves). Record how.
2. **Fix:** in a branch and pull request of its own (small related issues may
   share one), with a test that fails before and passes after.
3. **After:** confirm the fix: the new test, CI green, and for system-level
   issues the ISO install test or the live container. Record the evidence.
4. Update the issue here in the same pull request: status, before/after
   evidence, and any decision taken on the way (also in the decision log).
5. UI changes follow the Nithron identity as directed by the nithron-site
   session; when the direction is unclear, that session is asked first.

Status values: **open**, **in progress**, **fixed** (with PR), **closed**
(with the reason, e.g. not reproducible).

## Decision log

| ID | Date | Decision | By | Why |
|---|---|---|---|---|
| D-1 | 2026-11-29 | **ZFS is not part of v1.** nOS 1.0 pools are Btrfs only; ZFS moves to the post-v1 roadmap. The 2026-11-21 decision ("ZFS installed by default") is withdrawn. Every claim of ZFS support is removed (issue 8). | Claude, on Thiago's "use your best judgment"; confirmed by Thiago 2026-11-30 | Every storage feature that exists and is tested (pools, snapshots, update and backup snapshots, send/receive replication, scrub, and the quotas planned below) is built on Btrfs; ZFS would double that surface. ZFS on Debian is a DKMS module rebuilt on every kernel update: a failed build leaves pools unimportable after an update, and under Secure Boot an unsigned module doesn't load at all without MOK enrolment. Not something to ship half-done in 1.0. |
| D-2 | 2026-11-29 | **Docker comes from Debian**: `docker.io` and `docker-compose` (Compose v2, 2.26 in Debian 13, installed as the `docker compose` plugin). Docker's own repository (`docker-ce`) is not used; the 2026-11-21 decision is changed. All code uses `docker compose` (v2). | Claude, on Thiago's "use your best judgment"; confirmed by Thiago 2026-11-30 | Debian 13 ships Compose v2 as the CLI plugin (checked: `/usr/libexec/docker/cli-plugins/docker-compose`), which was the point of the original decision. Debian's packages get Debian security updates, are signed by Debian's archive key, are already on the ISO, and need no third-party repository or the `apt-get install` that `nos-apps-runtime` runs inside dpkg (which can't work). |
| D-3 | 2026-11-29 | **Sync encryption is built as real client-side (end-to-end) encryption**, not removed. Until it ships, the UI and docs must not claim it. | Thiago | — |
| D-4 | 2026-11-29 | **Features that are faked or only claimed are built**, each analysed and planned below (section "Features to build"), not removed. | Thiago | — |
| D-5 | 2026-11-29 | **Work order:** this plan's order, starting at issue 1, until every issue is resolved. Every decision is recorded here; every issue is checked before and after its fix. | Thiago | — |
| D-6 | 2026-11-29 | **UI direction:** every addition to the web UI, desktop and mobile apps follows the nithron-site session's direction; ask that session when unsure. Also in `CLAUDE.md`. | Thiago | — |
| D-7 | 2026-11-29 | **Docs that describe a feature not built yet** are corrected to say it isn't available yet as soon as the feature's issue is opened for work, and rewritten when it ships. | Claude | Users read the docs today; a feature planned for v1 is still not there. |
| D-8 | 2026-11-30 | **API tokens (F-3):** `nos_at_` + 32 random bytes, shown once, stored as SHA-256 in `/etc/nos/api-tokens.json` (0600). Admins create them, with a name, scopes and an optional expiry (`30d`, `1y`). A token acts as the admin who made it, but only on the routes its scopes allow: `<area>:read` for GET and `<area>:write` for changes, in the areas `shares`, `pools`, `snapshots`, `backups`, `apps`, `system` (health, metrics, info). Everything else, such as sign-in, users, tokens, setup, network, updates, recovery and support, is never open to a token. A route table (`tokenScopeFor`) maps each route to its scope, and the route-walk test checks every route against it. A bearer token needs no CSRF token (no cookie is involved). The API is `GET/POST /api/v1/tokens` and `DELETE /api/v1/tokens/{id}`, the shapes `nosctl` already sends. | Claude, on Thiago's "use your best judgment" | nAI needs read-only access first (pool usage, snapshots, backups), then chosen actions. A token derived from an admin keeps one permission model; scopes per area are few enough to show as checkboxes. Hashing is enough for 256-bit random tokens (no slow hash needed). Areas that can lock you out or take over the box stay session-only. |
| D-9 | 2026-11-30 | **Mobile sync model (F-4, F-5):** no two-way mirroring of folders on phones. Two features instead. **Pinned files:** you pin a file or a folder, and the app keeps a copy in its own storage. A background job checks the pins and downloads server changes. A pinned file changed on the phone (opened for editing in another app through the app's file provider) is uploaded. When both sides changed, the server copy is kept, the phone's copy is uploaded as a conflict copy, and the conflict is shown. **Camera upload:** new photos and videos go to a chosen share and folder (`<folder>/YYYY/MM/`), on Wi-Fi only by default, never deleting from the phone. The decisions are one pure function (`Decide` in sync-core), ported to Kotlin and Swift and checked against one shared vector file. Background work is native: a WorkManager job on Android, BGTaskScheduler on iOS. A headless JavaScript task started from WorkManager runs into Android's limits on starting services from the background. The JavaScript only manages pins and settings through a native module. Transfers go through the pinned-key HTTP client, and the device token is kept in encrypted native storage so the job can use it. | Claude, on Thiago's "use your best judgment" | Android's storage rules (scoped storage, no lasting access to arbitrary folders) and iOS's sandbox make a mirrored folder fragile and surprising. Pinned files and camera upload are what people use a phone sync app for. One decision function with shared vectors keeps the desktop and phone from disagreeing about a conflict. |
| D-10 | 2026-11-30 | **Audit log (F-7):** nosd writes it, as JSON lines in `/var/lib/nos/audit/` (0600). It is hash-chained: each entry carries the SHA-256 of the one before, so an edit or a deletion shows in `/api/v1/audit/verify`. The file rotates at 8 MB and keeps 365 days by default (configurable). It records every request that changes something made with a session or an API token (who, by which, from where, the route, the result), every sign-in with the name tried, setup, and recovery. Sync devices' own calls are left out; they are the sync's, and the sync activity log has them. nos-agent's privileged operations are not logged a second time: each is asked for by an audited nosd route, and the agent keeps its own authpriv log. Only admins with a session can read or export the log; no token can. | Claude, on Thiago's "use your best judgment" | One writer keeps the chain simple and whole. A middleware covers every route, including ones added later, which is what the route-table test checks. Logging request bodies would copy passwords and keys into the log; the route, its parameters and the result say what happened without them. |
| D-11 | 2026-11-30 | **Quotas (F-8):** a share's quota is a Btrfs qgroup limit on its subvolume, set by nos-agent when shares are applied. The first quota on a pool turns quotas on for it: simple quotas (`--simple`, kernel 6.7 and later; Debian 13 has 6.12) where possible, full qgroups otherwise. Shares on Btrfs are subvolumes already, and on an install `/srv/shares` is on the Btrfs root. A share in a plain folder gets a warning, not a quota; its data isn't moved into a subvolume. | Claude, on Thiago's "use your best judgment" | Simple quotas enforce limits with almost none of full qgroups' cost on snapshot-heavy pools. Quotas are only on where someone asked for one. Moving data to convert a folder is a separate, risky operation, not a side effect of saving a share. |
| D-12 | 2026-11-30 | **Settings export and import (F-9):** `GET /api/v1/system/export` writes a versioned JSON file (`nos-config`, version 1) built from each section's own API, minus secrets: users (name and roles, no password, 2FA or token), groups, shares, schedules, hostname, time zone and NTP, policy, appearance, and installed apps with their parameters (secrets already left out, 10). `POST /api/v1/system/import` (with `dry_run`) replays the same API calls as the admin importing, in order (users, groups, shares, schedules, system, policy, appearance, apps), so each step gets the API's own checks, side effects and audit entry. It reports each item as created, updated, unchanged or failed. New users get a random password, shown once in the answer, to hand out and change. Network interfaces, the firewall and certificates are left out: they belong to the old machine. | Claude, on Thiago's "use your best judgment" | Replaying the API keeps one set of rules: a hand-written importer would drift from the API's validation. Passwords and secrets must not travel in a file people copy around. Interface names and addresses differ on new hardware. |
| D-13 | 2026-11-30 | **Uninstalling nOS:** `apt remove` stops serving: no nOS service runs, and Samba, NFS and Caddy no longer serve nOS's shares or site. The settings in `/etc/nos` and the state in `/var/lib/nos` stay, so a reinstall picks up where it was. `apt purge` also deletes nOS's settings and state, as Debian expects of a purge. Neither ever touches the data in `/srv` (shares, apps' data, pools). Tests that check this boot systemd in a container, so they run in CI only, unprivileged and with the host-reaching units masked; see the uninstall test. | Claude, on Thiago's "use your best judgment" | After a remove, a NAS should stop exporting shares it no longer manages (NFS kept exporting them). A purge that keeps the configuration isn't one. Data is never part of a package. |
| D-14 | 2026-11-30 | **NFS access by user ID:** NFS clients send a user ID, and shares decide by the owner and reader IDs of nOS's Unix accounts. nOS now shows each user's ID (Users, "User ID (NFS)"; the API's `unix_uid`), and the guide says to give the client's user the same ID. Root on a client stays squashed. No squash-everyone-to-one-user option for now. | Claude, on Thiago's "use your best judgment" | With no ID shown, a client reached a share only when its user happened to have the same ID (often 1000 at home). Showing the ID is the smallest fix that makes NFS usable as documented; a squash option can come when someone needs it. |
| D-15 | 2026-11-30 | **Telemetry (F-17): anonymous usage on by default, with an opt-out; error reports only when the user sends one.** Usage: which features are used and how often, and error counts by type, nothing that names or locates anyone. The first-time admin setup (the page reached with the one-time setup code) has a step that says what is sent and offers to turn it off; a switch in Settings turns it off later; nothing is sent before setup is finished. Error reports: when something fails, and from "Report a problem" in the web UI and the Android and iOS apps, the user can send a report with logs and system details, which may identify them; it is shown in full before it goes, with secrets redacted. Both go to `https://telemetry.nos.nithron.com`, a collector service on Nithron's server reached by that name (a server move is a DNS change), in separate stores; it never stores the sender's IP with usage data, and reports are kept 90 days (180 for a critical issue, which Thiago marks by hand in the panel; nAI later) and can be deleted on request. An admin panel, its own service on Nithron's server, handles it all: usage, reports, and the package repository. The field list and the privacy text get Thiago's sign-off before release. | Thiago | To see which features are used and which errors happen, and to let users report problems; a domain rather than the server's IP so the server can move. Claude's note, given with it: on by default is easier to defend under the GDPR when nothing in the usage data identifies anyone, so its fields stay minimal; reports are sent only by choice. A legal check of the privacy text before release is worth it. |
| D-16 | 2026-11-30 | **nOS runs systemd-networkd** for its network settings (131), set up by the installer, with systemd-resolved for DNS. A change of address is confirmed from the new address or reverted after 90 seconds. | Claude | ifupdown, what the installer sets up today, has no way to apply a change to one interface and check it; systemd-networkd is part of systemd, reconfigures one interface at a time, and is what the agent's settings and the first-boot guide already target. Thiago can overrule it on the status page. |
| D-17 | 2026-12-03 | **Sync conflicts are found by the clients, recorded on nOS, and settled on nOS (82).** A client that finds a file changed on both sides keeps both (nOS's version keeps the name, the device's goes beside it as a conflict copy) and reports it. The user's devices and the web interface list the reports; a choice changes the two files on nOS (keep one, or both), and every device follows through its change list. Deleting the copy anywhere settles it too. | Claude, on Thiago's "use your best judgment" | Only a client sees both versions at the moment they differ; nOS sees each file's current state, so it is the one place where a choice can be carried out once for every device. Keeping both first means no version is lost while nobody has chosen. Settling by deleting the copy matches what people already do in a folder. |
| D-18 | 2026-12-03 | **Sync settings belong to each device; nOS doesn't hold them (94).** Pausing, the bandwidth limit and syncing on a metered connection are set on the device: the desktop app's Settings, the daemon's configuration file, the phone app's own settings. Which shares sync is each share's setting. The web interface's NithronSync page says so and shows the shares that sync; it no longer offers per-device switches that no device read. Settings pushed from nOS to devices aren't part of v1. | Claude, on Thiago's "use your best judgment" | No client ever read the page's settings, and two places to set the same thing (on the device and on nOS) would need rules for which wins. A device is where its connection, battery and bandwidth are. Each share's sync switch already exists and works. |
| D-19 | 2026-12-03 | **An address change is confirmed with a one-time token the page makes**, from wherever the browser reaches nOS after the change: the address it was on, or the new one. The page sends the token with the change; nosd keeps its hash in memory and takes it at `POST /api/v1/network-confirm` without a session. The agent holds the 90-second countdown, and the previous file, on disk. | Claude | D-16 said "confirmed from the new address". When the change takes away the address the browser used, the answer to the change never arrives, and the new address has no sign-in cookie (it belongs to the old address), so the page can't get a token from nosd or sign in again in time; with its own token it can. Confirming from the old address is just as good a proof when it still works (only the gateway or DNS changed, or the browser reaches nOS by name). If nosd restarts the token is gone and the change is reverted, the safe side. Thiago can overrule it on the status page. |
| D-20 | 2026-12-03 | **End-to-end encrypted sync shares (F-1):** the design in `docs/dev/f1-e2e-encryption.md` (revision 3). A share is made encrypted when it is created and stays so; it is sync only (no SMB, NFS, web or apps); the devices hold the keys, approved two-step with a check code compared before any key is sent; a recovery key shown once is the only recovery; ChaCha20-Poly1305 with derived nonces, content-defined chunks so deltas keep working on ciphertext, names encrypted per component, each file bound to its path. **Confirmed by Thiago on 2026-12-04** (the five questions as designed; escrow recovery for a possible enterprise edition, converting existing shares, and the stated leaks go to `docs/dev/v2-notes.md`). | Claude; confirmed by Thiago | The plan's step 1: a design with the threat model, reviewed before code. An independent security review found two critical and four high problems in revision 1 and two blocking ones in revision 2, all fixed in revision 3. Recovery, sync-only shares, encryption fixed at creation, and the stated leaks (sizes, structure, equal names, rollback) are product choices, so they are Thiago's. |
| D-21 | 2026-12-04 | **DNS-01 certificates come from lego (Debian's package), not from Caddy plugins (F-12).** nos-agent runs `lego` with the provider's credentials from a root-only file, keeps the certificate under `/var/lib/nos/acme`, and Caddy serves those files; a daily timer renews them 30 days before they end. Providers in v1: Cloudflare, Route 53, and RFC 2136 (a DNS server of your own, with a TSIG key). | Claude | Debian's caddy has no DNS provider modules, and a custom Caddy build would leave Debian's packages (D-2). lego is packaged in trixie (4.9.1) with these providers; RFC 2136 also lets the live test run against a real DNS server (bind9) and pebble, so the path is proven in CI without a real domain. Thiago can overrule it on the status page. |

---

## A. The serious problems (in the order given)

### 1. Sign-in hangs on a refused session refresh
Web · critical · verified · **fixed** (branch `revision/issue-1-signin-hang`)
`web/src/lib/nos-client.ts:131-147`: on any 401 the response interceptor
starts a refresh; when `/v1/auth/refresh` itself answers 401, the interceptor
runs for it, finds the refresh in progress and awaits it, i.e. awaits itself.
A wrong password on Login, or opening the UI with no session (AuthGuard's
`/auth/session` returns 401), spins forever. The 2FA "code required" branch is
never reached either. `auth-flow.test.tsx` mocks the client, so nothing tests it.
**Fix:** never refresh for `/auth/login`, `/auth/refresh` (and the setup
endpoints); reject the waiting requests when the refresh fails; one refresh
shared by concurrent 401s. Test the real client against a mock server: wrong
password, signed-out start, expired session refreshed once, refresh refused.
Extend the live walk with a wrong-password sign-in.
**Before (2026-11-29):** `web/src/__tests__/nos-client-refresh.test.ts` runs
the real client against a fake transport. On the old code all six cases were
still pending after 1 s; the first refused refresh left the shared refresh
promise pending for good, so every later request waited on it too.
**Fix:** `NO_REFRESH` (login, refresh, logout, setup) never triggers a
refresh; `refreshSession()` is one shared refresh that always settles and is
cleared when it does; a refused refresh rejects with the original 401. With
issue 100.
**After:** the six cases pass (wrong password rejected with no refresh call;
signed out rejected after one refused refresh; expired session refreshed once
and replayed; one refresh for concurrent 401s; a second 401 after a refresh
gives up; a later request may refresh again), plus three for 100. The live
pass now runs `live-signin.spec.ts` before the walk: signed out, `/` lands on
the sign-in form; a wrong password shows "Invalid username or password" and
the button is enabled again (CI job "E2E: sync, storage, every page").

### 2. Changing a pool's mount options can make the machine unbootable
Backend + agent · critical · verified · **fixed** (branch `revision/issue-2-pool-options`)
`backend/nosd/internal/server/pools_options.go:210-274` sends
`mount -o remount,<opts> <mount>`; the agent's `/v1/run` allowlist
(`agent/nos-agent/internal/server/run.go:137`) only accepts
`mount -t btrfs -o … <src> <dst>`, so the remount always fails. nosd then
calls `/v1/fstab/remove {"contains": mount}` (removes every line containing the
path: `/mnt/pool` also removes `/mnt/pool2`) and `/v1/fstab/ensure` with the
literal line `UUID=<uuid> <mount> btrfs <opts> 0 0`. Next boot: the pool's
real entry is gone and an unresolvable line without `nofail` is there.
**Fix:** a dedicated agent operation "set pool mount options" that takes the
pool's UUID and options (validated), rewrites only that pool's fstab line by
UUID (atomically, keeping `nofail`), and remounts with
`mount -o remount,<opts>`; nosd reports "applies at next mount" honestly when a
remount isn't possible. Tests in the agent (fstab rewrite) and the storage E2E
(change options on the RAID1 pool, check fstab and the mount).
**Before (2026-11-29):** a test against the agent's `/v1/run` check confirmed
that `mount -o remount,compress=zstd:3,noatime /mnt/pool` is refused, so every
change took the fallback that writes `UUID=<uuid>`. nosd's only test of this
path asserted nothing.
**Fix:** nos-agent `/v1/pools/options` (`pools_options.go`): validates the
mount point (a pool path below /srv or /mnt) and the options (an allowlist:
atime, ssd, discard, autodefrag, zstd compression 1–15; nothing like suid, dev
or subvol), rewrites only the line whose mount point matches (atomically, the
UUID and the rest of the line kept), always with `nosuid,nodev,nofail`, then
remounts with the same options and says whether it could. nosd calls it, and
records the options only after it succeeds (502 with the agent's reason
otherwise); `rebootRequired` and a `note` tell the page whether the options
apply now or at the next mount.
**Decision:** `nosuid,nodev` are kept on every pool line by the agent, not
left to the request: the first live run of this fix showed that the options
change dropped them (pool create adds them).
**After:** agent tests (only that pool's line changes, the remount command,
not mounted / remount failing keep a bootable line, nine refused requests
change nothing); nosd handler tests (applied through the agent, not remounted,
agent failure records nothing, bad options never reach the agent); the
storage end-to-end pass on a real RAID1 pool in the live container: the line
becomes `UUID=<real> /srv/pool/e2epool btrfs compress=zstd:6,noatime,nosuid,nodev,nofail 0 0`,
the other fstab lines are unchanged, the mount has `compress=zstd:6`,
`nosuid` and `nodev`, and `suid` is refused. (The live test also reads
`losetup -f` robustly now: on a host with few loop nodes it prints
`/dev/loopN (lost)`.)

### 3. Every nOS update stops and disables all installed apps
Packaging · critical · verified · **fixed** (branch `revision/issue-3-apps-upgrade`)
`packaging/deb/nos-apps-runtime/debian/prerm` runs for `upgrade` too and calls
`systemctl stop` and `systemctl disable` on every `nos-app@*` unit; nothing
re-enables them. Also `awk '{print $1}'` returns "●" for failed units.
**Fix:** stop/disable only on `remove`; on upgrade, leave apps running (or
restart the ones that were running, recorded before). Test: the ISO
install test installs an app before the update and checks it still runs and
is enabled after the update and after the rollback.
**Before (2026-11-30):** `tests/packaging/apps-runtime-scripts-test.sh` runs
the real prerm with a stand-in `systemctl` that records its calls. On the old
script, `prerm upgrade` stopped `nos-apps.target` and stopped and disabled
every `nos-app@` unit, and the failed unit came through as "●" (so `remove`
missed it too).
**Fix:** prerm stops and disables apps only on `remove` and `deconfigure`;
`upgrade` and `failed-upgrade` leave them alone; `list-units --plain` so the
first field is always the unit name.
**After:** the script test passes (update and failed update: no calls;
remove: stops the target and stops and disables both units) and runs in CI's
test job. The ISO install test now installs the whoami app before the update,
the test repository carries a newer nos-apps-runtime too (so the update runs
its maintainer scripts), the update applies nosd and nos-apps-runtime (both
previous versions kept), and the app must still be running after the update
and after the rollback.

### 4. The network API has no admin check
Backend · critical · verified · **fixed** (branch `revision/issue-4-admin-routes`)
`routes_settings.go:39` mounts `/api/v1/net/*` behind sign-in and CSRF only:
firewall plan/apply/confirm/rollback, WireGuard enable and peers, HTTPS
configuration, the remote-access wizard. Any signed-in user can add a
WireGuard peer (VPN into the LAN) or open the firewall.
**Fix:** admin required for every mutating `/net` route (reads too where they
reveal keys). Add a route-table test that walks every registered route and
fails if a mutating route doesn't require admin (an explicit allowlist for the
few that legitimately don't, e.g. own password, own sessions). This test also
guards issues 10, 11, 15 and 26.
**Before (2026-11-30):** the new route walk
(`routes_admin_test.go`, `TestChangingRoutesNeedAnAdmin`) signs in a user who
isn't an administrator and calls every POST, PUT, PATCH and DELETE under
`/api/v1` found by walking the router. On the old code 40 routes answered
something other than 403, all 13 `/net` routes among them (firewall apply and
rollback, WireGuard enable/disable and peers, HTTPS configure, the wizard).
**Fix:** `/api/v1/net` is mounted behind `adminRequired`, reads included (the
WireGuard and HTTPS state carries keys and configuration).
**Decisions:** every other route the walk found is now accounted for in the
test, so a new unprotected route fails it:
- `userMayCall`, each with its reason: the user's own sign-in, sessions,
  password and two-factor; first-boot setup (setup token); the metrics query
  (a read sent as POST); NithronSync's device, config, state, file, conflict,
  shared-folder and invite routes (scoped to the caller by `syncAuth`, checked
  per device and per share).
- `openIssues`, each removed by its issue's fix: the schedules stand-in (11),
  the SMART scan stub (13), the encryption placeholder (15), agent
  registration (41).
**After:** the walk passes; `TestNetworkAPIIsForAdministrators` checks a user
gets 403 on the `/net` reads too and an administrator gets through; all nosd
tests pass.

### 5. Five wrong passwords from anyone lock everyone out
Backend + packaging · high · verified · **fixed** (branch `revision/issue-5-login-limit`)
nosd listens on 127.0.0.1 behind Caddy and `TrustProxy` is off and set nowhere,
so `clientIP()` is always 127.0.0.1: the login limit (5 per 15 minutes,
`routes_auth.go:49`, counting successful logins too) is one global bucket.
Session IP prefixes and WebDAV device IPs also all read loopback.
**Fix:** nOS's Caddy sets `X-Forwarded-For`/`X-Real-IP` from the client; nosd
trusts them only from 127.0.0.1 (on by default in the shipped config); count
failed attempts per IP and per username; successful logins don't count.
WebDAV uses `clientIP` too. Tests for both trust settings.
**Before (2026-11-30):** `login_limit_test.go` signs in the way nOS runs (TCP
peer 127.0.0.1, the client in `X-Forwarded-For`). On the old code: six wrong
passwords from one client locked out a different client (429); the sixth
*successful* sign-in in a row was refused; the 429 body was a JSON string
inside JSON with `retryAfterSec: 0`; `clientIP` returned 127.0.0.1 behind the
local proxy.
**Fix:** `clientIP` trusts `X-Forwarded-For` (its last entry, the one the
proxy added) when the TCP peer is loopback, i.e. Caddy on the same machine;
`TrustProxy` stays for a proxy elsewhere. Sign-in counts only failures
(unknown user, locked account, wrong password, wrong second factor), per
client (`RateLoginPer15m` × 4) and per client and account
(`RateLoginPer15m`); a success clears the latter; the rate-limit store gained
`Blocked`/`Fail`/`Clear`. The 429 is a typed error (`rate.limited`, the wait in
the body and in `Retry-After`). Sessions, the session-revoke log and WebDAV
device tracking use `clientIP` instead of the proxy's address.
**Decisions:**
- No limit per username alone: it let anyone lock an account for 15 minutes
  from anywhere. The account's own lock after 10 failures stays, so a
  distributed guess at one password is still capped.
- Requests from loopback are trusted for the client address. A local
  process can claim any address that way, but only to spread its own
  attempts; the per-account lock still applies, and such a process already
  runs on the machine.
- Sign-in before setup (403 `setup.required`) doesn't count: it isn't a guess.
  The old integration test relied on that; it now seeds an administrator.
**After:** the five new tests pass, with the integration test and all nosd
tests; lint is clean. (Caddy's `reverse_proxy` sets `X-Forwarded-For` to the
client's address and ignores one sent by an untrusted client.)

### 6. Sync can lose files
#### 6a. A remote delete erases unsynced local edits
Sync-core · critical · verified · **fixed** (branch `revision/issue-6-sync-safety`)
`clients/sync-core/engine/engine.go:526`: `ChangeDelete` runs `os.RemoveAll`
without comparing the local file with the last-synced hash or checking queued
uploads; remote changes are applied before local ones. A directory delete also
removes new local files inside it.
**Fix:** delete locally only what is unchanged since the last sync (hash
match); a locally changed file wins and is uploaded again (or becomes a
conflict copy); directories are deleted only when everything in them is
unchanged and known. Engine tests for each case.
**Before (2026-11-30):** `TestRemoteDeleteChangeKeepsLocalEdits` (a server
delete applied through `processRemoteChange`) fails on the old engine: "a
remote delete erased an edit that exists nowhere else".
**Fix:** `applyRemoteDelete`: a file is removed only when its hash is the one
last synced; a file edited here, or new here and never synced, is kept,
logged and queued for upload again; a deleted folder loses its synced files,
keeps the rest and is removed once empty.
**After:** that test passes, with file, folder and unchanged-folder cases.

#### 6b. File names with `#`, `?` or `%` break and can overwrite each other
Sync-core · critical · verified · **fixed** (branch `revision/issue-6-sync-safety`)
`clients/sync-core/api/webdav.go:46`: `buildURL` concatenates the raw path.
`Invoice #12.pdf` and `Invoice #13.pdf` are both PUT to `/dav/<id>/Invoice `;
`100%.txt` never syncs; `a%41.txt` hits `aA.txt`.
**Fix:** escape each path segment (`url.PathEscape`), and decode server
paths. Tests with `#`, `?`, `%`, spaces and Unicode names.
**Before (2026-11-30):** `TestWebDAVKeepsFileNames` (uploads to a recording
server): `parse ".../dav/s1/100%.txt": invalid URL escape`.
**Fix:** `buildURL` escapes the share id and every path segment.
**After:** the test passes for `#`, `?`, `%`, spaces, accents, `+&=;`, and a
delete reaches the right file; the live sync pass syncs `Invoice #12.pdf`,
`Invoice #13.pdf`, `100%.txt` and `what?.txt` to a real nosd with their
contents, and no file named `Invoice ` appears.

#### 6c. Files the server can't read are reported as deleted, and clients delete the real file
Backend + sync-core · critical · reported · **fixed** (branch `revision/issue-6-sync-safety`)
`backend/nosd/pkg/sync/change_tracker.go:201-289`: an unreadable file, a
subdirectory scan error, a file over `MaxFileSize` (50 GiB) or a hash error is
skipped, and anything missing from the scan becomes a delete. Clients delete
their copy, the watcher reports the engine's own removal, and the engine sends
a WebDAV DELETE, removing the server's real file.
**Fix:** a scan error makes the change feed fail (or mark the path
"unavailable"), never "deleted"; size and exclude limits produce an explicit
"excluded" change that clients don't delete remotely; the engine ignores
watcher events caused by its own writes (see 63). Tests on both sides.
**Before (2026-11-30):** `TestChangesDoNotReportUnlistedFilesAsDeleted`: on
the old tracker an unreadable file, a file in an unreadable folder, a file
grown past the size limit and a newly excluded file were all reported deleted
and dropped from the next cursor.
**Fix:** the scan records what is present but not listed (`held`: excluded,
unreadable, too large, unhashable, a folder whose scan failed); nothing held,
or inside a held folder, is reported deleted, and it keeps its last known
version in the next cursor. With 63 (below), the engine no longer sends its
own deletes back.
**Decision:** a file over the size limit or newly excluded stays as it is on
the clients (neither updated nor deleted), rather than a new "excluded"
change type: nothing is lost, and exclusions are revisited with 81.
**After:** the test passes (a real deletion is still reported); all nosd tests
pass.

### 7. A compromised nosd can become root through nos-agent (and Docker)
Agent + packaging · critical · verified (fs/write, docker group) · **fixed** (parts 1–6, branches `revision/issue-7-agent-*`)
The agent is the privilege boundary, but several endpoints accept far more
than nosd needs:
- `/v1/fs/write` writes any file as root except passwd/shadow/group (only
  caller: two systemd timer drop-ins), follows symlinks on its `.tmp` file;
- `/v1/run` mount/umount/btrfs paths aren't cleaned (`/srv/../etc` passes),
  `-o` options aren't checked (`suid`, `dev`);
- `/v1/fstab/*` and crypttab take any text (newlines included) and remove by
  substring (`"/"` empties fstab), ignoring write errors;
- `/v1/snapshot/rollback` extracts any tarball (unvalidated `snapshot_id`) as
  root into any directory but `/`; `/v1/snapshot/create` archives any
  directory (e.g. `/etc`) into a directory nos can read, and stops any unit;
- `/v1/btrfs/snapshot` takes unvalidated `path` and `name` (`../`);
- `/v1/run` wipefs/mkfs/luksFormat accept any `/dev/*` without the in-use and
  system-disk checks;
- timezone path accepts `../` (`system.go:103`); firewall `include` echoes any
  file into its error;
- `/var/lib/nos` is owned by `nos` but holds what root acts on: kept update
  `.deb`s the revert installs, snapshot tarballs, `agent-auth.json`;
- `nos` is in the `docker` group (`nos-apps-runtime/postinst:44`): nosd can
  start a privileged container regardless of the agent.
**Fix (one pull request per bullet group):** fixed-purpose agent endpoints with
allowlisted, cleaned paths (resolved without following symlinks) and
validated arguments; disk checks in the agent; agent state in a root-only
`/var/lib/nos-agent`; Docker only through the agent (compose up/down/pull/logs
for `nos-app-*` projects), `nos` removed from the `docker` group. Agent tests
for each rejected input; the ISO and live tests for the paths that work.
**Part 1, `/v1/fs/write` and `/v1/fs/mkdir` — fixed** (branch
`revision/issue-7-agent-fs-write`, with 11 and 33).
Before (2026-11-30): confirmed in `fs_write.go` (any absolute path but
passwd/shadow/group, written as root, the `.tmp` file opened following
symlinks, chown to any owner) and `fs_mkdir.go` (any folder but `/`, `/etc`,
`/boot`, `/root`, any mode and owner). Their only callers: the schedules
handler (two timer drop-ins) and pool import (the pool's mount point).
Fix: `/v1/fs/write` is removed; `/v1/schedules/apply` writes only the two
drop-ins (see 11 and 33); `/v1/fs/mkdir` makes only a pool mount point below
/srv or /mnt, mode 0755, never through a symbolic link, no owner options; the
chown helpers nothing uses any more are gone.
After: agent tests (seven paths refused, a symlinked path refused), the
schedules tests below, all agent tests, lint clean on both platforms' builds.
**Part 2, `/v1/run`, `/v1/fstab/*`, `/v1/crypttab/*` — fixed** (branch
`revision/issue-7-agent-run`, with 52).
Before (2026-11-30): `TestRunAllowsOnlyPoolBtrfsCommands` run against the old
`run.go`: it allowed `wipefs -a /dev/sda`, `mkfs.btrfs` and `cryptsetup
luksFormat` on any device, `mount` with `suid,dev`, `umount`, and pool paths
with `..` (`/srv/../etc`). The fstab and crypttab endpoints appended any line
(newlines included) and removed by substring, ignoring write errors. Callers
left: pool import (fstab, mount, subvolumes) and pool device changes (btrfs
device/replace/balance, filesystem usage).
Fix: `/v1/run` runs only those btrfs commands; every path is a clean device
below /dev or a clean pool path below /srv or /mnt, every flag a plain flag;
a device being added to a pool (`device add`, the target of `replace start`)
must not be in use (mounted, swap, held), or the request is refused with 409.
Pool import is its own operation (52). `/v1/fstab/*` and `/v1/crypttab/*` are
removed (nothing calls them; pool create, destroy, import and mount options
edit those files themselves).
After: the new allowlist test (7 allowed, 12 refused), adding the system disk
refused, all agent tests; lint clean.
**Part 3, the snapshot operations — fixed** (branch
`revision/issue-7-agent-snapshots`, with 12, 46, 54, 56 and 119).
Before (2026-11-30): confirmed in the code: `/v1/snapshot/create` archived any
directory (e.g. `/etc`, `/root`) into `/var/lib/nos/snapshots` (owned by
nos, archives 0664) and stopped any unit named in `stop_services`;
`/v1/snapshot/rollback` took any path but `/` and an unchecked snapshot id
(`../`), and extracted the archive as root; `/v1/btrfs/snapshot` took any
path and a name with `../`; `/v1/snapshot/prune` deleted all but the newest
entries of any `.snapshots` folder; and nosd's restore asked the agent to
stop nosd, nos-agent and Caddy for every path (119).
Fix: one set of rules (`snapshot_policy.go`): tar snapshots of `/etc/nos`
only; btrfs snapshots of clean pool paths below /srv or /mnt, never through a
symbolic link; snapshot ids in the agent's own format; a restore may stop
only smbd, nmbd, nfs-server, docker or `nos-app@<id>`. Create, list, delete
and rollback all apply them. Tar archives live in nos-agent's root-only state
folder (`/var/lib/nos-agent/snapshots`, `StateDirectory=` mode 0700), each
0600 (they hold the secret key). `/v1/btrfs/snapshot` and `/v1/snapshot/prune`
are removed (the pool snapshot route uses `/v1/snapshot/create`; nothing
called prune; its unpackaged units, which called `/usr/sbin/curl`, are gone
too). Snapshot commands run with a 10-minute deadline.
Decisions: archives made before this change (in `/var/lib/nos/snapshots`) are
not moved: no release has shipped, so no install has any. A btrfs restore
works in place (12, below).
After: agent tests (tar create 0600 in the state folder; tar rollback: content
back, a file made later gone, the pre-rollback archive kept outside the
folder, nothing left beside it; invalid ids, paths and types refused); nosd
tests; the storage end-to-end pass restores a real btrfs subvolume (below).
**Part 4, the timezone and the firewall — fixed** (branch
`revision/issue-7-agent-system`, with 49).
Before (2026-11-30): confirmed in the code: `set_timezone` joined any string
onto `/usr/share/zoneinfo` (`../../../etc/shadow` passed its `Stat`) and its
fallback pointed `/etc/localtime` there; `/v1/firewall/apply` ran any nft
script whose only check was no backticks and no `$(`: `include "/etc/shadow"`
made `nft -c` print the file's lines in its error, returned to nosd, and
`flush ruleset` or another table's rules went through too.
Fix: a timezone is a zoneinfo name (letters, digits, `_+-`, up to three
parts) whose file, symbolic links resolved, is a regular file inside
`/usr/share/zoneinfo`. A firewall script may change `table inet nos` only (what
nosd's firewall renders): `include`, `flush ruleset` and any statement naming
another table are refused before nft runs (quoted rule comments don't count).
The method is checked and the JSON must decode; the script file is written
atomically (0600).
After: agent tests (four timezone names accepted, eight refused, a symbolic
link out of zoneinfo included; nosd's rendered script applied and saved; seven
scripts reaching outside table inet nos refused with nft never run).
**Part 5, state root acts on — fixed** (branch `revision/issue-7-agent-state`,
with 41 and 58).
Before (2026-11-30): confirmed in the code: the update revert installs the
kept `.deb`s from `/var/lib/nos/update-debs` as root, and `/var/lib/nos`
belongs to the nos user (nosd could swap a package in); the agent wrote
`/var/lib/nos/agent-auth.json` as root on every start (registration, 41).
Fix: the kept packages live in nos-agent's root-only state folder
(`/var/lib/nos-agent/update-debs`, with the snapshot archives from part 3).
Agent registration is removed on both sides (below).
After: agent and nosd tests, lint clean; the ISO update test keeps and
reinstalls the previous packages from the new folder (CI now runs it for
this change, 58).
**Part 6, Docker — fixed** (branch `revision/issue-7-agent-docker`).
Before (2026-11-30): confirmed: `nos-apps-runtime`'s postinst added nos to the
docker group, and nosd used it directly: `docker compose logs` (recent and
followed), the helper's `app-status` and `compose-ps` (status and health),
`docker --version` (About). The docker group is root by another name.
Fix: nos-agent's app operations `status`, `ps` and `logs` (container name,
tail and timestamps checked, output capped at 1 MiB) and `/v1/apps/logs`,
which follows the logs and streams them over its socket while nosd's request
lasts; nosd's lifecycle, health monitor and logs use them; the About page reads
Docker's version with `dpkg-query`. The postinst no longer adds nos to the
docker group and takes it out on upgrade. The nos-app@ units still run
compose with `Group=docker`; they are started by nos-agent.
Decision: the console administrator stays in the docker group (the installer
adds them): that account already has sudo.
After: agent tests (the three operations' commands, refused container names,
`--follow`); all nosd tests; the live apps pass installs whoami (status
through the agent), reads its recent logs and the live stream.

### 8. ZFS and Docker decisions not carried out
Packaging + docs · high · verified · **fixed** (branch `revision/issue-8-docker-zfs`)
The ISO installs `docker.io`/`docker-compose` and no ZFS; no code supports
ZFS; `auto/config` (which lists docker-ce and ZFS) is effectively dead;
`nos-apps-runtime` postinst runs `apt-get install docker-ce` inside dpkg (fails
on the lock) and an unguarded `apt-get update` that can fail configure;
`setup-docker-repo.sh` adds Docker's repository; `build.sh:102` sets
`LB_SECURITY=false`.
**Resolution per D-1 and D-2:** keep Debian's `docker.io` + `docker-compose`
(v2) and make every call `docker compose`; remove the docker-ce code paths,
`setup-docker-repo.sh`, the apt calls in postinst and the dead `auto/config`
lists; enable the security archive in the build; remove ZFS from README,
`docs/installer.md` and the plan, and put it on the post-v1 roadmap.
**Before (2026-11-30):** confirmed: `nos-apps-runtime` depended on `docker-ce |
docker.io` and ran `apt-get install docker-ce` (with Docker's repository)
inside its postinst; `auto/config` (docker-ce, ZFS) is made executable only
after `lb config` ran, so it never did; `LB_SECURITY=false` built the image
without Debian's security updates; the README and the installer guide promised
ZFS.
**Fix:** `nos-apps-runtime` depends on `docker.io`, `docker-cli` and
`docker-compose (>= 2)`; the postinst installs nothing and adds no repository;
`setup-docker-repo.sh` and `auto/config` are removed; the image is built with
`trixie-security` as a chroot archive (live-build's own security mirror stays
off: it used the old suite name); the README and `docs/installer.md` say pools
are Btrfs and ZFS comes after 1.0. The live test image uses the same Debian
packages, and its `systemctl` stand-in runs app units as the unit does
(`User=nos`, `Group=docker`, the user's home): nos is no longer in the docker
group (7 part 6).
**Found on the way:** Debian 13's `docker.io` only recommends `docker-cli`, the
`docker` command itself; with recommends off there is no `docker` at all. It is
a dependency now, and on the ISO's list.
**After:** the live apps pass on Debian's Docker 26.1 and Compose v2: whoami
installs, runs, answers, and its logs come through; the ISO build and install
test (which installs an app before the update) run in this PR's CI.

---

## B. Also found by the reviews

### 9. Unauthenticated recovery endpoint can wipe all users
Backend · critical · reported · **fixed** (branch `revision/issue-9-recovery`)
`routes_recovery.go:107`: `POST /api/v1/setup/recover` needs no auth and isn't
gated by recovery mode; with `delete_users:true` it removes `users.json`. The
new setup code is written world-readable to `/run/nos/firstboot.issue`
(file 0644, dir 0755). Any local process can wipe users, read the code and
become admin. **Fix:** available only in recovery mode (booted with the
recovery flag, or a file only root can create through the console), the code
file readable only by root and the console's getty path; tests.
**Before (2026-11-30):** `TestSetupRecoverOnlyInRecoveryMode`: on the old code
a request from this machine (no proxy headers) to `/api/v1/setup/recover` with
`delete_users` answered 200 and deleted `users.json`, recovery mode off. The
console banner with the setup code was written 0644. The recovery guide said
the kernel argument `nos.recovery=1` enables recovery mode; nosd never read it.
**Fix:** the endpoint is registered only in recovery mode, which is on with the
kernel argument `nos.recovery=1` (now read from `/proc/cmdline`; typing it at
the boot menu needs the console) or `NOS_RECOVERY=1` for nosd (needs root). The
banner is written 0600 (nosd owns it; the login prompt reads it as root). The
first-boot and recovery guides say so.
**After:** the test passes (outside recovery mode the request fails and the
users stay; in recovery mode it works); the forged-localhost test still gets
403 in recovery mode; `TestRecoveryModeFromTheKernelCommandLine` (four command
lines); `TestBannerIsPrivate` (0600); all server tests; lint clean.

### 10. Non-admins can read app secrets
Backend · high · reported · **fixed** (branch `revision/issue-10-app-secrets`)
`GET /api/v1/apps/installed` and `/apps/{id}` return install params as given,
including `NEXTCLOUD_ADMIN_PASSWORD`, `POSTGRES_PASSWORD`, `REDIS_PASSWORD`;
`/apps/{id}/logs` is open to non-admins. **Fix:** params marked secret in the
app schema are never returned (shown as set/not set); logs admin-only.
**Before (2026-11-30):** confirmed in `apps_handler.go` and `routes_apps.go`:
`GET /api/v1/apps/installed` and `/apps/{id}` returned the stored install
params as given (Nextcloud's admin, Postgres and Redis passwords), to every
signed-in user, and the Apps page printed them; `/apps/{id}/logs` had no
admin check.
**Fix:** the API leaves out every secret param, for administrators too (the
upgrade merges the stored params on the server and never needs them back):
those the app's schema marks `"format": "password"` or `writeOnly`, and any
named like a password, secret, token or key; it lists the names of the
secrets that are set in `secret_params`, and the Apps page shows "Set but not
shown: …". App logs are for administrators only.
**After:** `TestWithoutSecrets` (three kinds of secret left out, ordinary
params kept, the set ones named, the stored params unchanged, an app without
secrets unchanged); `TestAppLogsAreForAdministrators` (a user gets 403); all
nosd tests; lint clean; web type check and UI check clean.

### 11. Schedules API served by an in-memory mock
Backend · high · reported · **fixed** (branch `revision/issue-7-agent-fs-write`)
`routes_services.go:38` mounts `SchedulesHandler` (made-up entries, no admin
check, unsynchronised slice, nothing persisted) over the real handlers
registered in `routes_storage.go:121-122`. **Fix:** remove the mock; the real
handlers serve `/api/v1/schedules`; the Settings → Schedules page uses their
shape. Combined with 33 (drop-ins without reset or daemon-reload).
The route walk listed its routes in `openIssues`; this fix removed them.
**Before (2026-11-30):** `TestSchedulesAreServedAndApplied`: as an admin,
`GET /api/v1/schedules` answered the stand-in's list
(`schedule-smart-1`/`main-pool`), not `{smartScan, btrfsScrub}`.
**Fix:** the stand-in (`schedules_handler.go`) and its mount are removed; the
real handlers answer. Saving validates the calendars, asks nos-agent to put
them in force, and saves only then (the page used to say "saved" for a
schedule that wasn't running).
**After:** the test passes (the real shape; saving calls
`/v1/schedules/apply` with both calendars, never `/v1/fs/write`; a user gets
403); the ISO update test saves schedules on the real system (200) and an
invalid calendar is refused.

### 12. Backup restores fail (btrfs rollback)
Agent · high · reported · **fixed** (branch `revision/issue-7-agent-snapshots`)
`snapshot_rollback.go:72-104` creates `.rollback/current-*` and `tmp-restore-*`
inside the subvolume it then deletes (which also holds `.snapshots/*`), so the
delete fails with ENOTEMPTY; if it succeeded it would delete the restore too.
The failure to snapshot current state is ignored; the test turns failure into
`t.Skip`, and CI runs agent tests as non-root. **Fix:** restore next to the
subvolume (in the pool's top level), swap by rename, keep the previous state
as a snapshot; run the rollback test as root in CI (container with a loop
device, like the storage E2E) and in the storage E2E.
**Before (2026-11-30):** confirmed in the code and on real btrfs in the live
container: a subvolume holding snapshots in `.snapshots` can't be deleted
("Directory not empty"), which the old rollback tried first. Its test turned
the failure into a skip, and CI ran it without root.
**Fix:** the restore works in place: the current state becomes a read-only
`<time>-pre-rollback` snapshot, the subvolume's contents except `.snapshots`
are removed, and the snapshot's are copied back with `cp -a --reflink=auto`
(shared blocks on btrfs: no time, no space). The subvolume, its snapshots and
its mounts stay. A subvolume holding other subvolumes is refused before
anything is removed.
**Decision:** not a swap of subvolumes. Tried on real btrfs first: a folder
can't be renamed across subvolumes ("invalid cross-device link") and btrfs
won't rename a read-only snapshot ("Read-only file system"), so a swapped-in
copy can't take the existing snapshots along without making them writable,
which would spoil them as parents of incremental backups.
**After:** the storage end-to-end pass, on a real RAID1 pool: a file written,
a snapshot through the backup API, the file changed and another added, a full
restore through `/api/v1/backup/restore/apply`; the job succeeds, the file is
back, the later file is gone, the snapshot and a `-pre-rollback` one are
there, the subvolume is writable, nothing is left in the pool folder.

### 13. SMART: the self-test only pretends, and readings come back empty
Web + backend · high · reported · **fixed** (branch `revision/issue-13-smart`)
`web/src/pages/health/DiskHealth.tsx:190-201` simulates a test; the real
`POST /v1/smart/test/{device}` is never called. `disks/lsblk.go:94` and
`pkg/monitor/collector.go:304` run `smartctl` as `nos` with `PrivateDevices`, so
SMART fields and metrics are always empty. `POST /health/smart/scan` says
"started" and does nothing. **Fix:** all SMART reads and tests through the agent;
the UI starts a real test and shows its progress and result (feature F-2).
The route walk listed its route in `openIssues`; this fix removed it.
**Before (2026-11-30):** confirmed: the page's self-test only set a timer;
`disks.SmartSummaryFor` and the metrics collector ran `smartctl` as nos
(always empty); `/health/smart/scan` answered "started" and did nothing.
Worse than reported: `/api/v1/health/disks`, which the Disk Health page reads,
listed mounted partitions, not disks, with SMART hard-coded "passed" and model
"Unknown": every disk looked healthy whatever it reported. The web client sent
`{type}` for a test while nosd reads `test_type`, so every test would have run
short. The agent's SMART device check accepted `/dev/../etc/x`.
**Fix:** every SMART read goes through nos-agent (`/v1/smart`): the disk list,
the health alerts, the metrics collector (`SetSmartSource`). `/health/disks`
lists the physical disks with model, serial, temperature and SMART; the state
is critical on a failed drive or media errors, warning on reallocated sectors
or above 55 °C, healthy when SMART passed, and unknown without SMART data
(never healthy). The page starts a real self-test (`test_type` sent) and
follows it until the drive reports it done, then reads the disks again. The
`/health/smart/scan` stub is removed (the real `/smart/scan` stays). The
agent's device check is the clean-path one.
**After:** `TestDiskHealthState` (six cases, no SMART never "passed"); all
nosd and agent tests; lint clean; web type check clean; the live walk opens
the Disk Health page (loop devices have no SMART: "unknown"). A run on real
disks is on the hardware list (23).

### 14. Live app logs never stream; dashboard and Updates break after a stream error
Web · high · reported · **fixed** (branch `revision/issue-14-streams`)
- `AppDetails.tsx:101-133` opens a WebSocket; nosd serves SSE
  (`apps_handler.go:306-325`); falls back to one fetch; leaves `console.log`.
- `use-system-vitals.ts:138-153` falls back to polling with wrong field names
  (`cpuPct`, `memUsed`… vs `cpu`, `memory.used`, `uptimeSec`), forever after any
  SSE error; the probe opens a second EventSource on every mount.
- `api/updates.ts:62-65` closes the stream on its first error; nosd restarts
  at the end of an update or rollback, so the page stays busy; the unmount
  cleanup closes the wrong (always null) stream.
**Fix:** one SSE helper with reconnect and a polling fallback that uses the
real shapes; tests with a mock server that drops the stream.
**Before (2026-11-30):** confirmed in the code: `streamLogs` opened a WebSocket
(nosd serves server-sent events), so live logs fell back to one fetch; the
vitals fallback read `cpuPct`/`memUsed`/`uptime` from `/v1/health/system`,
which sends `cpu`/`memory.used`/`uptimeSec`, and after any stream error it
polled for good, after a probe that opened a second stream on every mount;
`streamProgress` closed on the first error (nosd restarts at the end of an
update or rollback), and the page's cleanup closed a state variable that was
always null.
**Fix:** app logs use an EventSource (a reconnect starts the list over, nosd's
own "error" event is shown, connection errors are retried); the vitals hook
always opens the stream, polls `/v1/health/system` every 5 s only while the
stream is down, and maps each answer by its real fields; the update stream
stays open across nosd's restart and reads the progress once on every
(re)connect; the page closes it through a ref.
**After:** the mapping test (both shapes); all web tests; type check and UI
check clean; the live apps pass checks the log stream nosd serves (#36).

### 15. "End-to-end encryption" encrypts nothing
Backend + web + docs · critical (false security claim) · reported · **fixed for now** (branch `revision/issue-15-encryption-claims`); the feature is F-1
`encryption_handler.go`: nothing encrypts files (`GetEncryptor` never called);
status hard-codes `RecoveryKeyExists:true`; disable and rotate only log;
unsynchronised state; no rate limit on unlock; no admin check.
`SyncEncryption.tsx:228-230` and `docs/sync/security.md:120-124` promise
client-side encryption. **Per D-3 and D-7:** hide the page and correct the docs
now; build real client-side encryption (feature F-1), then bring them back.
The route walk listed its routes in `openIssues`; this fix removed them.
**Before (2026-11-30):** confirmed in `encryption_handler.go` (a key made on
the server, nothing encrypted, disable and rotate only logged, no admin check;
the route walk in 4 found seven of its routes open to any user), the Sync
Encryption page ("End-to-end… client-side encryption"), the sync settings page
("End-to-end encryption" for what is TLS), `docs/sync/security.md` ("keys never
leave the client", "server stores encrypted blobs only") and
`docs/sync/overview.md` (phase 4 "end-to-end encryption").
**Fix (per D-3 and D-7):** the placeholder API is no longer mounted and its
handler is removed (nothing called it but the page); the page, its route and
its API client are removed; the settings page says "Encrypted connections:
HTTPS, only this server's key; files stored unencrypted on the server"; the
docs say client-side encryption is not available yet and planned for 1.0. The
crypto package stays for F-1 to evaluate (16).
**After:** the route walk without the encryption exceptions; all nosd and web
tests; lint and type check clean; OpenAPI regenerated; the UI path check
passes. F-1 builds the real feature and brings the page back.

### 16. About 5,000 lines of dead or duplicate code in nosd
Backend · medium · reported · **fixed** (branches `revision/issue-16-dead-code` and `-2`); realtime goes with 25, crypto with F-1
Unused: `pkg/webhooks` (~855 lines), `pkg/firewall` (tests only; 16 files keep
a commented import), `internal/storage/` (one integration test),
`pkg/sync/realtime` (~1,400, see 25), agent registration (41).
`pkg/sync/crypto` (920) is reused or replaced by F-1. Parallel implementations:
SMART (4), monitoring (`/monitoring/*` and `/monitor/*`), lsblk (2), route
aliases (`/system/*` registered twice, `/network`, `/telemetry`,
`/devices` vs `/storage/devices`), unused `/auth/verify-totp`.
**Fix:** delete what nothing uses; one implementation each, the others
redirected or removed (with the UI moved first).
**Before (2026-11-30):** each checked with the imports and the web client's
callers: `pkg/webhooks` imported nowhere; `pkg/firewall` only by its own test
(15 commented imports); the `devdevice` test ran no nOS code; every
`/system` route also served under `/system/*/` (the handler's own router
mounted at `/`), and `/system/network/*` and `/system/telemetry/*` beside the
`/network` and `/telemetry` the UI calls; `/auth/verify-totp`,
`/monitoring/{logs,events,alerts,services}`, `/health/smart`,
`/health/smart/{summary,{device}}` and `/storage/devices` with no caller (the
web client's `verifyTotp`, `health`, `monitoring` and `devices` groups were
never used).
**Fix, part 1:** all of the above removed, with the handlers they left unused
(about 1,800 lines). The route walk and the client's group test follow.
**After, part 1:** all nosd and web tests; lint (no unused code) and the type
check clean; OpenAPI regenerated; the UI path check passes.
**Part 2, before:** `/api/v1/devices` (the pool wizard's disk list) read
lsblk through its own parser (`internal/storage/blk`): through the agent's
`/v1/storage/lsblk`, else with `-O` and `-o` together, which lsblk refuses,
and it checked btrfs membership with `btrfs filesystem show`, which needs
root. `/monitoring/system` copied `/health/system` for the Monitoring page.
**Part 2, fix:** the disk list comes from `disks.Collect` (now with the
removable flag), filtered by `candidateDevices` (whole fixed disks of 8 GiB
or more; btrfs and LUKS from lsblk's filesystem type); `internal/storage/blk`
and the agent's lsblk endpoint are removed. The Monitoring page reads
`/health/system`; `/monitoring/system` and the rest of its file are removed
(the systemd helpers left are `systemd_helpers.go`).
**Decision:** `/monitor/*` stays: its alert rules, channels and events are the
backend of F-11 (the bell reads its events today), and its time series feed
the monitoring charts; F-11 gives them their UI. SMART has one path left
(`/smart/*` per device, `/health/disks` for the list).
**Part 2, after:** the candidate test (types, sizes, removable, filesystems);
all nosd, agent and web tests; lint clean in both Go modules; type check;
OpenAPI regenerated; the UI path check passes.

### 17. Docs that claim what isn't there
Docs · high · verified (by the docs review) · **fixed** (branch `revision/issue-17-docs`), except the release checklist (24)
- README: ZFS (`:9`, `:45`), Plex/Immich in the catalog (`:47`; it has whoami,
  nextcloud, jellyfin, code-server, n8n, nai), "OpenAPI client" (`:57`),
  snapshot timers (`:60`), `snapshots.yaml`/tarball/`index.json`/N=5
  (`:140-143`; retention is 3 in `/etc/nos/update/config.json`), ISO file name
  (`:158`), Secure Boot statement contradicting `docs/installer.md:132`
  (`:160`), the 2024 "what's new" (`:11`, `:15-21`).
- `docs/sync/overview.md`: iOS apps and store listings (`:3`, `:7`, `:86-87`),
  selective sync (`:13`), phases 2–4 marked complete (`:156-174`).
- `docs/sync/security.md:120-124`: client-side encryption.
- `docs/sync/troubleshooting.md:212`: "Selective Sync" settings.
- `docs/backup.md:11-12`, `:149`: rclone cloud sync, file-level restore.
- `docs/networking.md:57`, `:62`, `:262-269`: DNS-01 with Cloudflare/Route53.
- `docs/admin/login-and-sessions.md:26`: audit-logged actions.
- `docs/installer.md:134`: ZFS and Secure Boot guidance.
- `docs/dev/api.md:20`: the deleted `web/src/api/schema.ts`.
- `docs/dev/revision-plan.md`: Phase 4 "can't downgrade, no repository" (done
  in #16/#23); Phase 7 "macOS isn't built" (CI builds it); Phase 1 has no
  Status; the Phase 1 → Phase 6 items aren't in Phase 6's Status.
- `NAI_INTEGRATION.md` says "delete once done".
- `RELEASE-CHECKLIST-V1.md`: ticked items that aren't true (boot under 90 s,
  N-1 → N with a real previous release, Dependabot, coverage, GPG-signed
  packages, all six performance items, the release artefacts).
**Fix per D-7:** correct each now (the feature isn't there yet), rewrite when
the feature from section D ships; the checklist rewritten against what CI
actually tests.
**Before (2026-11-30):** each claim re-read in its file (the list above).
**Fix:** per D-7, each says what is true today and that the rest is planned for
1.0: the README (no ZFS, the real catalog, the REST API, maintenance timers,
how updates and rollback really work, the ISO name, Secure Boot as in the
installer guide, no 2024 "what's new"; the status points at this plan); the
sync overview (desktop sync and a browse-only Android app, no iOS or store
listings, downloads from the release, a roadmap that points here); the sync
troubleshooting (no selective sync, no iOS section); the sync security guide
(15); backups (SSH replication and full restores; rclone and single-file
restore not yet, with the manual way); networking (DNS-01 not yet); sessions
(no audit log yet); the API guide (types written by hand, schemas planned);
the revision plan (status, updates since phase 4, macOS built).
**Decisions:** `NAI_INTEGRATION.md` stays: part of its work (scoped API tokens
for services, 18/F-3) isn't done. `RELEASE-CHECKLIST-V1.md` is rewritten with
the release work (24), not here.
**After:** the docs site builds with `--strict` in this PR's CI.

---

## C. Still missing for v1.0

### 18. Scoped API tokens for services (nAI)
Backend + web · high · **fixed** (branch `revision/issue-18-api-tokens`) · feature F-3, built per D-8.
**Before (2026-11-30):** only device (sync) and setup tokens; nAI would have
had to sign in with a password. `nosctl token list/create/delete` called
`/api/v1/tokens`, which nosd didn't serve.
**Fix:** `internal/apitokens` (made, listed, revoked; SHA-256 only; expiry;
last use and address noted at most once a minute); `withAPIToken` signs a
bearer `nos_at_` request in as the administrator who made it, after finding
the route chi would pick and its scope in `tokenScopeFor`; anything else is
403, a demoted or deleted maker 401; `requireCSRF` lets token requests by;
`/api/v1/tokens` (admins with a session); Settings → API tokens (name, access
per area, expiry; the value shown once with a copy button; list with last use
and revoke); `docs/admin/api-tokens.md`; `nos_client_contract.json`; the
`nosctl` scope help.
**After:** the store tests (no secret on disk, 0600, expiry, bad input); the
server tests: `shares:read` lists shares and gets 403 on a share change,
pools, apps, users, tokens, sign-in, network, updates and an unknown route,
401 with a wrong or revoked token; a write scope needs no CSRF; only
administrators make tokens; every route has a token rule and none of
sign-in, users, groups, tokens, setup, network, updates, recovery, support,
sync or the system settings is open to one. Live (`ONLY=tokens
scripts/live-ui/run.sh`, new): the same against the real nosd, the file 0600
without the token, the list showing the last use and no hash. The page walk
opens the new page (it walks every route in App.tsx).
**Security review (2026-11-30, a separate reviewer on the diff):** it found no
way into a closed area and no CSRF bypass (path, case, dot-segment, method and
session-plus-token tricks were tried). It found one bug: an encoded slash
(`/pools/a%2fsnapshots`) matched the snapshots scope while chi routed it to the
pool's details. A `snapshots:read` token could read a pool. Token requests with
an encoded path are now refused (`token.path`); the test failed before this fix
and passes after. Its other findings are also fixed. A bad token cost a file
read under the lock; the tokens are now kept in memory (nosd is the only
writer). The last use is written at most once a minute per token, whatever the
address, and a failed write is not retried on every request. The doc says
what "read and change" allows for pools (destroy, import), shares (SMB
passwords) and health (service restarts, alert webhooks).

### 19. Mobile file sync and the iOS app
Mobile · high · **fixed**: F-4 (branch `revision/issue-19-mobile-sync`, #48) and F-5 (branch `revision/issue-19-ios`, #49), merged 2026-11-30 13:55 and 13:56 after the nithron-site session approved the screens (Thiago gave it the UI sign-off that day).
**Before (2026-11-30):** the Android app browsed shares only; its README and
the guides said it didn't sync files. The sync decisions lived inside
sync-core's engine, so nothing could share them.
**Fix, F-4 (per D-9):**
- **One decision:** `engine.Decide` in sync-core, tested with
  `testdata/decisions.json`, with the engine now using it; a Kotlin port
  checked against the same file.
- **Native pieces** (`android/.../offline`):
  - a credential store sealed with a Keystore key, the one copy of the
    pairing, with one guarded refresh for the app and the jobs (the app's
    pairing moves there from the keychain);
  - the pin store;
  - the sync pass: download, upload, conflict copy named as sync-core names
    it, delete only what is unchanged here, pinned folders including new
    files;
  - `NosApi`, through the pinned-key client (metadata hashes, PROPFIND,
    streamed transfers, folders made on 409);
  - WorkManager jobs every 15 minutes and on Sync now;
  - camera upload by month, from what is taken after it is turned on, Wi-Fi
    only by default, never deleting;
  - a file provider for opening a copy in another app.
- **Screens, per the nithron-site direction:** the Files two-way switch,
  Keep on this phone, On this phone, and Camera upload.
- **Docs and CI:** the guides; an emulator step in CI.
**After:**
- JVM tests:
  - the shared vectors;
  - the pass, with a fake nOS: follows the NAS, uploads, conflict,
    deleted-on-NAS both ways, pinned folder and whole share, a missing copy
    downloaded again, nOS down;
  - the credential store: sealed, one refresh, refused refresh;
  - the dav paths and PROPFIND parsing.
- JS tests: the pairing moved to the native store, refresh through it, end
  of session.
- Emulator, the done-when (`:app:connectedDebugAndroidTest`, API 34):
  - a pinned folder downloaded with its subfolder, a NAS change followed, a
    phone change uploaded;
  - a new photo in MediaStore uploaded to `Camera/YYYY/MM`, not sent twice.
- sync-core tests with the race detector.
**Fix, F-5:**
- **The iOS project** (React Native 0.76's, NithronSync, `com.nithron.sync`).
- **Its native side, the `NosNative` pod:**
  - `NosPins`: the pinned key, as the SHA-256 of the certificate's SPKI, the
    same as Android. It is applied to React Native's fetch by
    `NosHTTPRequestHandler`, which the AppDelegate puts first in
    RCTNetworking, and to the background sync's URLSession. Redirects are
    not followed.
  - The pairing in the Keychain (this device only, after first unlock), with
    one guarded refresh.
  - `NosOffline`, the shared Swift logic: the decision, the pin store (the
    Android format), the pass, the SPKI parser and the PROPFIND parser.
  - Camera upload from Photos (by month, Wi-Fi only by default).
  - A `BGAppRefreshTask` and Sync now.
  - The `NosSync` and `NosPinning` modules, the same as Android's.
- **Bundle and permissions:** the Nithron faces ship in the pod; Info.plist
  asks only for the camera (QR code), photos (camera upload) and the local
  network.
**After, F-5:** the `NosOffline` tests (vectors, pass, pins against
openssl's SPKI of an EC and an RSA certificate, PROPFIND) pass in `swift:6.0`
and on an iOS simulator in CI; CI builds the app for the simulator, unsigned
(signing is F-6). Done-when met.

**Identity review (2026-11-30):** Thiago saw the first captures and found
the switches, the file icons, the faces and some pixel marks off the
identity. The nithron-site session reviewed them against DESIGN-V3, and
the screens now follow its answers:
- **Switches:** the identity's switch (§8): a frame with a 1 px edge and
  8 px corners holding worded options in mono, the chosen one filled with
  ink; no knob, no animation, 48 dp high (`Choice`, `OnOff`). It replaces
  React Native's `Switch` everywhere, and the same frame, full width, is
  the Files "All files | On this phone" choice.
- **Icons:** none in file and folder rows, none on the tab bar (words only
  until icon round 3); the phone icon is gone. Buttons keep shared pixel
  icons on whole device pixels.
- **Faces:** sans for words, field labels included; mono for data (sizes,
  dates, paths, counts, Off and On). Dates read `2026-11-30 10:23`.
- **Rows and copy:** no remove button on "On this phone" rows (a file
  comes off the phone from its own screen); "Try again" only on a failed
  row. The pin state is the Keep row's description, not a row of its own.
  Camera upload's switch is "Upload new photos and videos"; the share is a
  choice list with the `check` icon; "1 photo or video". "Delete from the
  NAS" is last, below the hairline, a line button, confirmed first.
- **Icons on whole pixels:** the site's two-colour check of the first
  rework failed: every icon edge had a one-pixel grey fringe (17 to 21
  colours in an icon's box). react-native-svg always smooths its shapes
  and ignores `crispEdges`. Icons are now drawn as their cells: each
  outline of the shared set is filled into whole cells by SVG's own
  nonzero rule (`theme/pixelCells.ts`, checked against every icon's area),
  and the cells are laid out as rectangles on whole device pixels.
  `react-native-svg` is gone. In the second captures every icon box holds
  exactly two colours, in both themes (back, chevron, delete, check,
  refresh, sync, the conflict mark).
- **Headings:** a group heading (Camera upload, Device) is sans at the
  label size and 560, in ink, above the field labels in ink-2. The file
  screen has no "File" heading; its title says which file.
- **Found while capturing:** a conflict was marked, then cleared by the
  next sync pass before anyone saw it. A conflict now stays marked until
  the file changes again (JVM test: a pass with nothing new keeps it, a
  change clears it).

Light and dark captures at the emulator's own pixels (1080 × 2400) went to
the site session and to Thiago's status page.
The iOS pass (`NosOffline`) keeps a conflict marked in the same way,
tested the same way.
**Still to do:**
- Thiago's word on the reworked screens (D-6) before #48 and #49 merge.
- Before merging #48, retarget #49 to main.

### 20. Signed builds and signed release files
CI + clients · high · **in part fixed** (branch `revision/issue-20-signing`); the rest waits for Thiago's keys · feature F-6.
**Before (2026-11-30):** `sign-and-sbom` made SHA256SUMS and SBOMs but
signed nothing ("Signing is not set up yet"), and `upload-release-assets`
attached neither of them, nor the ISO itself (only zips); the Android release
build was never made in CI; nothing for Windows, macOS or iOS signing.
**Fix:**
- **Checksums:** SHA256SUMS (file names only, so `sha256sum -c` works) is
  clearsigned with the archive key APT already trusts (`SHA256SUMS.asc`, a
  release fails without the key). The ISO, SHA256SUMS, SHA256SUMS.asc and
  the SBOMs are attached to the release beside the zips.
- **Android:** `sign-clients` builds the release APK signed with
  `ANDROID_KEYSTORE_*` (`scripts/release/android-release.sh`, checked with
  apksigner) and attaches it.
- **Windows, macOS, iOS:** each says "not set" and skips until its secrets
  exist.
- `docs/dev/signing.md`: what is signed, how to check, the secret names, and
  how to make the Android key.
**After:** the signing commands run against the real archive key in a
throwaway GnuPG home ("Good signature"); the published
`nos-archive-keyring.asc` is that key; the Android script built a release APK
signed with a throwaway key and apksigner verified it (then deleted).
**Decision:** the Android release key is the app's identity for good, so I
did not make it: Thiago makes it and keeps it offline (signing.md has the
command), like the archive key.
**Waiting for Thiago:** the Android keystore secrets, a Windows code-signing
certificate, and the Apple developer account.

### 21. Audit log, quotas and data export
Backend + web · high · **in progress**: F-7 (audit log, #51, D-10) and F-8 (quotas, #52, D-11) merged; F-9 (export and import, #53, D-12) built · features F-7, F-8, F-9.
**Before (2026-11-30):** no audit log; the sessions doc said there was one
(fixed in 17 to "not available yet").
**Fix, F-7:**
- **`internal/audit`:** JSON lines, each entry with the SHA-256 of the one
  before. Rotated at 8 MB (the sequence number in the name), files older than
  the retention pruned at rotation and at startup, details capped at 2 KB.
  `Verify` finds an edit or a removal.
- **`withAudit` middleware:** every change with a session or an API token
  (actor, via, address, the route from the route table and its parameters,
  the status), plus sign-ins (the name tried, through a note the handler
  fills), setup and recovery. Refresh calls and sync devices' own calls are
  left out.
- **`/api/v1/audit`** (list, export as CSV or JSON lines, verify, retention):
  admins with a session, no token.
- **Elsewhere:** the support bundle carries the log; Settings → Audit log
  (search, older entries, export, the chain check, retention);
  `docs/admin/audit-log.md`.
**After, F-7:**
- The done-when: the route-table test calls every changing route (180 and
  more) as a user they refuse and finds the entry for each, named by its
  route.
- Sign-ins are logged with the name tried, failures marked, the address
  kept. A token's change says which token. A token can't read the log.
  `/audit/verify` says whole.
- The package tests: the chain across restarts and rotation, an edit and a
  deletion found where they are, retention pruning, search and paging.
- All nosd and web tests pass, lint and the type check are clean, and the
  path check passes.
**Fix, F-8:**
- **The share:** `quota_bytes` (0 is no limit; 1 MiB to 1 EiB).
- **nos-agent:** sets or lifts the subvolume's qgroup limit when shares are
  applied, turning quotas on for the pool the first time (simple, else full).
  A plain folder gets a warning. `GET /v1/shares/usage?path=` reads `btrfs
  qgroup show -reF --raw`.
- **nosd:** `GET /api/v1/shares/{name}/usage`.
- **The share form:** a Quota field in GiB, and the usage when editing.
- **Docs:** `docs/admin/shares.md`.
**After, F-8:**
- The done-when, live: the storage pass (`ONLY=storage`) mounts a Btrfs disk
  on `/srv/shares`, makes a share with a 32 MiB quota through the API, finds
  the limit on its subvolume, and a 48 MiB write fails. Usage reports
  `{"quota":true,"used":33308672,"limit":33554432}`.
- Agent tests: quotas turned on, then the limit, the limit lifted, a plain
  folder warned, validation, and parsing `qgroup show`.
- nosd test: the quota reaches the agent, usage comes back, 0 lifts the
  limit, and 1000 bytes is refused.
- All nosd, agent and web tests pass, and lint and the path check are clean.
**Fix, F-9:**
- **Export:** `GET /api/v1/system/export` builds a `nos-config` version 1
  file from each section's own API: users (name and roles), groups, shares
  (no id, path or dates), schedules, hostname, time zone, NTP, policy,
  appearance, and apps (their parameters already without secrets).
- **Import:** `POST /api/v1/system/import`, with `dry_run=1` for a preview,
  replays the API as the importing admin, through the router with their
  cookies and CSRF token: users, groups, shares, schedules, system, policy,
  appearance, apps. An existing group or share is updated; an existing user
  is left alone; a new user gets a random password, returned once.
- Settings → Export and import (export, a preview of the import, then the
  import with the one-time passwords).
- `docs/admin/export-import.md`.
**After, F-9:**
- The done-when, live (`scripts/live-ui/config-roundtrip.sh`): settings made
  on one install (a user, a group, a share, the policy) are exported. The
  container is removed, a fresh one is set up, and the dry run changes
  nothing. The import passes: the user signs in with the one-time password,
  the share's folder exists, and the users, groups, shares, policy and
  appearance exported from the new install are those of the file. No
  password is in the file.
- In the container only, the schedules fail: it has no systemd, so
  `systemd-analyze` isn't there. The agent's message now says so; a real
  install has it.
- The router round-trip test: export, delete, import, export again, the same;
  the dry run changes nothing; the one-time password works; a user can't
  export; a token can't reach it. All nosd and web tests pass, and lint and
  the path check are clean.
**Merged with F-7 and F-8 (2026-11-30):**
- The audit log: each call an import replays has its own entry, and the
  import's entry says what it did ("created 3, updated 0, unchanged 1,
  failed 0", after "dry run: " for a preview). The router test checks both.
- Quotas travel with their shares: the export keeps each share's API record,
  `quota_bytes` included.
- The export lists users, groups, shares and apps by name, so two exports of
  the same settings are the same file. Main's user list came back in a
  different order, which the round-trip test caught.
- The token route test's "never" list gains `/api/v1/audit`.

### 22. End-to-end tests for backups, WireGuard, certificates, alerts and app lifecycle
CI · high · **fixed**: parts 1–3 (#54), the uninstall (#56, D-13), parts 4–6 (#57), part 7 (#58), and the app's reverse proxy (branch `revision/issue-22-finish`). DNS-01 is F-12's.
The ISO and live tests cover install, first boot, storage create/scrub,
shares (agent level), apps install, sync, update and rollback, and every page.
Missing: backup schedules, retention, replication over SSH and restore;
WireGuard peers (handshake between two namespaces); ACME HTTP-01 against a
local test CA (pebble) and DNS-01 (F-12); alert delivery (email to a local SMTP
sink, webhook); app stop/start/restart/upgrade/remove and its reverse proxy;
SMB and NFS access from a client on the installed system; uninstall.
**Fix:** each added to the live container or the ISO install test.
**Part 1, the app lifecycle (2026-11-30):** the live apps pass now stops
whoami (no container, no answer), starts it, restarts it (the container's
start time changes), upgrades it (to its version again, through the
pre-upgrade snapshot and the health wait), removes it without its data
(container, listing and `/srv/apps/whoami` gone), and installs it again.
Before: the upgrade failed and rolled back, because of 121. After: every
step passes (`ONLY=apps scripts/live-ui/run.sh`).
**The app's reverse proxy (2026-11-30):** with Caddy in the live image
(part 6), the apps pass also reaches whoami through Caddy at
`/apps/whoami/`, the snippet nos-agent writes when it installs an app.
Before: nothing tried the proxy. After: it answers through Caddy.
**CI reliability:** the live container's Docker pulls through Google's
Docker Hub mirror (`mirror.gcr.io`), falling back to Docker Hub. A run
failed on Docker Hub's anonymous pull limit ("toomanyrequests") on a day
of many CI runs.
**Part 2, backups (2026-11-30):** a new live pass (`ONLY=backup`).
- **Schedule and retention:** a schedule on a Btrfs subvolume every 10 s,
  keeping 2, runs on its own; after several runs 2 snapshots are left, in
  the list and on disk.
- **Replication over SSH:** to another Btrfs disk on the same machine,
  through sshd with a key the test makes and stores through the API. The
  destination test passes, the job succeeds, and the file is in the
  received subvolume.
- **The live image:** now has sshd, and a `systemd-run` stand-in whose unit
  states mirror systemd's oneshot units (activating, then active (exited)
  or failed), which `systemctl show` reports.
- **Bugs found:** 123 (schedules) and 124 (keys). Before: 500 on the
  schedule, then exit 255 on the send. After: the pass passes, twice in a
  row. (Restoring from a remote point is F-10's; the local restore is in
  the storage pass.)
**Part 3, SMB from a client (2026-11-30):** a new live pass (`ONLY=smb`).
Three users get SMB passwords through `/api/v1/smb/users`, and a share has
an owner and a reader. With smbclient (SMB3) against the container's Samba:
- the owner writes a file, which is theirs on disk;
- the reader lists and reads it, but writing is `NT_STATUS_ACCESS_DENIED`;
- a user with no access and a wrong password are refused.
The live image now runs smbd; the `systemctl` stand-in reports its state and
reloads it as nos-agent asks.
**Part 4, alert delivery (2026-11-30):** a new live pass (`ONLY=alerts`).
- **Before:** no test sent an alert anywhere; email and webhook delivery
  had never been tried against a receiver.
- **The sink:** `live-sink` (`scripts/live-ui/sink`, in the live image)
  takes SMTP and HTTP inside the container and writes what arrives to
  files. For a webhook it also checks the HMAC signature against the
  channel's secret.
- **The pass:**
  - makes an email channel and a signed webhook channel through the API;
  - checks each channel's test arrives (the mail with its To and Subject,
    the webhook signed);
  - adds a rule that is always true (memory use above 0 %, no wait). It
    fires at the next evaluation and reaches both channels, naming the
    rule, with an alert event;
  - checks one evaluation later that it wasn't sent again.
- **After:** the pass passes on the first run. Found on the way: 125.
**Part 5, WireGuard (2026-11-30):** a new live pass (`ONLY=wireguard`).
- **Before:** no test brought a tunnel up; the WireGuard tests were unit
  tests of the config files.
- **The pass:**
  - turns WireGuard on through the API;
  - adds a device and takes the client config the API hands out;
  - a peer in its own network namespace, joined to the container by a veth
    pair, brings that config up with wg-quick, as a phone would import it;
  - checks a handshake on both sides (`wg` and the API's state) and that
    nosd's API answers through the tunnel;
  - removes the device: the peer is gone from `wg0` and can't get through;
  - turns WireGuard off: `wg0` is gone.
- **The live image:** wireguard-tools, and the `systemctl` stand-in runs
  `wg-quick@wg0` as nos-agent asks: up, down, and reload by `wg syncconf`,
  which keeps the tunnel.
- **It runs in CI.** On a desktop it would make the host load the
  wireguard module, so there it runs only when that module is already
  loaded.
- **After (CI):** the pass passes. The peer brings up the config the API
  hands out, completes a handshake (`wg` and the API's state agree), and
  reaches nosd's API through the tunnel. Once the device is removed, it
  can't. Getting there in CI took two fixes to the test's own setup: the
  runner's AppArmor profiles let `wg` and `wg-quick` read configs only in
  `/etc/wireguard`, so the stand-in's reload and the peer's config moved
  there.
**Part 6, HTTPS with an ACME certificate (2026-11-30):** a new live pass
(`ONLY=acme`).
- **Before:** nothing ever asked for a certificate. The first run of this
  pass found 126: Caddy had the domain's certificate from the CA but
  answered with the LAN site's self-signed one.
- **The live image:** Debian's Caddy (2.6.2, as nOS ships it) with nOS's
  Caddyfile and a local certificate for the LAN site. It also has Pebble,
  Let's Encrypt's test CA (v2.10.2, built by run.sh). The `systemctl`
  stand-in runs Caddy as nos-agent reloads it.
- **The pass:**
  - points Caddy's ACME directory at Pebble, the only change to nOS's
    Caddyfile;
  - asks for an HTTP-01 certificate for `nas.live.test` through the HTTPS
    settings;
  - checks `https://nas.live.test` is served with Pebble's certificate,
    while the LAN site by address keeps its own;
  - checks the API reports the certificate active, with Pebble's root
    trusted as Let's Encrypt's is;
  - goes back to self-signed: the domain's certificate goes.
- **After:** the pass passes, twice in a row.
**Part 7, SMB and NFS from a client on the installed system (2026-11-30):**
in the ISO install test.
- **Before:** shares were only tried from inside the live container (SMB);
  nothing had mounted NFS from another machine. The guide said a client
  just mounts. Writing this part found 127: a client's user reached a share
  only if its user ID happened to match, and nOS showed no IDs.
- **The ISO test:** forwards the VM's 445 and 2049 to the runner, so the VM
  sees it at 10.0.2.2, as a NAS sees a PC on its network. It finishes
  first-boot setup itself, runs `tests/smoke/client-access-test.sh`, then
  hands the same admin to the update test.
- **The client test:**
  - makes a share with SMB and NFS through the API;
  - with smbclient, a file goes in and comes back, and a wrong password is
    refused;
  - in CI, where mounting is allowed: mounts the share over NFSv4. The
    runner's root is squashed and can't get in. As the user's ID from the
    API, the SMB file reads back, and a file written over NFS arrives over
    SMB.
- **After (CI, BIOS and UEFI):**
  - SMB: the file goes in and comes back, and a wrong password is refused.
  - NFS: the share mounts over NFSv4 from the runner, and its root is
    squashed. As the admin's ID from the API (1001 on that system), the
    SMB file reads back, and a file written over NFS arrives over SMB.
  - Two fixes to the tests on the way: the client test's port arguments
    (an apostrophe in a usage message swallowed the NFS port), and the
    update test now counts only its own shares.

**Uninstall (D-13).**
**Before (2026-11-30, from the scripts in the CI-built packages of 1078b04):**
- **Remove** stopped nosd and nos-agent but left nos-firewall (a oneshot
  that stays active) and nos-issue-reload.path running, and the scrub
  timers of each pool.
  - Samba kept reading nos-agent's include, so it kept every share.
  - NFS: nos-shares' prerm ran `exportfs -ua`, which dropped every export,
    nOS's and anyone else's. Nothing removed `nos.exports`, so the next boot
    exported nOS's shares again.
  - Caddy kept nOS's Caddyfile.
- **Upgrading nos-shares** ran the same `exportfs -ua`, so every NFS export
  was gone until something exported again.
- **Purge** kept `/etc/nos` and `/var/lib/nos` (nosd's postrm said so on
  purpose). It also kept `/var/lib/nos-agent`, whose pre-update archives
  hold nOS's secret key. nos-shares' purge pattern `nos-*.exports` missed
  `nos.exports`.
- **nos-shares, other bugs:** dpkg warned of duplicate conffiles. Its
  postinst tested `-f` on `/run/systemd/system`, a directory, so Samba and
  NFS were never started at install and shares waited for a reboot.
- The test that would show this booted systemd in a privileged container
  on a desktop and took the host's session down twice. It now runs only in
  CI, unprivileged (see D-13).

**Fix:**
- **nos-shares, remove and purge:**
  - remove nos-agent's Samba include and the line that reads it, the NFS
    exports file and the Time Machine advert;
  - reload Samba and Avahi and run `exportfs -ra`, so other shares stay
    served;
  - nothing on upgrade;
  - purge also takes `shares.json`.
  - nosd applies the shares again when it starts, so a reinstall serves them.
- **Every package:** remove stops all of nOS's units, the oneshots and the
  per-pool scrub timers included. The hand-written prerm scripts gain
  `#DEBHELPER#`, so debhelper's stops reach them.
- **Purge:** nosd takes `/etc/nos` and `/var/lib/nos`; nos-agent takes
  `/var/lib/nos-agent`. Nothing touches `/srv`.
- **Caddy:** removing `nos` gives Caddy back the Caddyfile nOS replaced (or
  Debian's default site) and restarts it. A Caddyfile someone made their own
  is left alone.
- **nos-shares:** the duplicate conffiles list is gone, and postinst starts
  Samba and NFS.
- **The test** checks Caddy too, and says why its container stopped if it
  does. Getting systemd to boot in an unprivileged container took several
  CI runs:
  - Docker: `/sys/fs/cgroup` is read-only, so systemd exits at once
    ("Failed to allocate manager object").
  - Podman with `--systemd=always`: systemd boots, but nOS's sandboxed
    units can't start ("Failed to keep CAP_SYS_ADMIN"). With a user
    namespace, systemd can't run its generators.
  - Now systemd-nspawn, which is made for this. The test builds the same
    image, boots it with a user namespace of its own (its root isn't the
    host's), a private network and no host paths, and runs commands in it
    with `nsenter`. nOS's real units, sandboxing included. The masks are
    checked before it boots and the user namespace after.
  - Its first nspawn run passed, wrongly: systemctl marks a unit whose file
    is gone with a bullet, which the report printed instead of the unit's
    name. The report now names units (`--plain`) and must list nosd before
    anything is removed. It then showed `nos-certgen` still active after
    remove. Debian's container images carry a `policy-rc.d` that forbids
    service actions, so debhelper's stop never ran. A real system has none,
    so the test image drops it once the packages are in.

**After (CI, 2026-11-30, systemd-nspawn):** the report first sees nosd
running, with the share in Samba's include and NFS's exports and Caddy
serving nOS's Caddyfile.
- After `apt-get remove` of every nOS package:
  - no nOS unit is active;
  - Samba and NFS no longer serve the share;
  - Caddy's Caddyfile is Debian's again;
  - `/etc/nos` (11 files) and `/var/lib/nos` (10 entries) are kept;
  - the share's file in `/srv` is kept.
- After `apt-get purge`: `/etc/nos` and `/var/lib/nos` are gone, and the
  file in `/srv` is still there.

### 23. Real hardware and Secure Boot
Release · high · **in progress**: the CI part built (branch
`revision/issue-23-secure-boot`); the hardware list waits for Thiago.
nOS has only been installed in QEMU; Secure Boot is untested.
**Fix:** a Secure Boot run in CI (OVMF with Microsoft keys enrolled, `-machine
q35,smm=on`), and a hardware test list run by Thiago on at least two machines
(BIOS and UEFI, one with a real disk array) before 1.0.
**Before (2026-11-30):** the ISO install test ran with BIOS and with UEFI
with Secure Boot off. Nothing ever booted nOS with Secure Boot on, and nOS
couldn't say how it had booted.
**Built:**
- **`uefi-sb`, a third mode of the ISO install test**, in CI's matrix:
  - it installs on q35 with Secure Boot off: the test boots the installer's
    kernel directly, which Secure Boot doesn't allow;
  - it then boots the installed disk with Secure Boot on: OVMF's Secure
    Boot build, Microsoft's keys enrolled, SMM and a secure flash;
  - the firmware variables are fresh, so there is no boot entry from the
    install. The firmware takes the removable path, where the preseed has
    the installer put shim (`force-efi-extra-removable`), as on a new PC;
  - everything else runs as in the other modes: setup code, the API, the
    agent, a client, update and rollback.
- **nOS says how it booted:** `/api/v1/about` reports `system.firmware`
  (`uefi` or `bios`) and `system.secure_boot`, from sysfs and the UEFI
  `SecureBoot` variable (unit test on a fake sysfs). Each ISO mode checks
  it: bios / uefi off / uefi on.
- **`docs/dev/hardware-test.md`:** the list for real machines, with a
  results table, at least one BIOS, one UEFI with Secure Boot, and one
  with a disk array.

**After (CI, 2026-11-30):** all three ISO jobs pass.
- `uefi-sb`: booted through shim from the removable path with Secure Boot
  on. nOS reports "uefi firmware, Secure Boot true", and setup, the agent,
  SMB and NFS from a client, update and rollback all pass.
- `bios` and `uefi` report their own firmware, with Secure Boot false.

The release checklist names the new mode. Still open: the hardware list,
for Thiago.

### 24. The release checklist states things that aren't true
Docs · medium · **fixed** (branch `revision/issue-24-checklist`) · see 17.
**Before (2026-11-30):** `RELEASE-CHECKLIST-V1.md` ticked items nothing
proved:
- boot under 90 s, and five more performance figures nothing measured;
- an N-1 → N upgrade from a real release;
- Dependabot, which isn't configured;
- coverage over 70 %, which nothing measures;
- GPG-signed packages;
- release files that aren't published: `nosctl`, a `.iso.sig`.

It also promised Docker images, Homebrew and AUR packages. While checking
what CI proves, found 128.
**Fix:** rewritten. Each item names the CI job that proves it, or the manual
check and who makes it; nothing is ticked in advance. It has:
- what CI proves on every change, job by job;
- what isn't proven yet: Secure Boot, real hardware, the features still to
  build, performance, coverage, dependency updates, signed apps;
- the checks by hand: hardware, browsers and a screen reader, phones,
  desktop sync, release notes;
- what a release publishes, as the release jobs do it, and how to check
  it;
- the licences.

The items still in open pull requests (#48, #49, #57, #58) are named as
such.
**After:** each CI job named in the checklist exists under that name in
`ci.yml`, and each claim was checked against the job's steps (no race
detector claimed for sync-core: CI doesn't run it).

---

## D. Every other finding

Grouped by area, in order of severity. Each is checked before work as
described above.

### Backend (nosd)
25. **Realtime WebSocket**: identity from client headers, any origin, any
    channel; real sync clients get 401; nothing publishes. Remove (16) unless a
    feature needs it, then behind device or session auth. Reported, medium.
    **Fixed** (branch `revision/issue-25-realtime`): removed.
    - **Before:** `/api/v1/sync/realtime/ws` took the user and device from
      `X-Device-User-ID` and `X-Device-ID`, headers the client sends, so any
      signed-in user could claim to be anyone. `CheckOrigin` returned true.
      Nothing in nosd published to it, and no client connected: the web's
      `openWS` helper had callers only in its own tests. Its `/stats`,
      `/presence` and `/locks` routes reported an empty hub.
    - **Fix:** removed. That's `pkg/sync/realtime` (1,425 lines), the
      handler, its routes, the web's `openWS` and its tests, and the `/ws`
      path prefix. `gorilla/websocket` leaves `go.mod`. No feature needs
      it; live sync changes go through the change feed.
    - **After:** nosd and web build and test. The OpenAPI document no longer
      lists `/sync/realtime/*`.
26. **Support bundle** open to every signed-in user; redaction misses JSON
    `"password": "x"`. Admin-only; redact by key in JSON and YAML. Reported, medium.
    **Fixed** (branch `revision/issue-26-support`).
    - **Before:** the route sat in the signed-in group with no admin check,
      though the bundle holds the settings and the audit log. The patterns
      wanted `password` directly before `:` or `=` and stopped at a quote.
      So JSON's `"password": "x"` and `"smtp_password":"x"` passed through,
      and so did a quoted YAML secret, `PSK=`, a preshared key or an API
      token.
    - **Fix:** administrators only. Redaction goes by the field's name:
      anything with password, secret, token, a private or preshared key,
      PSK or API key in it. It covers JSON (`"name": value`), YAML and
      `key=value` (quoted or not), plus a bare `key=`.
    - **After:** a unit test of each shape (and lines left alone); a user
      gets 403 for the bundle, an admin the archive. No page offered the
      bundle, so the web is unchanged.
27. **Journal endpoints** run `journalctl` as `nos` (no journal access): logs
    empty. Through the agent, admin-only, unit allowlist. Reported, medium.
28. **Service restart** runs `systemctl restart` as `nos` (fails). Through the
    agent with a unit allowlist. Reported, medium.
    **27 and 28 fixed** (branch `revision/issue-27-services`).
    - **Before:**
      - `GET /health/services/{s}/logs` ran journalctl as `nos`, which reads
        no system journal, so the logs were empty or an error. Any
        signed-in user could call it. The services summary (also open to
        everyone) embedded ten such lines per service.
      - The support bundle's journals came out empty the same way.
      - `POST /health/services/{s}/restart` ran `systemctl restart` as
        `nos`, which can't restart anything.
    - **Fix:** two agent endpoints, each with its own allowlist.
      - `/v1/journal` covers nOS's services, Samba, NFS, Caddy, Avahi,
        Docker, the firewall, WireGuard and `nos-app@<id>`, at most 2000
        lines.
      - `/v1/service/restart` covers Caddy, Samba, NFS, Avahi, Docker and
        WireGuard, never nosd or the agent.
      - nosd's two routes and the support bundle go through them, and the
        logs route is admin-only. An agent refusal answers 403.
      - The summary no longer carries logs; nothing used them.
    - **After:** agent tests cover the allowed units, the capped lines and
      the refused names (path tricks included). The nosd test covers both
      calls reaching the agent, a refusal as 403, and a user refused the
      logs.
29. **Event log** written to `/etc/nos/events.jsonl`, read from
    `/var/lib/nos/events.jsonl`; `/monitoring/events` returns invented events.
    One path, no invented events. Reported, medium.
    **Fixed** (branch `revision/issue-29-events`).
    - **Before:**
      - the apps manager wrote its events beside its state file,
        `/etc/nos/events.jsonl`, and the dashboard read
        `/var/lib/nos/events.jsonl`;
      - app events are `{type, app_id}` lines, and the dashboard looked for
        `message`, `category` and `level`, so even the right file would
        have shown blank events.
      
      The invented events were already gone: the "System started" event
      went in earlier work, and the `/monitoring/events` route no longer
      exists.
    - **Fix:** one `EventsPath` in nosd's configuration
      (`/var/lib/nos/events.jsonl`, state, not settings; `NOS_EVENTS_PATH`
      overrides it), given to both. The dashboard says what each app event
      means ("whoami: installed", a rollback as a warning). It still reads
      lines that carry their own message.
    - **After:** unit tests: app events go to the configured log, not
      beside the state file; the dashboard reads them in words, newest
      first, and shows nothing when there is no log.
30. **Pool snapshots** list passes the pool id as a mount path and needs root;
    errors swallowed into `[]`; `GET /pools` drops its error and returns `null`.
    Reported, medium.
    **Fixed** (branch `revision/issue-30-snapshots`).
    - **Before:**
      - `GET /pools/{id}/snapshots` ran `btrfs subvolume list` as `nos`
        (which needs root) on the pool's id as if it were a path, and
        turned every error into `[]`. Nothing called it: the web lists
        snapshots through `/backup/snapshots`, via the agent.
      - `ListPools` turned every findmnt failure (a timeout, a missing
        tool) into "no pools", and `GET /pools`, the pool destroy plan and
        apply, and the device plan dropped the error. So a failure read as
        "no pools" or "no such pool".
      - The `null` was already gone: the RAID profile step always returns
        a list.
    - **Fix:** the snapshot GET and its `ListSnapshots` are removed; the
      POST, through the agent, stays. `ListPools` returns `[]` only when
      findmnt finds nothing (exit 1), an error otherwise, and the four
      callers answer 502 with it.
    - **After:** a unit test of the empty case (exit 1) and of three
      failures (timeout, missing tool, exit 2); nosd's tests pass; the
      OpenAPI document no longer lists the GET.
31. **Dashboard storage numbers**: pools online/total hard-coded to 1; each
    subvolume mount counted again. Reported, medium.
    **Fixed** (branch `revision/issue-31-dashboard`).
    - **Before:** one pool online of one total was set whatever existed.
      The sizes added up every mounted partition, so the root filesystem
      and each subvolume mount of a pool counted again.
    - **Fix:** the summary is the pools, from the same listing as the
      Storage page, with each Btrfs filesystem counted once. Online and
      total are the pools listed, all of them mounted. No pool, or a listing
      error, is no storage.
    - **After:** a unit test with two pools (sizes summed, 2 of 2), none,
      and a listing error.
32. **Rate-limit state** reset on restart (a second store in `main.go:44` saved
    over the live one at shutdown). Reported, medium.
    **Fixed** (branch `revision/issue-32-ratelimit`).
    - **Before:** the router counted with one store, and `main.go` loaded
      its own from the same file at startup and flushed that at shutdown,
      over the live counts. The live store saves at most every ~2 s or 10
      changes, so a restart lost the last counts, or everything since
      startup.
    - **Fix:** `ratelimit.Open(path)` gives the process one store per file;
      the router and main both use it, so the shutdown flush saves what
      the router counted.
    - **After:** a unit test: the router's store and main's are the same,
      a failure counted by one and flushed by the other is still counted
      after a restart, and another file gets its own store. The server
      tests pass, shuffled too.
33. **Schedule drop-ins** (agent `schedules.go:107-113`) lack an `OnCalendar=`
    reset and `daemon-reload`: changes apply at reboot and add a second
    schedule. With 11. Reported, medium. **Fixed** with 11 and 7 part 1.
    Before: confirmed in nosd's `schedules.go` (`[Timer]\nOnCalendar=<cal>`
    written through `/v1/fs/write`, nothing reloaded). Fix: nos-agent's
    `/v1/schedules/apply` checks each calendar (allowed characters, then
    `systemd-analyze calendar`), writes `[Timer]\nOnCalendar=\nOnCalendar=<cal>`
    atomically (0644) to the two fixed drop-ins, runs `systemctl
    daemon-reload` and `systemctl try-restart nos-smart-scan.timer
    nos-btrfs-scrub@*.timer`. After: agent tests (the drop-ins' content and
    mode, the commands in order; a newline injection, `;`, an empty and an
    unparsable calendar each refused with nothing written or run); the ISO
    update test applies them on Debian 13.
34. **Remote restore points** are placeholders (`Timestamp: time.Now()`,
    `pkg/backup/restore.go:223`). Part of F-10. Reported, medium.
35. **Stubs reachable from routes**: `/system/services` returns "unknown" with a
    hard-coded enabled flag; `/maintenance/status` always idle;
    `/sync/realtime/locks` always empty. Real data or removed. Reported, medium.
    (`/sync/realtime/locks` is gone with 25.)
    **Fixed** (branch `revision/issue-35-services`).
    - **Before:** `/system/services` answered "unknown" for every service
      but nosd, and "enabled" was true for nosd, nos-agent, Caddy and
      Docker whatever they were, and for Samba and NFS by name. The
      dashboard's maintenance card was always "idle", from a function that
      returned that; `/maintenance/status` served the same, polled every
      second by a web hook that nothing used.
    - **Fix:** each service's state and boot setting come from
      `systemctl is-active` and `is-enabled` (reading needs no privileges),
      mapped onto the states the web knows: running, stopped, failed,
      unknown. The maintenance card is the pools' scrub and balance from
      the agent, the same per-pool code as `/scrub/status` and
      `/balance/status` now share: running if any pool's runs, unknown if
      a pool (or the pool list) can't be read, idle otherwise, with its own
      3-second timeout (the CPU reading uses most of the dashboard's). The
      card shows "Unknown" for that instead of "Idle", and its "Next:" line,
      which never had a date, is gone. `/maintenance/status` and the unused
      hook are removed.
    - **After:** unit tests: systemd's answers give running, stopped,
      failed and unknown, and enabled only when systemd says so; the
      summary is running, idle, or unknown when the agent fails or the
      pools can't be listed. Every nosd test passes, shuffled too; the
      web type-checks and its tests pass. OpenAPI regenerated.
36. **Delta upload** replaces the file's inode: owner becomes `nos:nos` and
    explicit POSIX ACL entries are lost (an SMB user can no longer edit it);
    copy ops are not bounded by output size (fills the disk). Keep owner and
    ACLs (write in place or copy them); cap output size. Reported, medium.
    **Fixed** (branch `revision/issue-36-delta`).
    - **Before:** confirmed. nosd (user `nos`, no capabilities) rebuilt the
      file into a new temporary file and renamed it over the old one. The
      new tests on the old code: the file is a different inode afterwards,
      and a file with `user:nobody:rw-` (`setfacl`) came back with only
      `user::`, `group::`, `other::`. Copies were unbounded: a 10-byte file
      and 1 new byte gave a 21-byte result, and nothing stopped more.
    - **Fix:** the result is still rebuilt in a temporary file and checked
      against the client's hash, then copied into the file itself through
      the descriptor that read it (opened once, read-write), and cut to
      size. The file keeps its inode, so its owner, group and ACLs, as with
      WebDAV uploads. On btrfs the copy shares blocks (`copy_file_range`).
      The result may be at most the current file plus the new data the ops
      carry; beyond that nosd answers 413 `sync.delta_too_large`. A file
      nosd may not write answers 403 instead of being replaced. The sync
      client already uploads the whole file when a delta is refused.
    - **After:** unit tests: same inode and mode, shorter result cut to
      size; the over-size delta is refused and the file unchanged; a delta
      up to the limit applies. The `setfacl` check keeps
      `user:nobody:rw-`. Every nosd test passes, shuffled too.
37. **`/metrics/all`** skips the `MetricsAllowlist`. Reported, medium.
    **Fixed** (branch `revision/issue-37-metrics`).
    - **Before:** confirmed. With metrics on and an allowlist set, the new
      test's `/metrics/all` from 203.0.113.7 (not listed) answered 200,
      with nosd's and the agent's metrics; `/metrics` answered 403.
    - **Fix:** the allowlist is one middleware on both endpoints (exact IP,
      or a prefix ending in "."; an empty list allows all, as before).
      pprof keeps its own rule, localhost only.
    - **After:** the test: both endpoints refuse an unlisted address and
      answer listed ones (exact and prefix); pprof from localhost is not
      refused by the metrics list. Server tests pass, shuffled too.
38. **`/auth/sessions/revoke`** lacks CSRF. Reported, low.
    **Fixed** (branch `revision/issue-38-revoke-csrf`).
    - **Before:** confirmed. Signed in, a revoke of all sessions with the
      cookies and no `X-CSRF-Token` answered 200, so another site could
      sign a browser out everywhere. The sessions group had `requireAuth`
      only.
    - **Fix:** the group (list and revoke) uses `requireAuth, requireCSRF`
      like the other signed-in groups; the list is a GET, which the check
      lets through. The web sends the token on every POST; the flow test
      now does too.
    - **After:** a test: no token and a wrong token answer 401
      (`auth.csrf.*`), the right one 200. Server tests pass, shuffled too.
      Logout stays without the check: it must work when the token is
      gone.
39. **CSRF failure answers 401** (clients treat it as an expired session);
    wrong current password answers 401. 403 and 400. Reported, low.
    **Fixed** (branch `revision/issue-39-status-codes`, on 38's).
    - **Before:** confirmed. A missing or wrong CSRF token answered 401
      (`auth.csrf.*`), and so did a signed-in user's wrong current
      password (`/auth/password`), and, the same mistake, a wrong password
      or code while turning on two-factor sign-in (`/auth/2fa/enroll`,
      `/auth/2fa/verify`, the wizard's `/auth/totp/verify`). The web takes
      401 as an expired session: it refreshed the session and replayed the
      request, which failed the same way.
    - **Fix:** a CSRF failure answers 403, and a wrong password or code from
      a signed-in user 400, with the same error codes. Sign-in keeps 401
      for a wrong password or code: there it is the answer, and the web
      doesn't refresh for it. The web shows these errors by message only;
      nothing in it keyed on the 401.
    - **After:** the tests that pinned 401 now expect 403 with `auth.csrf`
      in the body (so it can't pass as "not an admin"), or 400; new checks
      for a wrong two-factor code in settings and in the wizard. All fail
      on the old code. Every nosd test passes, shuffled too.
40. **Username timing leak**: unknown users get 401 without hashing. Hash a
    dummy password. Reported, low.
    **Fixed** (branch `revision/issue-40-timing`, on 39's).
    - **Before:** confirmed, and the same for a locked account (which also
      told that it exists and is locked). Measured through the router,
      five tries each: an unknown user answered in 43 µs, a wrong password
      in 67 ms.
    - **Fix:** an unknown user or a locked account has the password checked
      against a dummy hash, made once like real ones (`sync.OnceValue`),
      so every failed sign-in checks exactly one password.
    - **After:** the same measure gives 65 ms and 65 ms. A test counts the
      password checks: one each for an unknown user, a wrong password and
      a locked account (after ten failures). Server tests pass, shuffled
      too.
41. **Agent registration** on by default, unauthenticated, writes a file nothing
    reads. Remove (and its line in the route walk's `openIssues`). Reported, low.
    **Fixed** with 7 part 5. Before: confirmed (nosd wrote a bootstrap token
    to `/etc/nos/agent-token`; the agent sent it to `/api/v1/agents/register`
    on every start and wrote the answer to `/var/lib/nos/agent-auth.json`;
    nosd wrote `/var/lib/nos/agents.json`; nothing read either). Fix: the
    route, the setting (`AllowAgentRegistration`, `NOS_ALLOW_AGENT_REG`,
    `agents.allowRegistration`), the bootstrap token and the agent's
    registration are removed; the route walk's exception goes. After: nosd
    and agent tests; the route walk no longer lists the route.
42. **Last-admin check race** (`users_handler.go:280`). Check and change under
    one lock in the store. Reported, low.
    **Fixed** (branch `revision/issue-42-last-admin`).
    - **Before:** confirmed. Changing roles counted the admins (`List`),
      then saved the whole user read before (`UpsertUser`). A test that
      demotes two admins at the same moment through the API, 20 rounds,
      left no administrator in round 0 to 4 of every run. The stale save
      could also undo a change made to that user meanwhile. (Deleting was
      already checked in the store.)
    - **Fix:** `store.SetRoles(id, roles)` counts and changes in one update
      under the store's lock (in-process and file lock), changing only the
      roles; the handler maps not found to 404 and the last admin to 409.
    - **After:** the API test keeps an administrator in all 20 rounds, three
      runs, with `-race`; store tests: the last admin keeps the role,
      concurrent demotions leave one, a password change made meanwhile is
      kept. Every nosd test passes.
43. **SMART proxy query not escaped; agent socket path hard-coded** in three
    places instead of `cfg.AgentSocket()`. Reported, low.
    **Fixed** (branch `revision/issue-43-smart-socket`).
    - **Before:** confirmed, and wider: seven places in five files
      (`smart_handler.go` three, `pools_detail.go`, `pools_device.go`,
      `pools_plan_create.go`, `routes_observability.go`) named
      `/run/nos-agent.sock` and ignored `NOS_AGENT_SOCKET`. Two SMART calls
      pasted the device into the agent's query (`fmt.Sprintf(...%s)`), and
      the pool usage call pasted the mount. The device handler refuses
      names with a slash or not under `/dev`, so this was not reachable
      with junk, but nothing escaped it.
    - **Fix:** `config.AgentSocket()` is the one place that names the path
      (the `Config` method calls it); every caller uses it or
      `cfg.AgentSocket()`. `smartQuery(device)` builds the SMART call with
      the device escaped, used by all four SMART calls; the usage call
      escapes the mount.
    - **After:** a guard test walks nosd's sources and fails if any file
      outside `internal/config` names the socket (on the old code it lists
      the five files); a test that `smartQuery` escapes `&` and `=`. Every
      nosd test passes.
44. **SIGHUP reload races** with shutdown reading `cfg`. Reported, low.
    **Fixed** (branch `revision/issue-44-sighup`).
    - **Before:** confirmed. nosd built with `-race`, given its own state
      in a temporary folder, sent SIGHUP then SIGTERM: the race detector
      reported the reload's write of `cfg` (`main.go:63`) against
      shutdown's read (`main.go:79`), and nosd exited 66.
    - **Fix:** `reloadOnHUP` keeps the reloaded configuration in its own
      variable and diffs each reload against the previous one; main's
      `cfg`, read at shutdown, is never written. `applyRuntimeConfig`
      applies the run-time fields at startup and on each reload.
    - **After:** the same run, three times: no race, exit 0. A unit test
      (with `-race`): each SIGHUP loads and applies, the last
      configuration is returned, the caller's is untouched.
45. **Telemetry consent** runs `systemctl enable` as `nos` and ignores the
    error. Through the agent. Reported, low.
    **Part of F-17** (D-15). Confirmed worse than reported: there is no
    `nos-telemetry` unit and nothing sends telemetry, so the step only wrote
    a consent file. Telemetry is built there, on by default with an
    opt-out, and nosd turns its timer on and off through the agent.
46. **`POST /pools/{id}/snapshots`** ignores `{id}` and the body decode error.
    Reported, low. **Fixed** with 7 part 3: the body must decode (400), the
    pool must exist (404), the subvolume must be in that pool (the pool's
    `data` by default), and it goes through `/v1/snapshot/create`; agent
    errors answer 502.
47. **Long functions**: `registerAuth` 263 lines, `handleApplyDevice` 233,
    `handleMonitoringSystem` 228, `registerSetup` 205, `registerUpdates` 150,
    `UpgradeApp` 145, `registerStorage` 138; files over 800 lines:
    `sync_handler.go` 1157, `pkg/backup/scheduler.go` 832. Split while fixing
    the issues in them. Reported, low.
48. **Test gaps**: no tests in `internal/apps`, `internal/disks`,
    `internal/policy`, `pkg/agentclient`, `pkg/httpx`, `pkg/shell`, `pkg/pools`;
    no handler tests for net, encryption, backup, system config, about, apps
    install/logs, support bundle, monitoring logs, service restart, apply
    device. Added with each fix; the route-table admin test (4). Reported, medium.

### Agent, packaging and CI
49. **Firewall persistence** enables Debian's `nftables.service`, whose config
    starts with `flush ruleset`: wipes nOS's and Docker's rules until reboot.
    `nos-firewall.service` already loads the rules; don't enable nftables. A
    failed apply's restore duplicates rules (no flush); no method check; JSON
    errors ignored. Reported, high.
    **Fixed** with 7 part 4. Before: confirmed in `firewall.go` (persist ran
    `systemctl enable --now nftables.service`; a failed apply re-applied a
    full `nft list ruleset`). Fix: persisting only writes
    `/etc/nftables.d/nos.nft` atomically, which `nos-firewall.service` loads at
    boot (table inet nos only); a failed `nft -f` changes nothing (one
    transaction), so nothing is re-applied. After: the apply test checks that
    exactly `nft -c -f` and `nft -f` run, and the file saved for boot.

50. **nos-agent upgrade path**: prerm stops the agent on upgrade; a failed unpack
    leaves it stopped and nosd can't roll back. Use `dh_installsystemd
    --no-stop-on-upgrade`/restart after upgrade; the update test also upgrades
    nos-agent (repack both). Reported, medium.
    **Fixed** (branch `revision/issue-50-agent-upgrade`).
    - **Before:** confirmed from the packages CI built (main, run
      46483028935): nos-agent's prerm ran `systemctl stop nos-agent` for
      every argument, upgrade included, and its postinst has no
      `#DEBHELPER#` and handled only `configure`. After a failed unpack dpkg
      runs the old postinst with `abort-upgrade`, which did nothing: the
      agent stayed stopped. nosd's prerm stopped nosd on every upgrade too
      (its debhelper snippet does start it again on `abort-upgrade`). A
      new stand-in test of the scripts failed four checks. The upgrade test
      updated nosd and nos-apps-runtime only.
    - **Fix:** both prerms stop their units only on `remove` (the debhelper
      snippets do the same). An update runs as its own unit (`nos-update`),
      so nothing needs them stopped; `configure` restarts them on the new
      binary, and nosd already keeps polling while the agent restarts. The
      agent's postinst starts it again on `abort-upgrade`, `abort-remove`
      and `abort-deconfigure`. The upgrade test repacks nos-agent too,
      checks it is offered, updated (three packages kept), and offered
      again after the rollback.
    - **After:** `tests/packaging/agent-nosd-scripts-test.sh` (stand-in
      systemctl, in CI): an update stops neither, removing stops both, a
      failed unpack or removal starts the agent; all seven pass. The ISO
      jobs run the extended upgrade test.
51. **Update check** simulates `upgrade`, apply uses `--with-new-pkgs`: a
    package that gains a dependency is never offered. Simulate with the same
    options. Reported, medium.
    **Fixed** (branch `revision/issue-51-update-check`).
    - **Before:** confirmed with apt itself, in a Debian 13 container
      (no network, no systemd): `demo` 1.0 installed, a local repository
      with `demo` 2.0 that depends on a new `demodep`. `apt-get -s upgrade`
      said "kept back: demo" and listed nothing, so the check offered
      nothing; `apt-get -s --with-new-pkgs upgrade`, what an update runs,
      installs `demodep` and upgrades `demo`.
    - **Fix:** one list of options, `upgradeArgs` (`--with-new-pkgs
      upgrade`), used by the update and, after `-s`, by the check.
    - **After:** a test that the check simulates exactly the update's
      options; a parse test of that output: the new dependency (an `Inst`
      without a current version) is not offered, the upgrade is. Agent
      tests pass.
52. **Pool import** sends `btrfs subvolume create`, not allowed by the agent;
    errors discarded; fstab written before the mount succeeds. Reported, medium.
    **Fixed** with 7 part 2. Before: confirmed in `pools_import.go` (mkdir,
    fstab line, mount, three subvolume creates, each error ignored, always
    "ok"; a label-only import wrote `UUID= ...`). Fix: nos-agent
    `/v1/pools/import` checks the UUID, the mount point (no symlink), the
    options and that the filesystem is btrfs and not already in fstab or
    mounted, mounts it `nosuid,nodev`, makes the missing `data`, `snaps`,
    `apps` subvolumes (unmounting again if that fails) and only then adds
    the fstab line; nosd requires the UUID, answers 502 with the agent's
    reason, and records the pool only once it is imported. After: agent
    tests (the commands in order and the fstab line; a failed mount writes
    nothing; five refused requests run nothing; a pool already in fstab is
    refused), a nosd test (no UUID 400, agent failure 502 and nothing
    recorded, success sends the normalised UUID and `/mnt/my_pool`), and the
    storage end-to-end pass imports a fresh btrfs filesystem on a real loop
    device: mounted nosuid,nodev, the three subvolumes made, the exact fstab
    line; importing it again is refused.
53. **Commands without timeouts** in the agent (`docker compose pull`, tar,
    btrfs snapshot/delete/rollback, nft, caddy, `smartctl -t`, `systemctl
    stop`); the HTTP server has only `ReadHeaderTimeout`. Context with timeouts
    everywhere. Reported, medium.
    **Fixed** (branch `revision/issue-53-timeouts`).
    - **Before:** confirmed. A guard test lists 47 lines in the agent that
      ran `exec.Command` without any limit: the runners behind apps
      (docker), shares (setfacl, chown), Samba users, WireGuard and service
      restarts, and direct btrfs, smartctl, mount, nft, systemctl and
      journalctl calls. The 36 `exec.CommandContext` calls each had a
      `context.WithTimeout` above them already (from earlier fixes), except
      the app log stream, which runs until nosd closes it by design. The
      server had only `ReadHeaderTimeout`.
    - **Fix:** `command.go`: `boundedCommand` (`exec.CommandContext` with a
      deadline, an earlier deadline of the caller kept, and `WaitDelay` so a
      killed command's leftover children can't hold its output) and
      `runCombined`/`runOutput`/`runQuiet`. Every call names its limit:
      30 s to read state, 2 min to change units and accounts and to read
      SMART, 10 min for btrfs and mounting, 1 h for apps and share
      permission walks. Calls that had no context run on a background one,
      so a change still isn't cut short when nosd hangs up. The server
      also has `ReadTimeout` 1 min and `IdleTimeout` 2 min; a probe showed
      `ReadTimeout` doesn't cancel a running handler's context. No
      `WriteTimeout`: long handlers and the log stream need it unset.
      Found while doing it: 130.
    - **After:** the guard test passes (no `exec.Command` left in the
      agent); a test that a command over its limit is killed (`sleep 10`
      with 200 ms ends at once). Agent tests pass; the live UI passes in CI
      run these commands for real.
54. **`/v1/snapshot/prune`** deletes all but N newest entries of any
    `.snapshots` folder (including parents needed by incremental send);
    nothing calls it; its unit isn't packaged and calls `/usr/sbin/curl`.
    Remove or rebuild for F-10's retention. Reported, medium. **Fixed** with 7
    part 3: removed, with its unpackaged units; F-10 builds retention anew.
55. **Network and NTP settings report success when they fail** (agent
    `system.go:177-300`); nmcli connection name = interface name. Reported, medium.
    **Fixed** (branch `revision/issue-55-network-ntp`).
    - **Before:** confirmed. Every step of the NTP and network settings
      ran as `_ = exec.CommandContext(...).Run()` or `_ = os.WriteFile`, and
      the answer was always `{"result":"success"}`. NetworkManager
      connections were changed by the interface's name, which isn't how it
      names them ("Wired connection 1").
    - **Fix:** each step's failure is the answer (500, naming the step and
      its output), and the steps stop at the first failure. The
      NetworkManager path looks up the connection on the interface (`nmcli
      -g GENERAL.CONNECTION device show`), changes it in one `con mod` and
      brings it up; no connection is an error. The plain `ip` path replaces
      the default route instead of failing when one exists.
    - **After:** new tests (none existed): a failed timesyncd or networkd
      restart is reported; NetworkManager is driven through the
      interface's connection, never its name, and a missing connection is
      reported. Agent tests pass. Found doing it: 131, the bigger problem.
56. **Tar rollback** doesn't remove files created after the snapshot; the
    pre-rollback archive is written inside the restored folder
    (`/etc/nos/.rollback`) and grows into every later snapshot. Reported, medium.
    **Fixed** with 7 part 3: the archive is extracted into a new folder next
    to it and swapped in (so later files go), the pre-rollback archive is kept
    with the other archives (`<time>-pre-rollback.tar.gz`), nothing is left
    beside the folder. After: the tar rollback test checks all four.
57. **Apply ignores a running rollback** (`updates_apply.go:66`). Reported, low.
    **Fixed** (branch `revision/issue-57-apply-rollback`).
    - **Before:** confirmed in the code: the update handler refused only
      while `nos-update` ran; the rollback handler checked both units. An
      update could start while `nos-update-revert` reinstalled the previous
      packages, two apt runs fighting over dpkg's lock, the rollback's
      health check judging the wrong install.
    - **Fix:** `updatesBusy()` checks both units; the update and the
      rollback handlers both refuse with 409 when it says one runs, before
      anything else.
    - **After:** a test with the units' states faked: an update is refused
      (409, "a rollback is running") while a rollback runs; a running
      update and nothing running read as they should. Agent tests pass.
58. **CI: PRs touching `agent/`, `backend/`, `web/` skip the ISO install/update
    test** (`ci.yml:39` filter). Add them. Reported, medium. **Fixed** with 7
    part 5 (it needed the update test). Before: confirmed (PRs #26, #28, #29
    and #30 of this plan ran without it). Fix: the filter also matches
    `agent/`, `backend/`, `web/` and `tests/packaging/`. After: this PR's CI
    runs the ISO build and install test.
59. **CI: "Unit tests: Shares ACL"** runs `go test` in a container without Go,
    failure swallowed. Make it run or remove it. Reported, medium.
    **Fixed** with 24 (found 128): the step, which tested a package removed
    in phase 3 and passed on failure, is removed with the two other steps
    that tested nothing; the live passes and the ISO install test cover the
    same ground for real.
60. **CI: promoting a pre-release** fires `released`, not `published`: never
    reaches stable or `/docs`. Handle `released` too (publish job idempotent).
    SBOMs not attached; no top-level `permissions:`; the iso job has
    `contents: write` while running a privileged container. Reported, low.
    **Fixed** (branch `revision/issue-60-release-flow`).
    - **Before:** confirmed, and one more: the release upload set
      `prerelease: false`, so publishing a pre-release turned it into a
      release on GitHub while its packages went to beta only. Promoting it
      fires `released`, which no job handled, so stable and `/docs` never
      got it; and a rebuild there would have failed anyway, as `publish.sh`
      refuses a version beta already has with other bytes. Both release
      events would also have shared one concurrency group, the second
      cancelling the first. No top-level `permissions:`; the ISO job had
      `contents: write` in its privileged container though it uploads
      only workflow artifacts. The SBOMs were already attached (since 20).
    - **Fix:** the workflow runs on `published` and `released`, each in its
      own concurrency group. The upload keeps the release's own pre-release
      flag. A new job, on `released`, downloads the packages and docs the
      pre-release attached and publishes those same files to stable (beta
      skips them as identical); a release published as stable has nothing
      attached yet then, and its `published` run publishes it. The key and
      deploy-key setup is one script, `packaging/apt-repo/ci-publish.sh`,
      for both. `permissions: contents: read` at the top; the ISO job no
      longer asks for more.
    - **After:** the workflow parses and actionlint finds nothing new (two
      notes on older steps); shellcheck on the new script. It runs for real
      at the first release and its promotion (release checklist).
61. **Maintainer scripts**: nos-shares postinst tests `-f` on a directory (never
    starts services); its `inet filter` accept rules can't override nOS's drop
    policy; nos-web's Caddy override flip-flops with nos's and points at a
    removed unit, `chown -R www-data` on files Caddy doesn't run as; conflicting
    tmpfiles for `/etc/nos` (0750 vs 0770). Reported, low.
    **Fixed** (branch `revision/issue-61-maintainer-scripts`).
    - **Before:** checked against the packages CI built on main (run
      46483028935):
      - the `-f` test was already fixed (the postinst starts the services);
      - nos-shares added SMB, NetBIOS, NFS and mDNS accept rules to a
        `table inet filter` of its own. An accept in one table can't
        override a drop in another (every input base chain must accept),
        and nOS's `inet nos` already lets all of them in from the LAN, so
        they did nothing but leave a second table behind;
      - nos-web shipped the conffile
        `/etc/systemd/system/caddy.service.d/caddy.override.conf`, whose
        `Wants=`/`After=` name `nos-tls-gen.service` (renamed nos-certgen
        long ago). Its postinst also wrote `override.conf` there, which the
        nos postinst deletes; it validated and enabled Caddy, the nos
        package's job, and chowned the web files to `www-data`, which Caddy
        doesn't run as;
      - nos-agent's tmpfiles file (`/etc/nos` 0750) is in the source but no
        package installs it, so the two modes never met; only nosd's
        (0770) is in a package.
    - **Fix:** the shares firewall script is removed, and nos-shares'
      postinst deletes its rules still loaded, matched by their comments,
      leaving anything else in that table alone. nos-web ships the web
      files only: no Caddy drop-in, no Caddy commands, no chown; its old
      conffile goes on upgrade (`rm_conffile` in `debian/maintscript`, with
      `#DEBHELPER#` added to its postrm). The dead tmpfiles file is gone.
    - **After:** the rule-matching `sed` picks exactly those rules from
      sample `nft -a` output and skips another rule; the scripts parse and
      pass shellcheck. The uninstall test (CI) now checks after install
      that Caddy has no nos-web drop-in and nothing naming nos-tls-gen
      (the old packages fail it: their conffile is there), and that
      `/etc/nos` is 0770.
62. **Dead files**: `packaging/deb/nos-updater` (control only), shadowed
    `debian/install` files (nosd's names `usr/sbin/nosd`),
    `nos-apps-runtime/docker-daemon.json`, `deploy/systemd/nos-snapshot-prune.*`,
    `deploy/tls/bootstrap.sh`, `scripts/{ci-test-shares,dev-up,qemu-smoke,
    recovery-help,smoke-apps-runtime,smoke-local-https,test-apps-api,
    test-installer}.sh`, `scripts/verify-fe-be-contract.ts`, scripts used only by
    `if: false` steps, the unused `RuntimeDirectory=nos-agent`; ISO hook
    `99-verify-kernel-paths.binary:58,89` (`[ -f glob* ]` with several matches).
    Reported, low.
    **Fixed** (branch `revision/issue-62-dead-files`).
    - **Before:** each checked against the tree. Still there and used by
      nothing: `packaging/deb/nos-updater` (a control file, no package
      built), `deploy/tls/bootstrap.sh`, the eight scripts named and
      `scripts/verify-fe-be-contract.ts` (no workflow, Makefile, package
      script or other script runs them), and nosd's and nos-agent's
      `debian/install`, which their `<package>.install` files shadow (the
      built packages have neither `usr/sbin/nosd` nor `usr/sbin/nos-agent`
      from them). `RuntimeDirectory=nos-agent` made `/run/nos-agent/`,
      which nothing uses (the socket is `/run/nos-agent.sock`). Two
      scripts were named in docs: `RECOVERY-CHECKLIST.md` told testers to
      run `scripts/recovery-help.sh`, a file of the source tree that an
      installed nOS doesn't have, and the apps guide named
      `smoke-apps-runtime.sh`, which still looked for a `nosd` user. Not
      dead after all: `nos-apps-runtime/docker-daemon.json` (its rules
      install it as Docker's `daemon.json`) and the snapshot-prune units
      (already gone). The ISO hook's `[ -f ../chroot/boot/vmlinuz* ]` with
      two kernels fails: "binary operator expected", so no match.
    - **Fix:** the dead files are removed, and the runtime directory with
      its mode. The recovery checklist points at the commands in
      `docs/admin/recovery.md`; the apps guide at the live UI's apps pass,
      which CI runs. The ISO hook tests the globs with `ls`, as its other
      branches do.
    - **After:** with two kernels the hook's new test matches and the old
      one doesn't; the hook parses; nothing in the tree names a removed
      file (searched).

### Sync clients
63. **The engine's own writes echo back through the watcher**: downloads are
    re-uploaded, remote deletes become DELETEs (turns 6c into server loss).
    Suppress events for paths the engine is writing. Reported, high.
    **Fixed** with 6 (branch `revision/issue-6-sync-safety`). Before:
    confirmed in `processWatcherEvents` (every create/write/remove queued).
    Fix: `processRemoteChange` marks the paths it changes (before and after,
    3 s grace after the 500 ms debounce); the watcher loop skips events for a
    marked path or anything inside it. Conflict copies are not marked (they
    must go up). After: `TestOwnChangesAreNotSentBack` (a folder delete marks
    the folder and its files, not other paths or shares, and expires); the
    live sync pass still passes.
64. **Windows paths**: `filepath.Rel` backslashes go into the queue, DB and URL
    (`Docs\a.txt` in the share root). `ToSlash`/`FromSlash` at the boundary.
    Reported, high.
    **Fixed** (branch `revision/issue-64-windows-paths`).
    - **Before:** confirmed on Windows: a new test built for Windows and
      run there (wine) got `GetRelativePath` = `Docs\Reports\a.txt`. The
      engine queues that path (`engine.go:380`) and sends it to the
      database and the server's URLs. Paths from the server were fine:
      `filepath.Join` turns their `/` into `\` on Windows. CI never ran
      sync-core's tests on Windows or macOS.
    - **Fix:** the watcher, the one place a local path becomes a sync path,
      returns it with `/` (`filepath.ToSlash`), and turns a sync path back
      with `filepath.FromSlash`. The desktop job runs sync-core's tests on
      Windows and macOS (with cgo, for SQLite).
    - **After:** the test passes on Windows (wine) and Linux; the desktop
      job runs it on Windows and macOS in CI.
65. **Delete then quick restore** deletes the file on the server (queue unique
    per path+op, upload priority above delete, concurrent batch). One pending
    op per path, last one wins. Reported, high.
    **Fixed** (branch `revision/issue-65-last-op-wins`).
    - **Before:** confirmed. A new test queued a delete and then an upload
      for one path: both stayed, and the dequeue returned the upload first
      (priority 1), then the delete, which removed the restored file from
      the server. The engine sent a delete without looking whether the file
      was back (the test, with no WebDAV client, panicked on the send).
    - **Fix:** the queue is keyed by path: a new operation replaces the
      pending one (last wins; the same operation keeps the higher
      priority). A retried operation is put back only if nothing else was
      queued for its path meanwhile. Databases from before are rebuilt
      with the newest pending operation of each path. A delete whose file
      exists again is not sent.
    - **After:** queue tests: delete-then-upload leaves the upload, the
      reverse the delete; a retried delete doesn't replace a newer upload;
      an old database migrates to one operation per path and then keeps the
      last. Engine test: a delete of a file that is back isn't sent.
      sync-core tests pass, lint clean.
66. **Local renames** never delete the old remote path. Handle fsnotify
    `Rename` as a remote move (or delete + upload). Reported, high.
    **Fixed** (branch `revision/issue-66-local-renames`).
    - **Before:** confirmed in `processWatcherEvents`: a rename event, which
      fsnotify reports on the old name, was queued as an upload of that
      name; `uploadFile` found no file and did nothing, so the old file
      stayed on the server beside the new one.
    - **Fix:** a rename of a name that is gone is queued as a delete of it
      on the server; the new name comes as a create (a folder's contents
      with it, announced by the watcher since 6). A rename reported on a
      name that exists is sent as an upload. A delete of a name never sent
      is harmless (404 counts as done). The queueing is one function,
      `queueLocalChange`.
    - **After:** an engine test: renamed `Reports/old.txt` to `new.txt`
      queues a delete of the old name and an upload of the new one; a
      rename on an existing name queues an upload. A watcher test with the
      real fsnotify: a rename gives a rename of the old name and a create
      of the new one, on Linux and on Windows (wine). sync-core tests pass,
      lint clean.
67. **No local scan at start**: changes while the app was closed or paused never
    upload. Scan against the DB at start and resume. Reported, high.
    **Fixed** (branch `revision/issue-67-startup-scan`).
    - **Before:** confirmed: `Start` began watching each share and the
      remote loop; nothing compared the folder with the database, and
      `Resume` only changed the state (events while paused were dropped).
      A file added, edited or deleted while closed or paused never synced.
    - **Fix:** `scanShare` walks the share's folder at start and on resume:
      a file the database doesn't know, or of another size, or of another
      time and content (hashed only then), is queued for upload; a file the
      database has as synced that is gone is queued for deletion on the
      server. Excluded paths are skipped. A folder that is missing, or has
      no files while the database knows some, deletes nothing (more likely
      an unmounted drive than everything deleted) and says so in the log.
    - **After:** tests: new, edited and deleted files are queued, a file
      with only a newer time and an excluded file are not; an emptied or
      missing folder queues nothing. sync-core tests pass with `-race`,
      lint clean.
68. **At-most-once queue**: rows deleted before processing; dropped silently
    after retries. Mark in progress, delete on success, keep failures visible.
    Reported, high.
    **Fixed** (branch `revision/issue-68-queue-at-least-once`, on 65's).
    - **Before:** confirmed: `DequeueOperations` deleted the rows it
      returned, so an operation taken by a run that stopped (a crash, a
      power cut, the app closed mid-upload) was lost. Only failed uploads
      and deletes were re-queued, by the code that ran them; after their
      retries, or any other failure (a folder), the operation was gone
      with nothing left to show.
    - **Fix:** taking an operation marks it with a claim; it leaves the
      queue on success (`CompleteOperation`), or on failure
      (`FailOperation`) is retried after the delay and, out of retries,
      kept as failed: not retried, listed by `FailedOperations` for the
      apps to show (79), cleared by the next change to its path. Neither
      touches an operation queued for the path while it ran (65). At start
      the engine releases the claims a stopped run left. The batch loop
      does this for every operation; the inline re-queues are gone. Old
      databases get the two columns.
    - **After:** queue tests: a taken operation isn't handed out twice,
      comes back after a restart, and leaves when done; a failure is
      retried twice then kept as failed and listed, until a new change; a
      newer operation outlives the one that was running. sync-core tests
      pass with `-race`, lint clean; the desktop app builds.
69. **Cursor advances past failed remote changes**; a later local edit then
    overwrites a newer server version. Don't advance past a failed change.
    Reported, high.
    **Fixed** (branch `revision/issue-69-cursor`).
    - **Before:** confirmed in `syncShare`: each page's changes were
      applied, a failure only logged, and the page's cursor saved anyway,
      so the change was never applied again; the local operations then ran
      in the same round, so a local edit of that path went up over the
      server's newer version.
    - **Fix:** `pullRemoteChanges` keeps the cursor before a page with a
      failed change, so the page is fetched again next round (applying
      the others again is harmless: downloads are decided by hash). Local
      operations on the failed paths wait in the queue that round. A page
      that fails five rounds running is passed anyway, the give-up logged
      and in the activity, so one broken change can't stop every later
      one (70's preconditions then keep the server's copy).
    - **After:** tests with a fake server: a failed change keeps the
      cursor, the next round applies it and moves through both pages; a
      change that keeps failing lets the cursor move on in the fifth
      round; an upload of a held path stays queued, unsent. sync-core tests
      pass with `-race`, lint clean; the desktop app builds.
70. **Unconditional uploads and deletes** (no `If-Match`/expected hash): another
    device's write between check and PUT is lost. Server supports a
    precondition; client sends it; mismatch → conflict copy. Reported, high.
    **Fixed** (branch `revision/issue-70-preconditions`).
    - **Before:** confirmed. x/net/webdav ignores `If-Match` and
      `If-None-Match` (a TODO in its PUT), the client sent neither, and the
      delta upload had no base check. With a fake nosd that enforces
      preconditions, main's engine uploaded "mine" over another device's
      "theirs", and its delete removed a file another device had edited.
    - **Fix:** nosd checks a PUT or DELETE that carries a precondition
      before the WebDAV handler runs, under that file's lock: `If-Match`
      (the handler's own ETag, or `*`), `If-None-Match: *`, and
      `X-Nos-If-Hash` with a SHA-256, checked with the change tracker's
      cached hash; a mismatch is 412. The delta upload takes
      `base_sha256` the same way. The sync client sends the hash of the
      version it last synced with each upload, delta and delete, and
      `If-None-Match: *` for a file its database doesn't know (a file
      without a full hash is sent as before). A refused upload: same
      content on the server, recorded as synced; under "keep_local", sent
      regardless; otherwise the conflict policy, by default the local
      version kept as a conflict copy and the server's downloaded. A
      refused delete is skipped; the newer version comes down. Deleting a
      whole folder stays unconditional (no one hash for it).
    - **After:** nosd tests: each precondition holds or gives 412, and the
      check's ETag is the handler's; a delta on a changed base is refused.
      Client tests: the headers go out and 412 is `ErrChanged`; with the
      fake nosd, the other device's change is kept and this one becomes a
      conflict copy queued to go up, identical content is no conflict, a
      changed file isn't deleted (main's engine fails the first and third).
      nosd and sync-core tests pass, sync-core with `-race`; lint clean;
      the desktop app builds.
71. **5-minute timeout for a whole transfer**. Per-read idle timeout instead.
    Reported, high.
    **Fixed** (branch `revision/issue-71-idle-timeout`).
    - **Before:** confirmed: the WebDAV client's `http.Client` had
      `Timeout: 5 * time.Minute`, which in Go covers the whole request,
      body included, so any transfer longer than 5 minutes failed however
      steadily it ran (2 GB at 5 MB/s takes about 7). The API client's 30 s
      covered the delta upload, up to 64 MiB, the same way.
    - **Fix:** no limit on a whole request; `doIdle` gives one up when no
      bytes move for 60 s, sending the body, waiting, or reading the
      answer, and says so ("no data moved for 60s"). Both clients use it.
      The WebDAV transport keeps its 30 s limit for the answer's headers.
    - **After:** a test with a 100 ms idle limit: a download and an upload
      that each take about 400 ms but keep moving complete; a download
      that stalls fails with "no data moved". sync-core tests pass with
      `-race`, lint clean; the desktop app builds.
72. **Delta upload reads the whole file into RAM** (`hash.go:219`, byte-wise
    append). Stream it. Reported, high.
    **Fixed** (branch `revision/issue-72-delta-streaming`).
    - **Before:** confirmed: `ComputeDeltaPlanFromReader` began with
      `io.ReadAll`; measured, it allocated 573 MiB to plan a 256 MiB file.
      New data also gathered with no limit: the engine checked its 40 MiB
      cap only after the whole plan was made.
    - **Fix:** the plan streams the file through a window of one block (in
      a buffer of two, compacted every block) and makes the same decisions
      as before. With a cap it stops at `ErrTooMuchNewData` as soon as the
      new data passes it; the engine passes its 40 MiB.
    - **After:** a test compares the streaming plan with the old one
      (kept in the test) on 400 generated edits (insertions, deletions,
      changed bytes, repeated blocks, short last blocks, empty files): the
      same operations each time, and each plan rebuilds the file. The same
      256 MiB file now allocates 1 MiB (the test allows 64); the cap stops
      planning early. sync-core tests pass with `-race`, lint clean.
73. **Case-insensitive filesystems collide** (`Readme.md`/`README.md` on Windows
    and macOS). Detect and keep both (rename locally, report). Reported, high.
    **Fixed** (branch `revision/issue-73-case-collisions`).
    - **Before:** confirmed in `processRemoteChange`: for `Readme.md` from
      the server, `os.Stat` on Windows or macOS finds `README.md`, and the
      download goes over it. Renaming locally, as first planned, doesn't
      fit: the engine's local path is its server path, so a renamed copy
      would go up as a third file.
    - **Fix:** a server file the database doesn't know is checked against
      its folder first: when a file whose name differs only in case is
      already there (something answers to the name, no entry has exactly
      it), the server's file isn't downloaded over it. It stays on the
      server, the one here syncs on this computer, and a conflict and the
      activity log say why, for the apps to show (79).
    - **After:** an engine test with the check answering as Windows does:
      `README.md` keeps its content and a conflict is recorded for
      `Readme.md`. The check itself, built for Windows and run under wine,
      finds the collision with `README.md`, none for a file against itself
      or another name; on Linux none. A test of the real check runs where
      the file system ignores case (CI's Windows and macOS jobs, since 64)
      and skips elsewhere. sync-core tests pass with `-race`, lint clean.
74. **Engine start failure is terminal** (offline at login: daemon exits, desktop
    never syncs). Retry with backoff. Reported, high.
    **Fixed** (branch `revision/issue-74-start-retry`).
    - **Before:** confirmed: `Start` failed on the first health check or
      share list it couldn't get; the daemon then called `log.Fatal`, and
      the desktop app logged the error and never tried again.
    - **Fix:** `StartRetrying` tries again after 5 s, 10 s, 30 s, 1 min,
      2 min, then every 5 min, until the engine starts or is stopped; an
      unpaired client (`ErrNotConfigured`) is not retried. The daemon and
      the desktop app use it; the daemon exits only when unpaired.
    - **After:** a test with a server that fails three times: the engine
      starts on the fourth; an unpaired one returns at once and a stop ends
      the retrying. sync-core tests pass with `-race`, lint clean; the
      desktop app builds and lints.
75. **Delta download**: "every remote block exists locally" treated as
    identical; result never checked against the server hash; `DownloadRange`
    accepts a 200 full body as a block. Verify the hash; require 206.
    Reported, medium.
    **Fixed** (branch `revision/issue-75-delta-download`).
    - **Before:** confirmed with a fake server, three ways: blocks all here
      in another order left the old file ("AAAABBBBCCCC" for the server's
      "BBBBAAAACCCC"); a server answering ranges with the whole file (200)
      made "AAAAAAAAXXXXCCCCCCCC" of a 12-byte file; a block list that
      said everything was here while the file's hash differed left the
      old file.
    - **Fix:** nothing to do only when the whole files' SHA-256 match;
      otherwise the file is rebuilt (local blocks through a map), and the
      result must hash to the server's file or it is dropped and the whole
      file downloaded. `DownloadRange` takes only 206 with exactly the
      length asked.
    - **After:** the three cases give the server's file, with no temp file
      left. sync-core tests pass with `-race`, lint clean; the desktop app
      builds.
76. **Server-supplied paths** not checked for `..`/absolute before local writes
    and `RemoveAll`. Reject them. Reported, medium.
    **Fixed** (branch `revision/issue-76-server-paths`).
    - **Before:** confirmed: `processRemoteChange` joined the server's path
      (and a rename's old path) to the share's folder as it came. A test:
      deletes of `../victim.txt` and `a/../../victim.txt` were accepted,
      and `/etc/passwd` went on to a download; an empty path pointed at
      the share's folder itself.
    - **Fix:** `shareLocalPath` refuses an empty, absolute or drive path,
      any `..` part, and anything that ends up outside the share's folder
      or on the folder itself once this system's separators apply (a "\"
      on Windows); every path a change names goes through it before
      anything is written, moved or deleted.
    - **After:** the test: all seven unsafe changes are refused, the file
      outside the share and the share's folder stay; a table of paths. On
      Windows (the function built for it, under wine): `..\victim.txt`,
      `a\..\..\victim.txt`, `C:\Windows\x` and `C:x` are refused, normal
      paths land in the share. sync-core tests pass with `-race`, lint
      clean.
77. **Pairing accepts `http://`** (desktop and mobile): tokens in clear text.
    HTTPS only (or an explicit, warned opt-in for a LAN address). Reported, medium.
    **Fixed** (branch `revision/issue-77-https-pairing`).
    - **Before:** confirmed: the shared pairing parser and the mobile one
      took `http://` as well as `https://`; the daemon's `--server` and the
      CLI's `config set server` took anything. nOS serves pairing links
      over https (Caddy), so an http:// one only comes from a mistake or
      an attack, and the device and refresh tokens then cross the network
      in clear text.
    - **Fix:** `CheckServerURL`: https:// with a host, and http:// only to
      this computer (loopback: nothing crosses a network; CI's sync test
      pairs with nosd on 127.0.0.1). Used by the pairing link, `--server`,
      `config set server`, and the engine's start, where an insecure saved
      address counts as not configured (not retried; pair again). The
      mobile parser has the same rule. No opt-in for an http:// LAN
      address: it would need a warned choice in the apps, and nOS always
      has https.
    - **After:** tests: https and loopback http are taken; http to a LAN
      address or a name, a lookalike `127.0.0.1.evil.io`, other schemes
      and empty addresses are refused, with a message naming https://;
      mobile: an http:// LAN link is refused, a loopback one taken (28
      pairing tests). sync-core tests pass with `-race`, lint clean; the
      desktop app builds; mobile type-checks.
78. **Tokens in plain JSON, written non-atomically** (`config.go`); a crash after
    refresh loses the rotated token; desktop silently falls back to defaults;
    tokens on command lines; log file 0644. OS keychain on desktop; atomic
    writes; tokens from stdin/file; 0600 logs. Reported, medium.
    **Part 1 fixed** (branch `revision/issue-78-config-tokens`); part 2,
    the OS keychain on desktop, below.
    - **Before:** confirmed: `Save` wrote the file in place
      (`os.WriteFile`); a parse error made the desktop app use defaults,
      and its next save wrote over the file with the tokens; nosd dropped
      the old refresh token at once, so a client that crashed between the
      refresh and its save had to be paired again; the daemon took
      `--pair <link>` and `--token <token>` on the command line, which
      every user sees in the process list; both log files were made 0644.
    - **Fix:** the configuration is written to a new file (0600), synced,
      and renamed over the old one. One that can't be read is moved aside
      (`config.json.unreadable-<time>`), the error says where, and the
      defaults then save to the usual place without touching it; the
      daemon goes on only when pairing again. nosd keeps the refresh token
      a refresh replaced for 10 minutes: a client that lost the new tokens
      refreshes again with it (a stolen one works only that long, and only
      until the next refresh). `--pair` and `--token` take `-` (standard
      input) or `@file`; a literal value still works, with a warning; the
      guide and CI's sync test use `--pair -`. The logs are made 0600, and
      an existing one is set so.
    - **After:** tests: a save leaves a 0600 file and no temporary one and
      reloads; an unreadable file is kept with its tokens and a save
      doesn't reach it; `--pair -`, `@file` and a warned literal; nosd: the
      previous refresh token works a minute later, not two rotations old,
      not after the window, the current one does. nosd and sync-core tests
      pass, sync-core with `-race`; lint clean; the desktop app builds and
      lints.
    **Part 2 fixed** (branch `revision/issue-78-keychain`).
    - **Before:** the desktop app kept the device and refresh tokens in the
      configuration file, plain JSON (0600 since part 1).
    - **Fix:** the configuration takes a `SecretStore`; the desktop app
      gives it the OS keychain (go-keyring: macOS Keychain, Windows
      Credential Manager, the Secret Service on Linux). Tokens in the file
      move into the keychain and leave the file, which says
      `tokens_in_keychain`; later loads read them back, refreshes update
      them. Without a usable keychain (no Secret Service) the tokens stay in
      the file and the log says so. Paired again while the keychain can't
      be read, the file holds the new tokens and stops pointing at the
      keychain's older ones; a save of other settings meanwhile keeps the
      pointer. The daemon, headless, keeps the file, and says so when it's
      given a configuration whose tokens the desktop app holds.
    - **After:** tests with a keychain in memory: tokens move in, the file
      has none, a reload reads them, a refresh updates the keychain only; a
      keychain that fails leaves the tokens in the file; pairing again
      without it wins over the keychain's old tokens; other saves without
      it keep the tokens reachable. The desktop
      adapter against go-keyring's mock. sync-core tests pass with
      `-race`; lint clean; the desktop app builds and lints, `go mod tidy`
      clean.
79. **Desktop shows no errors or conflicts**; `ListConflicts`/`ResolveConflict`
    unused. Add both views (UI direction D-6). Reported, medium.
    **Fixed** (branch `revision/issue-79-desktop-problems`).
    - **Before:** confirmed: the engine recorded conflicts and failed
      operations, but nothing read them back; the window had no place for
      either, its header said "Up to date" while files had failed, and the
      activity list showed every row as failed (found 133).
    - **Fix:** a conflict now records what was done (`kind`: both kept,
      not resolved, kept here, kept from nOS, names differing only in
      case) and the conflict copy's path; a path has one open conflict,
      the latest. The engine lists failed files and open conflicts of
      every share (`Problems`), retries one or all, and dismisses a
      conflict. The window: a line on the main screen ("2 files did not
      sync, 2 conflicts", Review) and a "Needs attention" screen with each
      conflict (what happened, the copy's name, Show in folder, Dismiss)
      and each failed file (its error, Retry, Retry all). Nothing there
      erases a file: both versions of a conflict are on disk and the user
      keeps one in the folder, so no confirmation is needed (DESIGN-APPS
      asks for a typed one where data is erased). The header says "Some
      files did not sync" while any did. Shared formatting moved to
      `format.ts`, the screen to `Problems.tsx`.
    - **After:** tests: open conflicts across shares, one per path, a
      dismissed one leaving and a new one coming back; an older database
      gains the columns and keeps its rows; failed files listed and
      retried one and all; the keep-both conflict records its kind and the
      copy's path; the engine's list carries share names (an id for a
      share no longer synced), retry and dismiss; a path leaving the share
      isn't opened; the reveal command per system. sync-core and desktop
      tests pass with `-race`, lint clean, the frontend type-checks,
      passes `check:ui` and builds. Captures with sample data (main, the
      screen, empty; light and dark at 1024 by 768, light at 480): no
      horizontal overflow. UI review by the nithron-site session (D-6):
      approved with three changes, made: group headings in the sans face
      at the label size, 560, in ink (mono stays for data), on Settings
      too; the back arrow with its word "Back" above the title, on
      Settings too; a failed file or activity row leads with a plain
      sentence (`PlainReason`: no space on nOS, file locked, this computer
      would not let NithronSync write it, nOS could not be reached, ...)
      and the raw error after it in mono. A table test covers the
      sentences for the client's real error texts.
80. **Desktop settings that do nothing**: the Sync toggle, metered connections,
    bandwidth limit (advertised in its README), poll interval until restart.
    Build them (D-4). Reported, medium.
    **Part 1 fixed** (branch `revision/issue-80-settings`): the bandwidth
    limit, the poll interval, the daemon and `sync_enabled`. **Parts 2 and
    3 fixed** (branch `revision/issue-80-metered`): the Sync switch, and
    metered connections (F-14); below part 1's notes.
    - **Before:** confirmed: nothing read `bandwidth_limit_kbps`; the sync
      loop read the poll interval once, at start; the daemon synced with
      `sync_enabled` false (run with such a configuration: it logged
      "Starting NithronSync daemon" and changed state until killed).
    - **Fix:** every transfer of the API and WebDAV clients goes through
      one token bucket (`golang.org/x/time/rate` v0.14.0, the Go team's;
      v0.14.0 because later ones need a newer Go than the modules declare),
      uploads and downloads together, set from the configuration. The
      engine's `ApplySettings` changes the limit for transfers under way
      and starts the poll wait again; the desktop app calls it when
      settings are saved. The loop reads the interval for each wait: unset
      is 30 s, under 5 s is 5 s (the documented minimum; it jumped to 30 s).
      The daemon exits 0 with a message when sync is off (its unit restarts
      only on failure).
    - **After:** tests: 48 KB at 16 KB/s takes about 2 s down, both ways
      share the budget, no limit is fast, a request whose context ends
      stops waiting; the WebDAV client's downloads go through its throttle;
      a settings change reaches the poll interval and the limit live and
      never blocks. The new daemon with sync off: the message, exit 0.
      sync-core tests pass with `-race`, lint clean, both modules tidy, the
      desktop app builds and lints.
    - **Before (2, 3):** confirmed in the source: `UpdateSettings` saved the
      Sync switch and nothing else, so syncing went on until a restart (and
      off at start, it stayed off until one); pairing again made a second
      engine on the same database without stopping the first; nothing read
      `sync_on_metered`, and nothing could tell a metered connection.
    - **Fix (2):** the app holds its engine behind a mutex; making one stops
      the current one first; the switch makes a new one, started when Sync
      is on, and off it only answers the lists. The window says "Sync is
      off" with Sync now and Pause disabled. Events go to the window only
      once it exists (Wails stops the process otherwise).
    - **Fix (3):** a `metered` package asks the system: NetworkManager's
      `Metered` over D-Bus on Linux (godbus, already in the desktop app's
      modules), `GetNetworkConnectivityHint` on Windows 10 2004 and later,
      Network.framework's path monitor on macOS (expensive or Low Data
      Mode); Unknown where the system doesn't say. The loop's own syncs wait
      while the connection is metered and the setting is off; Sync now and
      Retry still run; a system that doesn't say, or a failed check, holds
      nothing. The status carries the wait; the window says "Waiting for an
      unmetered connection" with the set's notice mark, and Settings
      explains the switch and that the limit covers uploads and downloads
      together. From the nithron-site review: the notice mark (off stays
      for "Sync is off"), the shorter words, and the Settings switch is now
      the identity's framed Off | On (a 1 px edge, 8 px corners, the chosen
      side ink, no knob, no animation) as on the phone, in place of the
      pill with a round knob. The sync docs (D-7) now describe the three
      settings and the two states, in the app and the daemon's file; the
      overview no longer lists bandwidth limits as not available.
    - **After (2, 3):** tests: the switch stops the running engine, the new
      one stays stopped and the status says off while the lists still read,
      on again starts one; the NetworkManager and Windows mappings; the
      check on this system (Linux: NetworkManager says not metered; Windows
      under Wine: unknown, no connectivity hint there; CI runs it on
      Windows and macOS); the hold for each setting and answer. sync-core
      and desktop tests pass with `-race`, lint clean on Linux and Windows,
      the frontend builds and passes `check:ui`. Captures with sample data
      (off, waiting, Settings; light and dark at 1024, light at 480): no
      overflow, Sync now disabled when off, the metered switch described
      by its help; a click on a side chooses it, a second click keeps it,
      Space turns it over. UI review by the nithron-site session (D-6).
81. **Exclude patterns ignored or out of step**: `cfg.ExcludePatterns` unused;
    the share's `exclude_patterns` and `max_sync_size` not decoded; client and
    server default lists differ. One list from the server. Reported, medium.
    **Fixed** (branch `revision/issue-81-excludes`).
    - **Before:** confirmed: nosd never filled `exclude_patterns` or
      `max_sync_size` in the share list (its test got neither); the client
      didn't decode them, never read `cfg.ExcludePatterns`, and kept two
      more default lists (the watcher's and the configuration's), matched
      by name and "**" only while the server matched name or path and had a
      special case for `.env`; a server change to a path the client left
      out was downloaded anyway. The docs described per-share exclude and
      size settings in the web UI, and a "Rescan local files" setting:
      neither exists.
    - **Fix:** one rule, written in both modules (`exclude.Match`,
      `matchExclude`) and tested with one vectors file
      (`clients/sync-core/exclude/testdata/vectors.json`): a pattern without
      "/" matches a name anywhere, one with "/" matches from the share's
      root, a left-out folder's contents are left out. One list: the
      server's, plus `desktop.ini` and `.env` (its special case made
      plain); the vectors pin it on both sides. nosd sends it and its size
      limit (50 GiB) with each share. The client matches each share with
      that list (the defaults from an older server), the user's own
      `exclude_patterns` on top (empty for a new configuration; an existing
      one keeps the old list there, so nothing changes for it) and its own
      `*.nstmp`; the watcher, the start-up scan and server changes all use
      it; a file over the limit isn't sent and fails with "The file is
      larger than nOS syncs." The docs say what is true.
    - **After:** tests: 27 vectors on both sides and the same default list;
      the share list carries the patterns and the limit; the client
      decodes them; a user-excluded path isn't downloaded and its delete
      isn't applied; the share's defaults apply; an upload over the limit
      isn't sent. nosd and sync-core tests pass (sync-core with `-race`),
      lint clean, the desktop app builds.
82. **The server never records conflicts** (`CreateConflict` has no callers):
    the mobile Conflicts screen is always empty. Reported, medium.
    **Fixed** (branch `revision/issue-82-server-conflicts`), as D-17.
    - **Before:** confirmed: `CreateConflict` had no caller; no route took
      a conflict from a client (a device's POST to `/sync/conflicts` got
      405, and the list stayed `[]`, run against main); the clients kept
      conflicts to themselves (sync-core in its own database, the phones
      as a pin's mark). Resolving only set a flag: no file changed, so the
      web interface's and the phone's "Kept the local version" would have
      been untrue. The store wrote its file in place, 0640.
    - **Fix:** a sync device reports a conflict it kept both versions of
      (`POST /sync/conflicts`: the file, the copy, both versions; nOS fills
      each version in from its own file when it is there). sync-core
      reports from `handleConflict`, Android and iOS after uploading the
      phone's copy; a report that fails is logged, and the conflict stays
      on the device's own list. A resolution changes the files on nOS under
      the same per-file locks as WebDAV's conditional writes: keep nOS's
      version deletes the copy; keep the device's puts the copy's content
      into the file (its inode, owner and ACLs stay, as with a delta, 36),
      only if the file is still the version the conflict recorded, then
      deletes the copy; keep both changes nothing. It needs write access.
      A conflict whose copy was on nOS and is gone closes by itself, and on
      the desktop one whose copy is gone from the folder leaves Needs
      attention: settled anywhere, settled everywhere. The store is written
      atomically (0600), keeps one open conflict per device and file, and
      drops resolved ones after 30 days. `merge`, never accepted, is gone
      from the types. The API docs and the client guide say what happens.
      From a review of the change (a Go reviewer agent): keep the device's
      version checks the copy against the hash the device reported (a copy
      still uploading isn't taken, then deleted); with no recorded version
      of the file, a file there now counts as changed; neither path is
      followed if it is a symbolic link (opened with `O_NOFOLLOW`, regular
      files only); a resolution replaces a "copy removed" closure that a
      list made while it ran; a missing share folder on the desktop (a
      drive not mounted) settles nothing; one device has at most 1,000 open
      conflicts. Left as they are: a failed write can leave the file
      part-written, as with a delta (36; the copy stays, so the choice can
      be made again), and a report that fails isn't sent again (the
      conflict stays on the device's own list).
    - **After:** tests: a report is listed for the device and the web
      interface, not for another device, and shows in the activity; a
      second report updates it; bad paths, an unknown share and a report
      from a session are refused; each resolution leaves the files it
      should (keep the device's in the same inode); a changed file or a
      missing copy is refused and nothing changes; a reader can't resolve;
      a deleted copy closes its conflict, one not yet uploaded doesn't; a
      partly uploaded copy is refused until it is whole; a link as the copy
      or the file is refused and its target untouched; a file that appeared
      after a report with none isn't overwritten; the store's cap, the
      resolution after a sweep, its 0600 file and the 30-day pruning.
      sync-core: the report goes up with the right versions, and the
      conflict leaves the desktop's list when the copy goes, not when the
      share's folder is missing (with `-race`).
      Android: the pass reports the conflict (OfflineSync 9/9); iOS the
      same test, run in CI. nosd and sync-core tests pass, the OpenAPI
      document is regenerated, web and mobile type-check.
83. **Pause/Resume** swaps channels without synchronisation: a race that can stop
    polling and leak the goroutine. Reported, medium.
    **Fixed** with 84 (branch `revision/issue-83-run-control`).
    - **Before:** confirmed, and worse: `Pause` and `Resume` closed and
      replaced `pauseChan` and `resumeChan` while the loop read them, with
      no lock. A test pausing and resuming from four goroutines against
      the loop (on the 80 branch, which this builds on): `WARNING: DATA
      RACE` under `-race`, and without it `panic: close of closed channel`
      in two of three runs, which ends the app. A pause and a resume close
      together could also leave the loop waiting on a channel nobody would
      close, a wait that didn't watch the engine's context. And a pass that
      had started set Syncing, then Idle, over a pause made meanwhile.
    - **Fix:** no channels: a pause is the engine's state alone, changed by
      compare-and-swap from the states it may replace (`transition`). A
      pass only sets Syncing from Idle, Syncing or Error, and Idle only
      from Syncing, so it never undoes a pause or a stop. The loop never
      blocks outside its `select`, which watches the context.
    - **After:** tests (with `-race`): 1,200 pause, Sync now and resume
      rounds from four goroutines leave the engine idle, syncing when
      asked and not while paused, and the loop and worker end with the
      engine; a pause during a pass stays.
84. **`SyncNow` goroutines pile up** behind the global lock. Reported, medium.
    **Fixed** with 83.
    - **Before:** confirmed in the source: every `SyncNow` (the loop's
      timer, Sync now, Retry, Retry all) started a goroutine per share,
      each waiting on `syncMu`; a slow pass and repeated presses queued
      them without limit, each to run a whole pass.
    - **Fix:** one worker runs the passes, a share at a time; `SyncNow`
      asks for one through a channel of one place, so requests while a
      pass waits are that pass. The worker starts with the loop and ends
      with the engine.
    - **After:** a test: 50 requests during a pass make one more pass,
      not 50. sync-core tests pass with `-race`, lint is clean, the
      desktop app builds, lints and passes its tests.
85. **Shares fetched only at start**; read-only shares synced as writable (403,
    retries, dropped). Refresh periodically; honour read-only. Reported, medium.
    **Fixed** (branch `revision/issue-85-shares`).
    - **Before:** confirmed in the source: the engine called `ListShares`
      once, in `Start`; a share made, renamed or taken away later, or a
      changed exclude list (81), waited for a restart. nosd's share list
      didn't say whether the user may change a share, so every local
      change in a read-only share was sent, refused with 403, retried and
      then failed.
    - **Fix:** nosd's share list carries `read_only`. The engine reads the
      list again every five minutes, from the sync worker (each read makes
      nosd count every share's files, so not on every poll), and follows
      it: a new share is watched and scanned; a renamed one has its folder
      renamed (unless a folder has the new name); a changed exclude list
      starts its watcher again; one no longer listed stops, its files
      staying. The watcher map has a lock now. A local change to a
      read-only share isn't sent: it fails at once, without retries,
      saying "You may only read this share on nOS, so the change stays on
      this computer." (Retry sends it once the share may be changed.)
    - **After:** tests: the share list says which share is read-only; a
      new share is watched with its folder made, a renamed one's files
      move, a changed exclude list gives a new watcher that uses it, a
      share no longer listed stops with its files kept; a read-only
      share's upload isn't sent and fails once with that reason. nosd and
      sync-core tests pass (sync-core with `-race`), lint clean, the
      desktop app's tests pass. The client guide says so.
86. **Counters**: pending uploads only grow; pending/conflict stats always 0.
    Reported, low.
    **Fixed** with 87 (branch `revision/issue-86-counters`).
    - **Before:** confirmed: a test on the current code got "2 waiting"
      for one upload queued by two events, and share statistics of all
      zeros with two uploads waiting, one failed and a conflict open. The
      counter went up for every event and scan entry and down only on
      some upload paths (not for an excluded, too large or failed one, nor
      a delete); the statistics counted `files.sync_status` values nothing
      ever writes.
    - **Fix:** "Waiting to upload" is the queue's count of operations not
      failed (`QueueCounts`), read when the window asks; the statistics
      take what waits and what failed from the queue and the open
      conflicts from theirs.
    - **After:** both tests pass: one upload for two events, none once
      sent; the statistics count two waiting, one failed, one conflict.
87. **`activity_log` never pruned**. Reported, low.
    **Fixed** with 86.
    - **Before:** confirmed: `PruneActivityLog` had no caller, so every
      file synced added a row for good.
    - **Fix:** the sync worker prunes it once a day: entries older than 30
      days go, and beyond the newest 20,000 (a first sync of a large share
      writes many in a day). Recent activity lists the newest first within
      the same second too (it ordered by a time with one-second steps).
    - **After:** a test: old entries and the oldest beyond the count go,
      the newest stay in order. sync-core tests pass with `-race`, lint
      clean, the desktop app's tests pass.
88. **Watcher `Stop` can panic** (closes `events` while a debounce callback
    sends). Reported, low.
    **Fixed** earlier, on 2026-11-30, by commit 14d6dda ("stopping the
    watcher no longer panics on a late debounce"); this entry wasn't
    marked then. `Stop` sets `closed` under `pendingMu` before closing the
    channels, and a debounce that fires late checks it under the same
    lock. Checked again: `TestStopWithPendingEvents` (50 watchers stopped
    with 20 events pending each, and one more after Stop) passes five
    runs under `-race`. The share refresh (85) now stops watchers while
    the engine runs, so this matters more than it did.
89. **Go client token refresh not coalesced** (parallel 401s race on a rotating
    token). Reported, low.
    **Fixed** (branch `revision/issue-88-90-sync-small`).
    - **Before:** confirmed: each request refused with 401 refreshed on its
      own. Refresh tokens rotate, so the others sent one already spent;
      nosd allows the previous one briefly (78), which lets two refreshes
      race and leave the older pair saved. A test with eight requests
      refused together against a server that rotates: 18 of 24 requests
      failed across three runs, with five to seven refreshes on a spent
      token each time.
    - **Fix:** refreshes are one at a time (`refreshMu`); a request whose
      refused token has already been replaced retries with the new one
      instead of refreshing. The refresh token is read under the
      configuration's lock (`GetRefreshToken`).
    - **After:** the test: one refresh, none with a spent token, every
      request answered, the new pair saved (three runs, `-race`).
90. **Conflict-copy names collide within one second.** Reported, low.
    **Fixed** with 89.
    - **Before:** confirmed in `handleConflict`: the copy is named to the
      second and moved there with `os.Rename`, which replaces what is
      there: a second conflict on the file within that second replaced
      the first copy, losing that version.
    - **Fix:** `freeConflictName` adds " 2", " 3", ... when the name is
      taken. The phones make at most one copy per file per pass, passes
      minutes apart, so they keep their names.
    - **After:** a test: the second copy of a file in the same second gets
      " 2". sync-core tests pass with `-race`, lint clean.
91. **Dead code and stale text**: the `ChangeRename` branch; unused WebDAV
    `Move`/`Copy`/`UploadReader`/`Stat`/`List`, `QuickHash`,
    `IncrementalHasher`, `ListPendingFiles`, `DeleteFilesByShare`, tray
    `UpdateStatus`; TODO in `tray_windows.go:111`; desktop README setup steps
    and tray icons. Reported, low.
    **Fixed** with 92 (branch `revision/issue-91-dead-code`).
    - **Before:** confirmed each: no caller outside tests for WebDAV's
      `UploadReader` (the idle test only), `Move`, `Copy`, `Stat`, `List`
      (and `RemoteFileInfo`), `QuickHash`, `IncrementalHasher`,
      `ListPendingFiles`, `DeleteFilesByShare` or the tray's
      `UpdateStatus`. The rename branch handled a change type nosd never
      sends (its change list compares snapshots: create, modify, delete).
      The tray's Settings item only showed the window (the TODO). The
      README described installers, an AppImage, a `.deb` and a `.dmg`
      that aren't made, `--minimized` and `--daemon` flags that don't
      exist, a tray with coloured cloud icons on every system (Windows
      only, one icon), pasting a device token (a pairing link now) and
      WebKitGTK 4.0, which Debian 13 doesn't have; the Makefile and
      `build-linux.sh` built against 4.0 too.
    - **Fix:** removed the dead code (the idle test sends its slow upload
      with a plain PUT) and the rename branch, its `OldPath` and the tests
      that fed it renames. The tray's Settings item opens the window on
      Settings (`ShowSettings`, a `nav:settings` event; not before
      pairing). The README says what is there; Linux builds use
      WebKitGTK 4.1 (`webkit2_41`), and the script's package depends on
      Debian 13's libraries.
    - **After:** sync-core tests pass with `-race`, lint clean; the
      desktop app vets and lints for Linux and Windows, its tests pass,
      the frontend type-checks and passes `check:ui`.
92. **The server sends absolute share paths** to devices
    (`sync_handler.go:418`). Reported, low.
    **Fixed** with 91.
    - **Before:** confirmed: each share in the sync list carried
      `share_path` (`/srv/shares/<name>`), which no client used except the
      CLI's share list.
    - **Fix:** nosd leaves it out; the client, mobile and web types drop
      it; the CLI lists id, name and sync; the API doc's example too.
    - **After:** the share list test checks that no `share_path` and no
      `/srv/shares` reach a device; nosd and sync-core tests pass, web
      and mobile type-check.
93. **Engine tests**: only `TestNeedsDownload`. Tests for every case above.
    Largest: `engine.go` 982 lines, `daemon main()` 184. Reported, medium.
    **Fixed** (branch `revision/issue-93-engine-split`).
    - **Before:** the tests came with each fix above: the engine has 41
      tests in 21 files now (63 to 92, each with its own). What was left:
      `engine.go` had grown to 1,175 lines and the daemon's `main()` to
      223.
    - **Fix:** `engine.go` split by what it does, code moved unchanged:
      `local.go` (the watcher's events, the queue, uploads and deltas up),
      `remote.go` (server changes, downloads and deltas down, deletes, the
      engine's own changes); `engine.go` keeps the engine, its state, the
      loop and conflicts (517 lines). The daemon's `main()` is a list of
      steps (29 lines): flags, logging, configuration, secrets, setup from
      the arguments, the checks that end it (not paired: 1, sync off: 0),
      the engine, the signal, the shutdown.
    - **After:** the split moves code only: the same declarations and the
      same lines before and after (compared). sync-core tests pass with
      `-race`, lint clean. The daemon built and run: `--version`, exit 1
      unpaired with its hint, exit 0 with sync off and its message, and
      against an unreachable server it retries, then stops cleanly on
      SIGTERM.

### Web interface
94. **NithronSync settings page** saves under device id "" (no device reads it);
    after a failed load, Save writes empty settings. Reported, high.
    **Fixed** (branch `revision/issue-94-sync-settings`), as D-18.
    - **Before:** confirmed, and wider: the page's pause switch,
      bandwidth limit and share choices went to `PUT /sync/config` from a
      signed-in session, which has no device, so they were saved under
      device id "". No client reads those settings at all: the phone asks
      `GET /sync/config` only for its device id, and every client applies
      its own settings (the desktop app's Settings, the daemon's file).
      After a failed load the form held empty values and Save wrote them.
      Its Downloads tab had "Coming soon" buttons, and its three
      documentation links went to `#`.
    - **Fix:** the page shows what is real: the shares that sync (each
      share's own setting, changed in the share), that pausing, the
      bandwidth limit and metered connections are set on each device, the
      security facts, and how to get the apps (the client guide on
      GitHub until the documentation site is published; WebDAV). The
      share list has loading, empty and error states. `PUT /sync/config`,
      which only this page used, is gone from nosd, the web API client
      and the docs; `GET` stays for a device's id.
    - **After:** nosd's tests pass (the route table without the PUT), the
      OpenAPI document is regenerated, the UI calls only served paths;
      the web app type-checks, lints, passes `check:ui` and its tests.
      Captures with sample data (three shares; none; nOS answering 500)
      in light and dark at 1280 and light at 480: no overflow. UI review
      by the nithron-site session (D-6): approved, with its notes made:
      the error row has the failed cross (the warning's square was drawn
      in red), says "Could not load the shares." with nOS's reason on a
      quieter line, the "Get the apps" text is in ink like the other text
      cards, and a long share name wraps (at 360 px it was cut to two
      letters; now the count moves under the full name).
95. **Snapshot and schedule dialogs** offer hard-coded subvolumes
    (`@`, `@home`, `@var`, `@log`). From the server. Reported, high.
    **Fixed** (branch `revision/issue-95-subvolumes`).
    - **Before:** confirmed, and worse than a stale list: the dialogs sent
      "@", "@home", "@var" or "@log" as the subvolume, nosd passed it to
      nos-agent as the path to snapshot, and the agent snapshots only a
      pool subvolume below `/srv` or `/mnt` (`snapshotTarget`): every
      snapshot and scheduled snapshot made from them was refused. No API
      listed what could be snapshotted. The backup guide showed the same
      names and an `@snapshots` layout nOS doesn't use.
    - **Fix:** `GET /api/v1/backup/targets` lists the shares whose folder
      is a Btrfs subvolume (on Btrfs, with inode 256, a subvolume root's),
      by name and path; shares made by nOS on a Btrfs pool are (D-11). One
      picker in both dialogs offers them by name, with the path under it;
      nothing is ticked at first; a path saved earlier that isn't a target
      any more is shown so it can be unticked; loading, empty and error
      states. The guide shows a real request and the real layout (each
      share's `.snapshots`, a `pre-restore` snapshot before a restore).
    - **After:** tests: the targets are the shares that are subvolumes, by
      name; none without a store; the check itself on this machine's
      Btrfs root (`/` is a subvolume, `/etc` isn't) and on a plain folder.
      nosd tests pass, lint clean, the OpenAPI document is regenerated;
      the web app type-checks, passes `check:ui` and its tests. Captures
      with sample data (three shares; none; nOS answering 500) of both
      dialogs in light and dark at 1280 and light at 400: no overflow. UI
      review by the nithron-site session (D-6): approved, with its notes
      made: with nothing picked the dialog's button looks unavailable
      (`aria-disabled`, keeping its focus) and a press says "Pick at least
      one share." at the list (the failed cross, `aria-describedby`); the
      load error keeps the "Shares" legend, with nOS's reason on a quieter
      line and "Try again"; the Snapshots lead and the schedule name's
      example no longer speak of "system" backups.
96. **Six app mutations fail silently** (no `onError`, no global handler).
    Reported, high.
    **Fixed** (branch `revision/issue-96-app-mutations`).
    - **Before:** confirmed: in the app's page (`AppDetails`), start, stop,
      restart, delete, rollback and the health check had no `onError`, and
      the query client has no global one: a refusal from nOS left the
      button as it was, without a word. A test that makes start and stop
      fail got no error message. Every other mutation in the web interface
      handles its error (a scan of all 83: the shared hooks are called
      with an `onError` or `mutateAsync` in a `try` at each call site).
    - **Fix:** each of the six says what failed and nOS's reason ("Could
      not start the app: …"). No global handler: it would say it twice
      where the call site already does.
    - **After:** the test passes for start and stop; the web app
      type-checks and lints.
97. **The contract check** ignores HTTP methods and matches loosely; it passes
    `GET /v1/apps/schema/{id}`, `POST /v1/pools`, `DELETE /v1/pools/{id}`, which
    nosd doesn't serve. Check method + path against the route table. Reported, medium.
    **Fixed** (branch `revision/issue-97-contract`).
    - **Before:** confirmed in both checks: `check-fe-api-paths` compared
      paths only, and in both a value the UI fills in matched any segment
      of a route, fixed ones included, so `/v1/apps/schema/${id}` passed as
      `/apps/{id}/logs`. With the rules below it finds four calls nosd
      doesn't serve, all in `nos-client.ts`: `GET /v1/apps/schema/{id}`
      (used: the install wizard's form, which nosd serves at
      `/apps/catalog/{id}/schema`), `GET /v1/pools/{id}/snapshots` (used:
      the pool's Snapshots tab, always empty since that route went, 30),
      `POST /v1/pools` and `DELETE /v1/pools/{id}` (unused).
    - **Fix:** a value the UI fills in matches only a parameter of a route;
      a fixed segment the same word or a parameter; a path given to
      `http.get/post/put/patch/del` must be served with that method. The
      schema path is the catalog's; the unused pool calls are gone; the
      pool's Snapshots tab lists the backup snapshots of subvolumes in the
      pool and takes one through the backup API (so it appears in the
      lists), with loading, empty and error states.
    - **After:** both checks pass with nothing listed as a known gap; the
      web app type-checks and its tests pass; the client contract file is
      regenerated (it was stale before this change too).
      UI review by the nithron-site session: approved, with its notes
      made: below 640 px each snapshot is one column, the name with its
      path under it, the path free to break (no sideways scroll at 360 px
      with a 31-character subvolume name); the two fields have labels
      over them and a path as the placeholder; the button is its own
      width.
98. **Focus pollers** in `globalNotice.tsx` multiply on each window focus; a
    nosd that is down never shows the banner. Reported, medium.
    **Fixed** (branch `revision/issue-98-focus-pollers`).
    - **Before:** confirmed with a test on the old code: after five window
      focuses it asked nOS 12 times in 20 s instead of twice (each focus
      started a loop beside the running ones), and with nOS not answering
      no banner came (only an HTML answer from a misconfigured proxy raised
      one). Its stop flag was a ref never reset, so after a remount the
      checks stopped for good.
    - **Fix:** one timer and one question at a time: a focus asks at once
      and restarts the 10 s wait. No answer (the network, a timeout) or a
      502, 503 or 504 shows "nOS is not answering", which goes when it
      answers again; a 401 or 403 is an answer. The stop flag belongs to
      each run of the effect.
    - **After:** three tests: two checks per 20 s after five focuses; the
      banner comes and goes; which errors count as no answer. The web app
      type-checks and lints.
99. **PoolDetails** has no error or not-found state (loads forever); leftover
    `(api as any)` check. Reported, medium.
    **Fixed** (branch `revision/issue-99-pool-details`).
    - **Before:** confirmed with tests on the old page: a failed pool list,
      or an id no pool has, left "Loading the pool" for good; mount
      options that couldn't be read left a spinner (the error was
      swallowed, behind an `(api as any)` check that was always true).
    - **Fix:** the page says it couldn't load the pools (nOS's reason, Try
      again), or that there is no such pool (with the way back to
      Storage); the mount options say they couldn't be read and why; no
      `api` cast; the toasts are imported, not loaded on the fly inside a
      `try` that hid a failure.
    - **After:** three tests, which fail on the old page; the web app's
      tests pass (63), it type-checks and lints.
      UI review by the nithron-site session: approved, with its notes
      made: every state keeps the breadcrumb and the title ("Pool tank";
      "No pool tank" when there is none), the breadcrumb being the way
      back; unreadable mount options offer "Try again" in place of "Edit",
      and say "Could not read the mount options." with the reason under it.
100. **Login error codes don't match nosd** (`setup.incomplete` vs
     `setup.required`; 423 never sent; `retryAfterSec` not parsed). With 1.
     **Fixed** with 1. Before: confirmed in `Login.tsx`/`auth.tsx` against
     `routes_auth.go` (nosd sends `setup.required` 403, `auth.totp.required` /
     `auth.totp.invalid` 401, 429 with `Retry-After`, and a locked account as a
     plain 401). Fix: the client reads `Retry-After` into `retryAfterSec`;
     Login and auth match `setup.required` and the TOTP codes by code, not by
     message text; a wrong two-factor code says so; the dead 423 branches are
     gone. After: three tests in `nos-client-refresh.test.ts`. (The 429 body
     itself is malformed JSON in nosd: issue 5.)
101. **Four API client layers**, 13 unused `http.*` groups, `NOS_ENDPOINTS`
     unused, six unused dashboard hooks (two with wrong shapes). One client.
     Reported, medium.
     **Fixed** (branch `revision/issue-101-api-client`).
     - **Before:** counted again: the dashboard hooks had gone with earlier
       work; eight `http.*` groups had no caller (storage, disks, shares,
       smb, scrub, balance, jobs, and all of smart but its test calls); the
       client was also exported as `api` and `nos`; and `NOS_ENDPOINTS`, a
       list of endpoints kept by hand, was what the contract check read
       instead of the client's calls, so the check followed the list, not
       the code (the contract file was stale: 97).
     - **Fix:** the unused groups and the unused pool calls are gone; one
       name, `http` (the five files that said `api` say `http`); no hand
       list: the extractor reads the client's own calls. That is the one
       client: the axios instance, its `get/post/put/patch/del`, the
       groups pages use, and the domain modules in `src/api` that call it.
     - **After:** the contract check passes on the client's real calls
       (one it found, the unused `POST /v1/pools`, removed), the path check
       too; the web app's tests pass (60, the client spec's group list
       updated), it type-checks.
102. **Modals without focus handling** (BackupSchedules, Snapshots ×2, the
     alerts drawer). Use the shared dialog. Reported, medium.
     **Fixed** (branch `revision/issue-102-dialogs`).
     - **Before:** confirmed in a browser on the old dialogs (create
       snapshot, create schedule, the alerts panel): no accessible name,
       focus stayed behind them on the page, Escape didn't close them, and
       focus didn't come back to the button that opened them; the schedule
       dialog let Tab leave it.
     - **Fix:** the snapshot, restore and schedule dialogs use the shared
       dialog (Radix: focus moved in and kept there, Escape and the close
       button, focus returned; not while it is working); the alerts panel
       is a Radix dialog at the right. Their titles name them.
     - **After:** the same browser check: each is named, takes the focus,
       keeps it through 25 Tabs, closes on Escape and gives the focus back
       to its button. The web app's tests pass, it type-checks and lints.
       UI review by the nithron-site session: approved; its note made: the
       snapshot dialog starts on itself (its shares load after it opens),
       so the first Tab reaches the first share, not the last field.
       Checked as it asked: the close button is 24 by 24 with a visible
       focus ring; the schedule dialog's buttons can be scrolled to at
       1280 by 900 and at 400; the alerts panel is full width at 400 with
       its close button in reach.
103. **Inputs without labels** (SyncEncryption, BackupSchedules ×12,
     PoolDetails, SyncSharing, AppInstallWizard, Updates channel select,
     AppCatalog search, Snapshots). Reported, medium.
     **Fixed** (branch `revision/issue-103-labels`).
     - **Before:** a scan of every `<input>`, `<select>`, `<textarea>` and
       Radix select trigger in `src/` (skipping the shared components and
       tests) for a name (`aria-label`, an id a `<label htmlFor>` names, or
       an enclosing `<label>`) found 30 without one: the ones reported
       (SyncEncryption has none left) and more in ShareForm, Setup,
       SyncActivity, SyncDevices and the schedules settings. Most had a
       visible label beside them that wasn't tied to them.
     - **Fix:** each field is named with the words already beside it. The
       scan is a check, `web/scripts/check-labels.mjs`, run by
       `npm run check:ui` in CI: a new field without a name fails it.
     - **After:** the check passes; the web app's tests pass, it
       type-checks.
104. **Icon-only buttons without names** (SharesList, SyncEncryption ×2,
     SyncSharing ×2). Reported, medium.
     **Fixed** with 105 (branch `revision/issue-104-icon-buttons`).
     - **Before:** a scan found ten buttons whose only content is an icon
       and that have no name: SharesList's actions, SyncSharing's members,
       delete and remove-member, AppCatalog's open, AppDetails' back,
       AppInstallWizard's show-value, NetworkSettings' remove-peer and
       open-site (SyncEncryption's are gone with that page's rework). The
       new check finds eight of them on the old pages (two sit inside
       conditionals it doesn't read).
     - **Fix:** each says what it does and to what ("Delete Photos",
       "Actions for docs", "Back to apps"; the show-value button is a
       toggle with `aria-pressed`). `check-labels.mjs` (103) also fails on
       a button whose only content is an icon element and has no name.
     - **After:** `check:ui` passes; the web app's tests pass.
105. **Shared folders delete without confirmation** (SyncSharing). Reported, medium.
     **Fixed** with 104.
     - **Before:** confirmed: the delete button deleted the shared folder
       at once.
     - **Fix:** it asks first, with the shared confirmation: "Delete the
       shared folder <name>? Its members lose access to it. The files stay
       in the share." (nosd removes the record only; checked in
       `DeleteSharedFolder`).
     - **After:** type-checks and lints; the confirmation is the one the
       other deletes use.
106. **Emoji used as icons** in Setup (📚 💬 🐛 ✅); link to
     `docs.nithron.com` instead of `nos.nithron.com/docs/`. Pixel icons per
     D-6. Reported, low.
     **Fixed** (branch `revision/issue-106-setup-emoji`).
     - **Before:** confirmed: the setup page's three links began with 📚,
       💬 and 🐛, and its last step showed ✅; the documentation link went
       to `docs.nithron.com`, and "Community" to GitHub Discussions, which
       are off for the repository (both dead).
     - **Fix:** the links are words, underlined as the breadcrumbs are,
       each a 24 px target; the last step shows the set's OK mark.
       Documentation goes to the docs on GitHub until
       `nos.nithron.com/docs/` is published (it answers 404 today). The
       Community link is left out until Thiago names the place (pointing
       the first screen at a Discord server is his call; asked on the
       status page). From the UI review: no exclamation marks ("Welcome to
       nOS", "Setup complete"), and the first step's button says
       "Continue". No other emoji is left in the web interface (searched).
     - **After:** type-checks, `check:ui` passes; captures in light and
       dark at 1280 and light at 400, no overflow. UI review by the
       nithron-site session (D-6).
107. **Cleared number fields send null** (BackupSchedules). Reported, low.
     **Fixed** (branch `revision/issue-107-number-fields`).
     - **Before:** confirmed: the schedule form read its ten number fields
       with `parseInt`, so a cleared field became NaN; the frequency fields
       showed it as 0 (`|| 0`) while NaN went in the request as `null`.
     - **Fix:** a cleared field shows as empty; Save checks the numbers the
       frequency needs and the retention counts (whole, in range) and says
       which one is wrong instead of sending it (`backupScheduleNumbers.ts`).
     - **After:** three tests (cleared shows empty; each wrong number is
       named; a complete schedule passes); type-checks, lints, `check:ui`.
108. **Setup.tsx is 1454 lines**; nine more files over 550. Split while
     fixing. Reported, low.
109. **`any`**: 182 lint warnings (`nos-client.ts` 32, `PoolDetails` 21,
     `Dashboard` 12…). Typed while fixing each file. Measured, low.
110. **Test gaps**: nothing tests the 401 path, Updates, AppDetails, Dashboard,
     vitals, Users, SharesList, DiskHealth or the Sync pages; 22 tests skipped
     (auth-e2e, setup-flow, PoolMountOptions); the placeholder test scans one
     file. Reported + measured, medium.
111. **Dead link** to `/docs/dev/observability`; fields nosd never sends
     (`changelog_url`, `repository`). Reported, low.
     **Fixed** with 113 to 116 (branch `revision/issue-111-116-web-small`):
     the dashboard's "Troubleshooting" link goes to the help page the
     app has (`/help/proxy`); the app catalog's "Source" link and the
     Updates page's changelog link, which read fields nosd never sends,
     are gone with the field from the types.
112. **Duplicated helpers**: `formatBytes` ×11, `formatUptime` ×4. Reported, low.
     **Fixed** (branch `revision/issue-112-format-helpers`): one
     `formatBytes` and one `formatUptime`, in `lib/format.ts` (base 1024,
     B to PB, one decimal without a trailing ".0", "-" for no value). The
     modules that exported a copy (`lib/utils`, `api/sync`, `api/updates`,
     three hooks) re-export it, so their importers didn't change; the pages
     with their own copy import it; Settings keeps "Unknown" for a value
     nOS didn't give. Some sizes now read "4.5 GB" where one copy said
     "4.50 GB". Tests for both; the web app's tests pass, it type-checks,
     lints and passes `check:ui`.
113. **Dead files and shims**: `status-pill.tsx`, `textarea.tsx`, the `Toasts`
     shim, unused exports in `api/sync.ts` (15), `api/encryption.ts` (6),
     `api/net.ts` (5). Reported, low.
     **Fixed** with 111: `status-pill.tsx` and `textarea.tsx` (no
     importer) are deleted, and the `Toasts` stub (it rendered nothing)
     with its two uses; `api/encryption.ts` was already gone; 16 unused
     functions and the 10 types only they used are out of `api/sync.ts`,
     the five unused hooks out of `api/net.ts`. The web app type-checks.
114. **Cross-tab logout** listens for a key nothing writes. Reported, low.
     **Fixed** with 111: signing out writes the key the other tabs listen
     for (a new value each time, so the event always fires), and they
     sign out too.
115. **Setup check runs twice** on `/login`. Reported, low.
     **Fixed** with 111: on `/login` the setup state was asked by the auth
     provider, by a guard around the route and by the page itself (three,
     plus the health check, 98). The auth provider already sends a first
     boot to `/setup` from any page; the guard and the page's own check
     are gone. Checked in a browser: the login form shows, with one
     setup check from the provider and one from the health check (twice
     each under the development server's strict mode).
116. **Dead debug output** (`__DEV__` never defined). Reported, low.
     **Fixed** with 111: the three `__DEV__` lines (never defined, so they
     never ran) are removed.

### Mobile
117. **npm audit**: `image-size` (high, DoS) and the React Native CLI chain (6
     low), all build tooling. Update with the next React Native upgrade.
     Measured, low.

### Found while fixing

152. **Two pages broke at a phone's width, and the dashboard's shares
     widget gave React two rows the same key.** Found capturing screens
     with made-up data for nithron.com (2026-12-05). At 390 px, Updates
     squeezed "Check for updates" into three lines, broke each snapshot's
     id at every hyphen and wrapped "Roll back"; the firewall rules put
     their words one per line beside the badges, the source list ran off
     the edge, and the tabs cut off "HTTPS/TLS". The shares widget keys
     its rows by share name, but a share on SMB and NFS is two rows.
     **Fixed** (#149): the header wraps, the snapshot id is one
     monospace line that breaks evenly, the actions keep their words and
     drop below on a narrow screen; the rule rows wrap with the badges
     under the words and the source list wrapping at its commas; the tab
     strip scrolls; the rows are keyed by name and protocol, with a test
     that fails on the duplicate key without the fix.

153. **The 404 page and the snapshots list didn't fit a phone's width.**
     Found capturing the new icons (2026-12-05). The 404 page had no
     side margin, so its text touched the screen's edge. The snapshots
     list put each snapshot's path, details and actions in one row: the
     page grew wider than the screen and opened scrolled sideways (seen
     behind the restore dialog). **Fixed** (#150): the 404 has its
     margin; the snapshots header wraps, each path breaks where it must,
     the details wrap, and the actions go below on a narrow screen.

143. **Alert channels gave their secrets out, and reading one destroyed
     them.** `GET /monitor/alerts/channels` answered every channel with
     its SMTP password, webhook signing secret and ntfy password or token
     in the clear. `GET .../channels/{id}` "masked" them by writing `***`
     into the engine's own channel, so one read replaced the real
     password in memory and the next save wrote `***` to
     `channels.json`: mail stopped with nothing said. Webhook headers
     (often `Authorization`) were never masked. Found mapping the alert
     code for F-11.
     **Fixed** (branch `revision/found-143-channel-secrets`): the engine
     hands out only masked copies (list, get, create and update answers);
     secrets and every webhook header value read `***`. An update that
     sends a secret back as `***` or leaves it out keeps it; a new value
     replaces it. Before: `TestChannelSecretsAreWriteOnly` and
     `TestWebhookHeadersAreWriteOnly` fail ("the create answer shows the
     password", the header token shown). After: both pass.
142. **Main's UI check failed after two green merges.** #125 made
     `check:ui` refuse a form field without a name it can read in the
     source; #134, built before it, labels the network dialog's fields
     with `htmlFor={editable ? id : undefined}`, which the check cannot
     read. Each passed alone; merged together on 2026-12-03 they fail on
     main ("InterfaceDialog.tsx:70: <Input> has no label"). Found
     rebasing F-2 onto main.
     F-10 part a (#138, merged the same evening) added a second one: the
     restore dialog's pick box. A file's box had its name as a label; a
     folder's had none at all, since its name is the button that opens
     it, so a screen reader announced an unnamed checkbox.
     **Fixed** (branch `revision/found-142-interface-label`): the network
     field's label has an id and the field names it with
     `aria-labelledby`; every pick box is named by its entry's name. Before:
     `npm run check:ui` fails on both ("InterfaceDialog.tsx:70" and
     "FilesTab.tsx:231: <input> has no label"). After: "labels: every
     form field has a name", and the whole check passes.
141. **A backup schedule couldn't be switched on or off.** The Backup >
     Schedules switch sends `{"enabled": false}` with PATCH, and nosd took
     the body as the whole schedule: without a name or shares it was
     refused as invalid, every time. Found doing F-10 part b (a schedule's
     destination is set the same way). **Fixed** (branch
     `revision/f10b-replication`): the body's fields go over the schedule
     as it is. Before: `TestScheduleUpdateIsAPatch` answers `switch off:
     500 {"error":"invalid schedule: schedule name is required"}`. After:
     the switch and the destination each change only themselves; an
     unknown schedule answers 404.
140. **A failing disk showed no SMART data at all.** smartctl's exit
     status is a bit mask: bits 0 and 1 mean it couldn't run or open the
     device, the others report the disk's own state (failing, attributes
     below threshold, errors logged) with the output complete. nos-agent
     took any non-zero status as a failure, so for exactly the disks that
     report trouble it answered an error, and Disk Health showed them as
     "unknown"; a self-test started on such a disk answered 500 although it
     ran. The scan script had the same test. Found doing F-2. **Fixed**
     (branch `revision/f2-smart-test-schedule`): output is read unless bit 0
     or 1 is set (a test start: 0 to 2). Before: `TestSmartctlExitStatusBits`
     with the old rule: `a failing disk: {Passed:<nil> ...} exit status 136`.
     After: it reads the failing disk (passed false, last self-test failed)
     and still refuses exit status 2; the two scripts checked against a fake
     smartctl that exits 136.
139. **A delta upload could overwrite a checked write made meanwhile.** The
     delta endpoint checked the base version and then rebuilt and wrote the
     file without the per-file write lock that WebDAV's checked writes and
     conflict resolutions take (#70, 82): a checked PUT made between the
     delta's check and its write was silently overwritten, the lost update
     #70 is there to stop. Found mapping the sync protocol for F-1.
     **Fixed** (branch `revision/found-139-delta-lock`): the check and the
     write happen under the file's write lock. Before:
     `TestDeltaWaitsForTheFilesWriteLock` fails with the lock line removed
     ("the delta didn't wait for the write in progress"). After: it passes:
     the delta waits for the write, then sees its version and answers 412.
138. **The sync end-to-end test failed while the delta worked.** It
     checked the client's log for "Delta upload" the moment the server's
     file matched, but the client writes that line only after nosd
     answers, so the check could run first. Found on #120's E2E job
     (`FAIL: the change went up whole, not as a delta`), whose log shows
     the delta POST answered 200 and, later in the client's output,
     `"sent_bytes":4194304,"saved_bytes":5242880,"message":"Delta upload"`.
     **Fixed** (branch `revision/found-138-delta-log-race`): the check
     waits for the line like the others. Before: a pass or a fail
     depending on timing. After: it waits up to the script's timeout.
137. **The README called nOS "open-source".** nOS is source-available
     under the Nithron Community License, never "open source" (Thiago's
     rule). Found by a reviewer of the website, reported by the
     nithron-site session. **Fixed** with 94: README line 8 says
     "source-available (Nithron Community License)"; no other text in the
     repository calls nOS open source (searched; Jellyfin's template says
     it of Jellyfin, which is).
136. **nosd's writes into a share follow a symbolic link made after the
     path was checked.** `ResolveInShare` refuses a link that leaves the
     share, but the delta upload (`applyDelta`) and WebDAV
     (`shareFileSystem.OpenFile`) then open the path without
     `O_NOFOLLOW`: someone who can make links in the share (a shell or an
     SMB user) could swap the file for a link between the check and the
     open, and nosd would read or write the link's target. Found by the
     review of 82, confirmed in the source. **Fixed** (branch
     `revision/found-136-nofollow`): `OpenInShare` opens a share's file
     with every part of its path resolved inside the share by the kernel
     in the same call (`openat2` with `RESOLVE_BENEATH`; on a kernel
     without it, the last part isn't followed, `O_NOFOLLOW`). WebDAV's
     file opens and the delta upload use it; the conflict resolution (82)
     already opened without following. A link inside the share that stays
     inside still works. Before: a plain `os.OpenFile` after the check
     follows whatever is there by then. After: tests: a file and an
     inside link open; a link out, as the file or as a folder on the path,
     and `..` are refused; and with the check passed and the folder then
     made a link out, the open itself refuses it and the file outside is
     untouched. nosd tests pass, lint clean. Left as they are: WebDAV's
     mkdir, delete and rename still act on the checked path (a narrower
     window, on names, not contents).
     review of 82, confirmed in the source. Open.
135. **CI never ran the desktop app's own tests.** The desktop job built
     and linted `clients/desktop`, but no step ran `go test` there, so the
     keychain (78), problems (79) and Sync switch (80) tests ran only on a
     developer's machine. Found while adding the switch's test. **Fixed**
     with 80 parts 2 and 3: a "Desktop app tests" step on Linux, Windows
     and macOS, with each system's build tags. Before: no `go test` in the
     job (confirmed in `ci.yml`). After: actionlint finds nothing new; the
     tests pass locally with the Linux tags; CI runs them on all three.
134. **A sync-core test failed on Windows, so main's Windows job did.**
     `TestSaveIsAtomic` (78) wanted the configuration file at mode 0600;
     Windows has no Unix permission bits and reports 0666. The file is
     private there by its folder, in the user's own profile. #103 merged
     before its Windows job finished, and #105 then failed on it. Found
     following #105's Windows failure. **Fixed** (branch
     `revision/found-134-windows-perm`): the mode is checked where the bits
     exist. Before: CI's `--- FAIL: TestSaveIsAtomic`, the same under Wine.
     After: it passes under Wine and Linux; the api, daemon, hash and
     watcher tests also pass under Wine (db and engine need cgo: CI).
133. **The desktop app's activity list showed every row as failed.**
     `GetRecentActivity` returned sync-core's `db.Activity`, which has no
     JSON names, so the window got `ID`, `Path`, `Status` and read `id`,
     `path`, `status`: undefined, so each row was "Failed" with no path
     and no key. Found while fixing 79. **Fixed** there: the app sends
     `ActivityResponse` with the names the window reads. Before: the
     struct had no tags (confirmed in the source). After: a test marshals
     a row and finds `"id"`, `"path"`, `"status"`, `"action"`,
     `"bytes_transferred"`, `"created_at"`. (`GetStats` has the same gap;
     the window doesn't use it yet, item 86.)
132. **Camera upload declared MediaStore's size, which can lag.** The
     Android camera upload sent a photo with `Content-Length` from
     MediaStore's `SIZE` column. Right after a photo is written that column
     can still hold the old value (0), OkHttp then refuses the longer body,
     and the upload fails until a later run. It made the on-device test
     `cameraUploadSendsNewPhotosByMonth` fail now and then with `Retry`
     (CI, #76 and #79, both changes that don't touch the app). Found
     following those failures. **Fixed** (branch
     `revision/found-132-camera-size`): the length comes from the file
     itself (`openFileDescriptor(...).statSize`, MediaStore's `SIZE` only
     if unknown), for the existence check and the upload. The test's
     assertion now shows the message the worker keeps, so a retry says
     why. Before: two CI failures in a day, `expected Success but was
     Retry`, with no reason shown. After: the app and its device tests
     compile; the emulator job runs it in CI on every change.
131. **The network settings target a stack nOS doesn't run.** The
     installer (debian-installer's `netcfg`) sets up ifupdown:
     `/etc/network/interfaces` with DHCP on the first interface. Nothing
     installs NetworkManager or enables systemd-networkd (the late command
     and the package lists don't touch the network). The agent's settings
     therefore take the systemd-networkd path: they write
     `/etc/systemd/network/10-<iface>.network` and restart
     systemd-networkd, which then runs beside ifupdown's DHCP client until
     the next boot, when it stays disabled and the setting is gone. The
     first-boot guide names `/etc/systemd/network/*.network` as the network
     configuration. Found doing 55. **Fixed** in two parts (D-16, D-19):
     the system (branch `revision/found-131-networkd`) and the web UI
     (branch `revision/found-131-networkd-ui`, drawn by the nithron-site
     session). The web UI had no way to change an interface: Network and
     remote access now opens with "Network interfaces" (each interface's
     state, address, DHCP or static, MAC, gateway, DNS; Edit for admins),
     a dialog for DHCP or a static address, a banner while a change waits
     (Keep, Revert now, the time left), and, when the change took the
     page's address, a panel saying where nOS is now with a link to
     `/network/keep` there, a public page that keeps it with the page's
     token. The first-time setup's network step keeps its change the same
     way. Before: `configureInterface` in the web client had one caller
     (setup), whose change would now be reverted after 90 seconds. After:
     unit tests for the address checks and the token; contract and UI
     checks pass; the captures (every state, light and dark, 1280 and
     400, and the setup step at 400) approved by the site session after
     its four notes were made.
     - The installer's late command moves the interface the installer set up
       (DHCP, or a static address with its netmask, gateway and DNS) into
       its `/etc/systemd/network/10-<iface>.network`, keeps only the
       loopback in `/etc/network/interfaces`, enables systemd-networkd and
       systemd-resolved (added to the ISO) and points `/etc/resolv.conf` at
       resolved. No interface from the installer: wired interfaces use DHCP
       (`90-nos-dhcp.network`).
     - The agent, when systemd-networkd runs, writes the interface's file
       and runs `networkctl reload` and `networkctl reconfigure <iface>`
       (only that interface) instead of restarting systemd-networkd. The
       previous file and the deadline are saved first
       (`/var/lib/nos-agent/network-pending.json`); unless confirmed within
       90 seconds the previous file is back and applied, also after an
       agent restart. One change waits at a time (409). New actions
       `network.interface.confirm` and `network.interface.revert`.
     - nosd answers a change with 202, the deadline, the token and the
       interface's address (after a DHCP change, the one the DHCP server
       gave, if within 20 s). `POST /api/v1/network-confirm` keeps it (no
       session; 403 for another token, 410 when it's too late),
       `POST /api/v1/network/keep` keeps it for a signed-in admin (the page
       may have been reloaded and lost the token),
       `POST /api/v1/network/revert` puts it back now (admin),
       `GET /api/v1/network/pending` says whether one waits. The interfaces
       now report their real gateway (the kernel's default route) and DNS
       servers (systemd-networkd's state for the link); they were empty.
     - The ISO test finds the interface on DHCP, makes the DHCP address
       static without confirming and waits for the revert, makes it again
       and confirms with the token and no session, powers the machine off
       through QEMU's monitor, boots it and finds the address static.
     - Before: the agent wrote `10-<iface>.network` and restarted a
       systemd-networkd that nothing enabled, beside ifupdown's DHCP client,
       and the setting was gone at the next boot; a wrong address left the
       machine unreachable. After: agent tests (kept when confirmed,
       reverted when not, a new file removed on revert, one change at a
       time, a failed apply restored at once, a change left waiting
       reverted when the agent starts), nosd tests (the page's token keeps
       it and isn't handed out, a wrong token, too late, revert now,
       validation), the late command run on a DHCP, a static and an empty
       `interfaces` file; the ISO test in CI.
130. **An unused agent route ran `btrfs check --repair`** on any absolute
     path, given `advanced` and `confirm=REPAIR`. Nothing in nOS called
     `/v1/btrfs/check-repair`, btrfs's own documentation warns against
     `--repair` without expert advice, and a time limit (53) would kill a
     repair halfway. Found doing 53. **Fixed** there: the route and its
     handler are removed. Before: registered in `server.go`, no caller in
     nosd, the web or the clients (searched). After: gone; agent tests
     pass.
129. **A rate-limit test failed in some shuffled orders.**
     `TestOTPAndLoginRateLimitIntegration` (limit of 2 setup-code tries)
     used the package's shared rate-limit file, which held other tests'
     tries from the same test address; with `-test.shuffle
     1796059770157378631` it got 429 on its second try. Found running 38's
     tests shuffled. **Fixed** there: the test has its own rate-limit and
     sessions files. Before: that seed failed; after: it passes, as do
     twelve more shuffled runs, six of them with 32's one store per file.
128. **CI steps that tested nothing** (the ISO job):
     - "Unit tests: Shares ACL and templates" ran `go test ./pkg/shares/...`,
       a package removed in phase 3, and turned the failure into a pass;
     - two "VM only" E2E steps (shares, the app catalog API) had `if: false`
       and also passed on failure.

     Found while writing 24. **Fixed** there: the three steps are removed,
     with the two scripts only they ran. The same ground is covered for
     real by the live passes (SMB, apps) and the ISO install test.
127. **NFS clients could reach a share only by luck** (no user IDs anywhere).
     Shares are folders with mode 2770 and ACLs for their owners' and
     readers' Unix accounts. An NFS client is let in by the user ID it
     sends, but nOS showed no user's ID. The guide said a client just
     mounts, and offered an "all squash" option and a "LAN by default" rule
     that don't exist. Found writing the NFS client part of 22. **Fixed**
     there (D-14):
     - the API reports each user's `unix_uid` and Users shows it as "User
       ID (NFS)";
     - the guide explains user IDs, and that a network is required.

     Before: no field, and the client test had no ID to act as. After: unit
     test for the field; the ISO test mounts and reads as that ID.
126. **A public HTTPS domain was always answered with the LAN site's
     self-signed certificate** (`caddy_site.go`). Caddy got the Let's
     Encrypt certificate, but nOS's `:443` site loads its own certificate
     with `tls <cert> <key>`. In Caddy 2.6.2, Debian's and so nOS's, that
     makes the one TLS connection policy, a catch-all that pins that
     certificate for every name. Found by the ACME pass of 22. **Fixed**
     there: the domain's site block has TLS options of its own (`protocols
     tls1.2 tls1.3`), so Caddy gives it a policy matched on its name, ahead
     of the catch-all. Before: `caddy adapt` showed only the catch-all
     policy, and curl got "self-signed certificate" for the domain. After:
     a policy for the domain comes first, the domain is served with the
     CA's certificate, and the LAN site keeps its own. Unit test for the
     block; the live pass checks the certificates.
125. **An alert mail's headers took the rule name and addresses as typed**
     (`pkg/alerts`: a line break in a rule name, the subject or an address
     started a header of its own, a Bcc for instance, or broke the
     message). Only admins set them, so this is correctness more than
     exposure. Found reading the mail code for the alerts pass of 22.
     **Fixed** there: the message is built in one place, and each header
     value has its line breaks turned into spaces. Before: the new unit test
     (a subject and a recipient carrying `Bcc:` after a line break) fails to
     build against the old inline code; after: one line per header. Go's
     `net/smtp` already refuses line breaks in the envelope.
124. **An SSH key for a backup destination failed when pasted without its
     final newline** ("error in libcrypto", "Permission denied (publickey)").
     A key copied from a terminal or a form usually loses it. Found by the
     backup pass of 22. **Fixed** there: the key is checked (`-----BEGIN …
     PRIVATE KEY-----` to `-----END`; a 400 otherwise), given Unix line ends
     and a final newline. Before: replication exited 255 with that error.
     After: it replicates; unit test with CRLF and a missing newline.
123. **No backup schedule could be made, and none ever ran** (`pkg/backup`:
     the scheduler was built `cron.WithSeconds()`, six fields only, while
     every schedule becomes five fields. Making an enabled schedule answered
     500 "failed to schedule job", and one loaded at startup was logged and
     skipped). Found by the backup pass of 22. **Fixed** there: one parser
     (seconds optional) for validation, the next run and the scheduler.
     Before: the new test (every frequency type) fails. After: it passes, and
     a schedule every 10 s runs live with its retention pruning.
122. **The sync watcher could panic when stopped** (`watcher.go`: a
     debounce timer firing after `Stop` sent on the closed events channel;
     "panic: send on closed channel" in CI, on unrelated PRs). **Fixed**:
     `Stop` stops the pending timers and marks the watcher closed under the
     timers' lock; a late timer or event is dropped. Before: the new test
     (50 stops with pending events) panics. After: it passes, with the race
     detector.
121. **App status and health never saw a container, so every app upgrade
     rolled back** (`nos-app-helper.sh compose_ps`: it named the Compose
     project after the folder it got, `/srv/apps/<id>/config`, so it asked
     for `nos-app-config`. It also read `ps --format json` as one array,
     which Compose 2.21 and later print as one object per line). App status
     said "stopped", the health monitor's parse failed, and an upgrade's
     health wait never saw "running": it rolled back after 60 s. Found by the
     lifecycle steps of 22. **Fixed** there: the project is `nos-app-<id>`,
     the output becomes one array either way, and status counts running
     containers (`--all`, so a stopped app reads stopped). Before: upgrading
     whoami answered 500 "Upgrade failed and was rolled back". After: the
     live apps pass upgrades it.
120. **The Android app crashed as soon as it was paired** (`RootNavigator`
     passed the tab bar component as `tabBar`, which the navigator calls as a
     function, so its hooks threw "Invalid hook call"; every pairing ended on
     the error screen, on main too; the JS tests never render the
     navigator). Found on the emulator while fixing 19. **Fixed** there: the
     bar is rendered as a component; before, main's APK hit the error after
     pairing; after, pairing, Files, folders, files, On this phone and
     Settings run without one (the status page captures come from it).
119. **Every backup restore stopped nosd, nos-agent and Caddy** (nosd
     `pkg/backup/restore.go`: every path starts with "/", so the services
     for "/" were always added; the agent stopped itself in the middle of
     the restore it ran). Found while fixing 7 part 3. **Fixed** there: a
     restore stops only what can hold a pool subvolume's files (Samba and
     NFS, or Docker for app data), and the agent refuses any other unit.
118. **Renaming a sync device that doesn't exist answered 200 with `null`**
     (`UpdateDevice`, found by the route walk in 4). **Fixed** with 4: 404 when
     the device isn't found, 403 when it isn't the caller's.

---

## E. Features to build (D-3, D-4)

Each feature is analysed and planned here before it is built; the plan is
revised with what is learned, and the decision log records the choices.

### F-1. Client-side (end-to-end) sync encryption
**What it is:** a share can be marked encrypted; the clients encrypt file
contents and names before upload, and only devices that hold the share key can
read them. The server stores ciphertext and can't read it.
**Now:** server-side key generation and a status page; nothing encrypts.
`pkg/sync/crypto` (920 lines) has primitives nothing calls.
**Analysis:**
- Encrypted shares can't be browsed or served by SMB/NFS/WebDAV in clear: they
  are sync-only. The UI must say so when enabling.
- Delta sync on ciphertext needs content-defined chunking with per-chunk
  encryption (deterministic per chunk key derived from content hash and the
  share key), otherwise every edit re-uploads the whole file.
- Key distribution: a share key wrapped per device (device X25519 key pairs;
  a new device is approved by an existing one, or with a recovery key). The
  server stores wrapped keys only.
- Mobile must decrypt to browse; iOS (F-5) too.
**Status (2026-12-04):** step 1 done: the design is
`docs/dev/f1-e2e-encryption.md` (D-20), revised twice after an independent
security review, and Thiago answered its five questions on 2026-12-04 (as
designed for v1; later options in `docs/dev/v2-notes.md`). Next: step 2,
the sync-core encryption package and its test vectors.
**Plan:** 1) design doc with the threat model (server compromise, lost
device, recovery) reviewed before code; 2) format: ChaCha20-Poly1305 per chunk with derived nonces (D-20; the
plan first said XChaCha20),
names encrypted with a SIV mode, versioned header; 3) sync-core
implementation + tests (known-answer vectors); 4) server: encrypted-share
flag, wrapped-key store, no clear-text access paths for such shares;
5) desktop, then mobile; 6) UI per D-6; 7) E2E test: two devices, server
storage contains no plaintext.
**Done when:** the E2E test passes and the docs describe exactly what is and
isn't protected.

### F-2. SMART self-tests and health
**Status (2026-12-03):** built except the alerts, which come with F-11
(branch `revision/f2-smart-test-schedule`). Issue 13 made the reads and the
manual test real. Added here: a short self-test on every disk on a schedule
(`nos-smart-test.timer`, Saturday 02:00 by default, set in Settings →
Schedules next to the SMART scan and the scrub, through the same agent
operation); the drive's last self-test result read from its log (ATA and
NVMe) and shown on Disk Health, where a failed one makes the disk critical
even when SMART's overall status still says passed; the attribute table
shows the readings (it showed "-" for every value). Found 140 on the way.
Tests: agent (the schedule's third drop-in, an older nosd's request
without it, the self-test log decoding for ATA and NVMe, a failing disk's
exit status), nosd (the schedule saved, kept when a caller leaves it out,
checked; a failed self-test is critical), web (the schedule sent).
**Now (before):** simulated test in the UI; reads fail as `nos`.
**Plan:** agent endpoints for SMART read, start test (short/long), test
status, with device validation; nosd uses them everywhere (one
implementation, 16); UI shows progress and the result, and a schedule
(with 11); alert on failing attributes (F-11). **Done when:** the live
container (a loop device has no SMART: use a mocked `smartctl` there) and a
manual check on real disks pass.

### F-3. Scoped API tokens for services (built: issue 18)
**Now:** only device (sync) and setup tokens. nAI needs non-browser access.
**Plan:** tokens created by an admin with a name, scopes (read-only by default;
named scopes per area, e.g. `shares:read`, `apps:write`), optional expiry;
stored hashed; Bearer auth path shared with device tokens; every route
declares the scope it needs (route-table test from 4 extended); UI to create,
list (last used, IP) and revoke; docs and `nos_client_contract.json`.
**Done when:** a token with `shares:read` can list shares and gets 403 on
anything else, in tests and the live walk.

### F-4. File sync on Android
**Now:** the mobile app browses only.
**Plan:** decide the model first (record in the log): camera-upload folder and
offline-pinned files (download, keep, upload changes) rather than full
two-way folder mirroring, which Android storage rules make fragile; reuse the
engine logic (port of the decision rules, tested with the same vectors as
sync-core); WorkManager background jobs; conflict view (with 82). **Done when:**
pinned files and camera upload work in an instrumented test on an emulator.

**UI direction (from the nithron-site session, 2026-11-30, per D-6; Thiago
sees captures on the status page before the screens merge):**
- **"On this phone":** a section of Files, not a fifth tab. A two-way switch
  "All files" / "On this phone" at the top of Files (label with the
  device-phone icon), and "Sync now" (the sync icon) in the second view's
  header.
- **Per-file state:** a mark and a word, no pill in rows.
  - "Downloaded" is plain ink-2 text, with no mark and no green.
  - Downloading 40% and "Changed here, uploading" use the running mark plus
    words, with the percentage in mono tabular figures.
  - Conflict uses the warning mark plus "Conflict", and the row opens it in
    Conflicts.
  - Failed uses the failed mark, words and "Try again".
  - Size is mono, tabular and right-aligned.
- **Icons:** the set has no pin or camera icon, so those controls are words
  only.
  - "Keep on this phone" is a switch with "On"/"Off" in words.
  - The Camera upload heading has no icon.
  - Nothing is self-drawn. Pin and camera upload are requested for icon
    round 3.
- **Avoid:**
  - Unpin must never look like delete: no trash icon, no red. Use "Remove
    from this phone" and say the file stays on the NAS.
  - No pictures in rows, dialogs, toasts or forms.
  - Never a spinner without words.
  - Camera upload says what happens on mobile data with "Wi-Fi only" (it
    waits for Wi-Fi). The last upload is shown as a local date and time,
    and the count in words ("312 photos uploaded").
  - Copy: no "we", short sentences, no exclamation marks.

### F-5. iOS app
**Now:** none. **Plan:** generate the iOS project for the existing React
Native app; port the pinned-key trust (URLSession delegate); Keychain token
storage; CI build on macOS (unsigned first, then with Thiago's Apple developer
account, F-6); same feature set as Android (F-4). **Done when:** CI builds it and
it passes the shared test suite on a simulator.

### F-6. Signing (in part: issue 20)
**Plan:** ISO and checksums signed with the archive key (or a release key) and
attached to the release; `.deb`s already verified through the signed repository
(#23); Windows desktop: code-signing certificate (Thiago to provide); macOS:
Developer ID + notarisation (Apple account); Android: release keystore held in
CI secrets; iOS: App Store signing. Each needs Thiago's accounts; CI jobs are
prepared with the secrets' names and skip clearly until they exist.

### F-7. Audit log (built: issue 21)
**Now:** none; docs and checklist claim it.
**Plan:** an append-only log (JSON lines, rotated, hash-chained so tampering
shows) of every admin action, sign-in, failed sign-in, token use, setup and
recovery, share/user/permission change, update and rollback; written by nosd
and the agent; UI page (filter, export) per D-6; retention setting; exported in
the support bundle (redacted). **Done when:** the route-table test checks that
every mutating admin route writes an audit entry.

### F-8. Quotas (built: issue 21)
**Plan:** Btrfs qgroups per share subvolume (shares become subvolumes where
they aren't), set and shown in the share dialog; usage reported; enforcement
tested in the storage E2E (write past the limit fails). Note qgroup performance
cost on large pools: enable per pool, documented.

### F-9. Data export (built: issue 21; metrics export is the monitor's CSV, still to do)
**Plan:** export of settings (users without password hashes, shares, groups,
apps and their params minus secrets, schedules, network) as a versioned JSON
file, and import on a new install; metrics and audit log as CSV/JSON. **Done
when:** export → fresh install → import reproduces the configuration in the
live test.

### F-10. Backups: cloud targets (rclone), file-level restore, real remote restore points
**Analysis (2026-12-03):**
- A backup today is a read-only Btrfs snapshot in the share's
  `.snapshots`. A replication is a manual `btrfs send` to SSH or a local
  disk.
- Gaps found while mapping it:
  - schedules have no destination, so nothing replicates on its own;
  - the remote restore points are made up (one per destination, dated
    now; 34);
  - restoring from SSH is refused;
  - nothing lists the files in a snapshot, and the restore dialog's
    default, "File-level restore", was refused every time;
  - retention was wrong (below);
  - rclone isn't packaged or used anywhere.
- Three parts:
  - **a)** retention rebuilt, and file-level restore from local snapshots
    (browse a snapshot, restore into a new folder);
  - **b)** a schedule replicates to its destination after each snapshot
    (incremental with the last parent on the target, and the target's own
    retention), real remote restore points listed from the target, and a
    restore from SSH;
  - **c)** rclone destinations (S3, B2, SFTP, WebDAV), with archives
    encrypted by rclone crypt and keys in nOS, tested against MinIO and an
    SFTP container.
**Status:** part a built (branch `revision/f10a-retention-file-restore`):
- **Retention** (54) keeps the newest snapshot of each of the last N days,
  ISO weeks, months and years that have one, plus the newest `min_keep`.
  Before:
  - its "week" was the month (Go's `2006-W01` is year-W-month; for
    2026-12-03, 11-30, 11-29, 11-23 and 11-22 it gave W12, W11, W11, W11,
    W11, where the ISO weeks are W49, W49, W48, W48, W47);
  - "days" kept the newest N snapshots whatever their day;
  - a schedule with no retention set deleted every snapshot;
  - it deleted through the agent while holding the scheduler's lock.
  After: tests for days, ISO weeks, months, years, `min_keep`, an empty
  policy (keeps all) and the input order.
- **File-level restore:**
  - nos-agent lists a folder of a local snapshot. Paths are checked: no
    `..`, no link on the way.
  - It restores chosen files and folders into a new folder at the share's
    top, "Restored from snapshot <time>". The folder is root-only while it
    fills, so no user can swap a link into the path, then it takes the
    share's owner and mode. Nothing in the share is overwritten, and the
    copy is a reflink.
  - nosd: `GET /api/v1/backup/snapshots/{id}/files`,
    `POST /api/v1/backup/snapshots/{id}/restore`.
  - Tests: agent (listing, refused paths and links, a restore beside the
    share's own file, a second restore, the folder's owner, mode and
    setgid), nosd (the routes, the agent's arguments, a refused path, an
    unknown snapshot); the live backup test deletes a file and restores it.
  - The web dialog, "Restore from snapshot", was drawn by the nithron-site
    session and approved after two rounds of notes. "Files and folders" is
    a folder browser with picks, a filter and pages of 500, open by default.
    "Whole share" shows the plan's steps and one tick box. The old modal,
    whose default always failed, is gone.
  - A rollback takes one safety snapshot, not two (nosd's own is gone).
    It is listed, and named in the job; the plan says when nested
    subvolumes stop the rollback.
**Part b** (branch `revision/f10b-replication`, backend):
- **Layout:** replicas go into a folder per share on the destination,
  `<path>/<share>/<snapshot>`. Two shares' snapshots of the same second
  collided before.
- **Incremental sends:** a replication sends only what changed since the
  newest snapshot of the share already on that destination. nosd records
  which destinations hold each snapshot. If the parent turns out to be gone,
  the snapshot goes whole once more. Retention keeps each destination's
  newest snapshot as the next parent.
- **Schedules:** a schedule may name a destination; each new snapshot is
  sent there. Nothing replicated on its own before.
- **Restore points** on a destination are its real snapshots, listed by
  nos-agent over SSH or on the local disk (34: one made-up point per
  destination, dated now).
- **Fetch:** `POST /api/v1/backup/restore/fetch` brings one back as a local
  snapshot of its share, through `btrfs send` on the destination into the
  share's `.snapshots`. The restore dialog then opens it.
- **Tests:**
  - agent: the remote listing (local, SSH, refused names), the receive
    pipeline with stub btrfs and ssh, the receive's validation;
  - nosd: the share folder, an incremental send and the fallback,
    retention keeping the parent, real restore points, a fetch that lists
    the snapshot, another share's snapshot refused;
  - the live test: a second snapshot goes as an increment, the first is
    deleted here and fetched back, and its file is found in it.
- **Web** (drawn by the nithron-site session, approved after one round of
  notes):
  - Backup > Schedules has "Send each snapshot to", and a row says where it
    sends, or that its destination was removed.
  - Off-site copies has "Snapshots there": each destination is asked on its
    own, grouped by share, with "Here too" and "Restore from it", or "Bring
    back" (confirmed, progress in the row).
  - A copy's job says whether it sent only what changed, or the whole
    snapshot and why.
  - The destinations table and the schedules list stack under 640 px; both
    were wider than a phone.
  - Left for later, by the site's note: the schedule form is still a
    hand-made modal. It moves to the shared Dialog the next time it is
    worked on.
**Part c (built, #140; the design first, then what was built):** rclone destinations (S3, B2, SFTP, WebDAV).
- **Package:** rclone is Debian's (`rclone` 1.60.1 in trixie): the ISO's
  list and the nos package depend on it.
- **Keys:**
  - nos-agent keeps the rclone config root-only
    (`/etc/nos/backup/rclone.conf`, 0600). Each destination is a backend
    remote wrapped by a `crypt` remote.
  - nOS generates the crypt password and salt; the API never returns them.
  - The admin can download them once, as a recovery file, at creation.
    Without it, a lost NAS's cloud copies can't be read.
  - nosd stores only the remote's name.
- **Format:**
  - Each snapshot is a `btrfs send` stream stored as a file:
    `<share>/<snapshot>.full.btrfs`, or `<snapshot>.from-<parent>.btrfs`
    (an increment from the newest snapshot already there).
  - There is a full stream at least every 10 sends, so a restore never
    needs a long chain.
  - Writes go through `rclone rcat`; listing is `rclone lsf`.
- **Restore:** a snapshot comes back by receiving its last full stream and
  the increments after it, in order (`rclone cat | btrfs receive`). Only
  the target is kept; the received intermediates are deleted.
- **Retention there:** none yet, as with SSH (stated in the UI).
- **Tests:** CI runs MinIO and an SFTP server in containers. The live backup
  test sends twice (full, then increment), deletes the local snapshots,
  brings the second back through the chain, and restores a file.
- Overwriting in place is left out. It would write through a tree the
  share's users can change, and needs directory-fd operations; restoring
  into a new folder is safe now.
- **Built (2026-12-03, #140):**
  - nos-agent: `/v1/backup/rclone/{remote,list,send,receive}`. A remote is
    `<name>-base` (the service) wrapped by `<name>` (crypt), both in
    `/etc/nos/backup/rclone.conf` (0600), made from
    `rclone-remotes.json` (0600). Secrets are stored obscured, as rclone wants.
  - The keys are made once; a change keeps them. The recovery text is
    answered only when the remote is new: what it is in plain words, the
    keys in the clear, and an rclone config without the service's secret.
    The steps are in `docs/backup/cloud-recovery.md`.
  - nosd keeps the service, path, provider and the remote's name, never the
    parameters. Adding a destination tests it at once: a refused credential
    (`destination.credentials`) and an endpoint that does not answer
    (`destination.unreachable`) are told apart, and nothing is kept.
  - Nothing is sent to a cloud destination until the admin confirms the
    recovery text is saved (`POST .../recovery-saved`; a send before
    answers 409 `destination.recovery_unconfirmed`). The web holds the text
    in the dialog only, until "Done".
  - An SFTP server's host key is read with `ssh-keyscan` when the remote is
    set up or its host changes, kept root-only per remote, and given to
    rclone as `known_hosts_file`. Without it rclone checks no key, and a
    machine posing as the server would get the password. The host and port
    are validated before they reach `ssh-keyscan`.
  - A chain is received straight into `.snapshots`. A snapshot of it that
    is already here is not received again: btrfs finds it by its UUID as
    the next increment's parent. Those received only on the way are
    deleted, and a failure leaves none. A target already here is refused.
    (A first try received into a folder of its own and moved the target;
    a received snapshot is read-only and can't be renamed. Found by the
    live test, reproduced on Btrfs.)
  - Web, drawn and approved by the site session: the kind choice, each
    service's fields, checking and failed states, the one-time recovery
    step, and the destination's row (where, "Encrypted files. Recovery text
    given on ...", and the unconfirmed state).
  - The live test adds an S3 server (VersityGW; MinIO no longer publishes
    images) and an SFTP server to the container's Docker:
    - a wrong S3 secret is refused as a credential;
    - a send before the confirmation is held;
    - a whole stream, then an increment;
    - the names are encrypted on S3;
    - the increment's snapshot is deleted here and comes back through its
      chain while the first is still here;
    - one copy goes over SFTP.
**Plan:** rclone as a backup destination (encrypted with rclone crypt, keys in
nOS), with S3, B2, SFTP and WebDAV tested against local servers (MinIO, an
SFTP container); file-level restore by mounting a read-only snapshot and
browsing it in the UI (local snapshots and rclone archives); remote restore
points listed from the destination, not invented (34); retention through a
rebuilt prune (54). **Done when:** backup → delete a file → restore that file
works end to end for local, SSH and S3 targets in CI.

### F-11. Alerts and notifications
**Plan:** rules on SMART, pool health, scrub errors, space, failed updates,
backup failures, failed sign-ins; delivery by email (SMTP), webhook and the UI;
tested against a local SMTP sink and webhook receiver. (The unused
`pkg/webhooks` is reused or removed, 16.)

**What is there (mapped 2026-12-03):** `pkg/alerts` evaluates metric
threshold rules every interval and sends to email, webhook and ntfy
channels; `scripts/live-ui/alerts-e2e.sh` proves a mail and a signed
webhook arrive at the sink. But none of the plan's rules can be written
with it:
- free space only for `/` (the default rule's filter never matches);
- SMART mixes health with counters;
- no pool health, scrub result, update, backup or sign-in source
  (`backup_jobs` is never collected);
- btrfs metrics run `btrfs` as the `nos` user, so they are likely empty.
Besides found 143:
- fired and cleared state is not saved;
- SMTP has no timeout and runs under the engine's lock;
- STARTTLS is not enforced;
- quiet hours mark an alert as sent;
- the bell shows any event that once fired;
- the legacy `/api/v1/alerts` and `/health/scan` are used by nothing.
`pkg/webhooks` was removed (16).

**Design:**
- **Alerts are events, beside the metric rules.** `alerts.Raise(kind, key,
  severity, title, detail)` opens or updates one active alert per kind and
  key; `alerts.Resolve(kind, key)` closes it. Both notify every enabled
  channel once (no repeat while it stays open). Active alerts and the
  last 200 events are saved on every change (`alerts/active.json`,
  `events.json`).
- **Kinds and their sources:**
  - `disk.smart`: SMART says failing, or the last self-test failed (F-2's
    data), checked by a watch loop through nos-agent every 10 minutes.
    Resolves when the disk passes or is gone.
  - `pool.degraded`: a pool with a missing or failed device (pool
    listing), same loop.
  - `pool.scrub`: the last scrub found errors (through nos-agent, as root).
  - `pool.space`: a pool's used space at or above the warning threshold
    (default 85 %) or critical (95 %). Resolves 5 points below.
  - `update.failed`: the update service's failure path. Resolves on the
    next successful update.
  - `backup.failed`: a backup, replication or restore job that fails
    (the job manager's one update path), keyed by schedule or
    destination. Resolves on that key's next success.
  - `signin.failed`: 10 failed sign-ins within 15 minutes from one
    address (the audit hook). Resolves after 15 quiet minutes.
- **Settings** (`alerts/settings.json`): each kind on or off (all on by
  default), the space thresholds, the sign-in count. Every enabled
  channel gets every alert; per-channel routing is left out of v1.
- **Delivery:**
  - Sends happen outside the engine's lock, in a queue with up to 3
    tries (1 s, 10 s, 60 s); each channel records its last error.
  - Email: dial and I/O timeouts (15 s). Security is chosen: TLS on
    connect, STARTTLS required, or none (shown as unsafe). Auth is PLAIN
    or LOGIN. There is a plain-text part beside the HTML.
  - Webhook: JSON (kind, key, state, severity, title, detail, host,
    time), HMAC-SHA256 signed when a secret is set, 10 s timeout, no
    redirects followed.
  - ntfy stays as is.
  - Quiet hours hold an alert and send it when they end, instead of
    marking it sent.
- **Metric rules stay** for CPU, memory and temperature. The defaults that
  cannot work go: the backup and SMART metric rules (now events), and the
  `/` space rule (now `pool.space`). The legacy `/api/v1/alerts` and
  `/health/scan` go too.
- **btrfs device stats and the scrub result** are read through nos-agent,
  which runs as root.
- **UI** (drawn by the site session):
  - the bell lists active alerts, not the event log;
  - Settings gets a Notifications page: channels with a test send, the
    kinds on or off, the thresholds, the recent events.
- **Tests:**
  - Unit tests for each source, the queue and its retries, the masking
    (143) and quiet hours.
  - The live alerts test adds a failed backup (an unreachable
    destination), a burst of failed sign-ins, and a pool filled past the
    threshold then freed. Each must reach the SMTP sink and the webhook
    receiver once when raised and once when resolved.

**Built (2026-12-03/04, #143; secrets fixed first as found 143, #142):**
- `pkg/alerts`:
  - `Raise`/`Resolve` with one open alert per kind and key;
  - `active.json`, `settings.json` and `events.json` written on every
    change (through a temporary file);
  - a send queue with tries after 1 s, 10 s and 60 s, a channel's last
    result recorded under the lock;
  - quiet hours hold a notice until they end;
  - the rate limit counts the last hour and drops past it;
  - mail through `sendSMTP` (15 s dial, 60 s in all, TLS on connect or
    STARTTLS that must happen, PLAIN or LOGIN, multipart with a Date);
  - webhooks with 10 s and no redirect.
- Sources:
  - the job manager's `OnDone` (backups, copies, restores);
  - the update service's `OnResult`;
  - the audit hook on `auth.login` 401s (`signinWatch`, swept every
    minute);
  - `alertWatch` every 10 minutes over SMART (failing, or the last
    self-test failed, F-2), `/v1/btrfs/health` (new in nos-agent: a
    missing device, device error counters), the last scrub and each
    pool's space.
- API:
  - `GET /monitor/alerts/active`;
  - `GET/PUT /monitor/alerts/settings`;
  - `POST /monitor/alerts/check`;
  - `POST /monitor/alerts/channels/test` (the form's values; a secret
    sent as `***` is the saved one);
  - a secret sent empty is removed.
- Removed:
  - the default metric rules that could never fire;
  - `/api/v1/alerts` and `/health/scan`.
  The four metric rules left start off, so they get no UI in v1.
- Web, drawn and approved by the site session:
  - the bell's panel of open alerts;
  - Settings > Notifications: channels, what nOS watches, recent alerts.
- Still open:
  - the collector's own btrfs metrics (charts) run `btrfs` as `nos` and
    stay empty; the alerts no longer depend on them;
  - per-channel routing and snoozing are later.

### F-12. ACME DNS-01 (Cloudflare, Route53)
**Now:** returns "unsupported"; docs describe it. **Plan:** DNS-01 through
Caddy's DNS provider modules or lego, credentials stored root-only; tested with
a local ACME server (pebble) and its challenge test server.

**Design (D-21):**
- **Package:** the nos package depends on `lego` (trixie 4.9.1).
- **Credentials:** `/etc/nos/acme/dns.env`, 0600 root, written by
  nos-agent; the API takes them and never shows them again (write-only, as
  F-10 and F-11):
  - Cloudflare: an API token with Zone DNS Edit
    (`CLOUDFLARE_DNS_API_TOKEN`);
  - Route 53: access key ID, secret, region and optionally the hosted
    zone ID (`AWS_*`);
  - RFC 2136: the name server (host:port), the TSIG key name, secret and
    algorithm (`RFC2136_*`).
- **Getting the certificate:** nos-agent runs `lego --accept-tos --email E
  --dns P --domains D --path /var/lib/nos/acme run` as a transient unit,
  followed like other long jobs. Its log is kept, and a failure says lego's
  reason.
  - The directory is Let's Encrypt's, or its staging one, chosen in the
    form.
  - A custom ACME directory and CA certificate are for the live test only
    (a setting not shown in the UI).
- **Serving:** Caddy's site gets `tls <cert> <key>` from those files
  (readable by caddy's group), and Caddy reloads. The HTTP-01 mode stays
  as it is.
- **Renewal:** `nos-acme-renew.timer`, daily with a random delay, runs
  `lego ... renew --days 30` and reloads Caddy when the certificate
  changed. A failure raises an F-11 alert (`certificate.renewal`), and the
  certificate's end date is shown.
- **Tests:**
  - Unit: the env file, the command lines, the Caddy site with files.
  - Live: bind9 in the container serves `live.test` with a TSIG key, and
    pebble uses it as its resolver. nOS gets a certificate by RFC 2136
    and serves it, and a renewal with `--days` past the certificate's
    life replaces it.
- **UI** (site session): the HTTPS page's DNS choice, a provider select
  and its fields, the progress and the result, the end date.

### F-13. Selective sync (desktop)
**Plan:** choose folders per share to sync; engine excludes unselected paths
(with 81); UI tree per D-6; documented. Needed because the docs promise it.

**What is there (mapped 2026-12-04):**
- The engine already leaves excluded paths alone (81): nothing uploaded,
  downloaded or deleted on either side. The config has `SyncShares`, but
  the desktop app has no control for it, although
  `docs/sync/troubleshooting.md` tells users to "turn off the shares you
  don't need" there.
- Three gaps a selection would hit:
  - operations already queued run even for a path just left out
    (`processOperation` checks nothing);
  - a local move from a synced folder into a left-out one deletes the
    server's copy and uploads nothing;
  - a folder selected again, whose files are no longer here, would have
    them deleted on the server by the next scan (the database still
    lists them as synced).

**Design:**
- **Config:** `Selections` per share: all of it (the default), or only some
  folders (share-relative, "/"-anchored). `SyncShares` stays the share's own
  on/off.
- **Scope:** a path is in scope when the share syncs and the path is not
  excluded (81), and either the share syncs all of it, or the path is in or
  under a selected folder. Files at the share's root always sync.
  - The folders above a selected one are created, and nothing else in them
    syncs.
  - One function decides scope; scan, watcher, remote changes and every
    queued operation ask it when they run.
- **Leaving a folder out:**
  - its files here stay on this computer, untouched, and its files on the
    server stay too;
  - the database forgets its entries, so nothing is deleted later on
    either side;
  - queued operations for it are dropped.
- **Moving a file out of scope:** a local move into a left-out folder leaves
  the synced folders on the server, as a deletion there would (the watcher
  reports a rename on the old name only, so a move out can't be told from
  a deletion). The file stays on this computer, in the left-out folder;
  nothing is lost. The desktop app says so when folders are left out.
- **Selecting a folder again:**
  - its server tree is listed (WebDAV PROPFIND);
  - files missing here are downloaded;
  - files on both sides are decided as on the first sync (the same rules,
    81 and D-18).
  - Nothing is deleted on either side by a selection change.
- **Desktop app** (UI by the site session, D-6):
  - under Settings, a "Shares" section: each share on or off;
  - "Choose folders" opens the share's folder tree, read from the server
    as it opens, with tick boxes. A partly selected folder shows as such.
  - The engine restarts with the new selection.
- **Docs:** `docs/sync/overview.md` and `troubleshooting.md`, and the
  desktop's `ADVANCED_FEATURES.md`.
- **Tests:**
  - unit tests of scope;
  - engine tests with the fake server: leaving out, moving out, selecting
    again with and without local copies, and that no deletes are sent;
  - the live sync test chooses one folder of a share and checks that the
    others stay on the server and don't come down.

**Built (2026-12-04, #145):**
- Before: `SyncShares` existed in the config with no control anywhere; the
  troubleshooting page told users to turn shares off in the desktop app,
  which had no such switch; the overview listed selective sync as not
  available.
- sync-core:
  - the `selection` package (`Normalize`, `InScope`, `Added`), with tests;
  - config `off_shares`, the shares turned off (`sync_shares` lists the
    only shares that sync, so a share made later wouldn't; a list of those
    turned off lets new shares sync, and `sync_shares` still works),
    `selections`
    per share, and `resync` (folders still to bring down, kept until
    done, so a restart midway carries on);
  - one scope check, `inScope`, asked by the watcher (`Skip`), the scan
    (through the watcher), remote changes and every queued operation;
  - at a share's start `forgetOutOfScope` drops left-out entries from the
    database; a share turned off is forgotten whole (`ForgetShare`);
  - `bringDown` lists a chosen folder on nOS (PROPFIND) and treats each
    file as a change from the server, so the first-sync rules decide.
  - two pieces issue 91 (#115) removed as unused came back, now used:
    `WebDAVClient.List` (rewritten with `encoding/xml`; it split the XML
    as text and never left out the folder itself) and
    `DeleteFilesByShare`; the rename branch F-13 had added went, since
    nosd sends a move as a deletion and a creation.
- Desktop app (drawn and approved by the site session):
  - Settings > Shares: each share's state and switch (saved with
    Settings), "Choose folders";
  - the folder view in place of Settings, read one level at a time, with
    tri-state tick boxes; nOS's ink tick box style copied into the app.
- Tests:
  - engine: a folder left out (nothing sent or deleted, queued operations
    dropped), a folder chosen again (comes down, with and without files
    here), a file moved out, a share turned off;
  - desktop app: choosing folders, turning a share off and on;
  - the live sync test chooses one folder: it comes down, the others stay
    on both sides, a change in one left out isn't sent. Its first CI run
    found that with folders chosen nothing new at the share's top went
    up: the watcher named the share's own folder ".", which the scope
    check took for a folder left out, so the whole share went unwatched.
    Fixed, with a watcher test that fails without the fix.
- After: docs (`client-setup.md`, `overview.md`, `troubleshooting.md`,
  `security.md`, the desktop README and `ADVANCED_FEATURES.md`) describe it
  as it is.
- Still open: the daemon has no command for it (its config holds the
  fields, documented in `client-setup.md`); the Android app keeps files on
  the phone its own way.

### F-14. Desktop: bandwidth limit, metered connections, sync toggle
**Plan:** a token-bucket limiter around transfers, metered detection per OS
(Windows API, NetworkManager on Linux, macOS `NWPathMonitor`), the toggle
starts/stops the engine; with 80.

### F-15. OpenAPI schemas and generated UI types
**Plan:** request/response schemas generated from the Go types (route-dump
extended), the UI's API types generated from them in CI, the contract check
(97) compares methods and shapes; `nos_client_contract.json` generated from the
routes, not the UI.

### F-16. Monitoring export
**Plan:** metrics export (CSV/JSON) for a time range, and the Prometheus
endpoint documented and protected (37).

### F-17. Telemetry and problem reports (D-15)
**What it is:** three parts, all sent to a collector at
`telemetry.nos.nithron.com`:
- anonymous usage, on by default with an opt-out in the first-time setup
  and in Settings: which features are used and how often, and error counts
  by type;
- error reports, sent only when the user chooses to, after an error: the
  error, recent logs and system details, shown in full first;
- "Report a problem" in the web UI and the Android and iOS apps: the same
  report at any time, with a description and, if the user wants, a contact
  email.
**Now:** nothing sends anything. The setup wizard's step asks people to opt
in; nosd writes `/etc/nos/telemetry/consent.json` and runs `systemctl start
nos-telemetry` as `nos`, which fails silently: there is no such unit (45).
The first-boot guide and the installer page described working opt-in
telemetry; they now say it isn't available yet (D-7).
**Plan:**
- **Usage report (daily):** a random install ID (made on the first send,
  not taken from the hardware), nOS version, update channel, boot mode
  (BIOS or UEFI, Secure Boot), CPU architecture, memory and disk count
  rounded, the number of pools and their total size rounded, the number of
  shares, users and apps, which features are on (SMB, NFS, sync,
  WireGuard, a public HTTPS domain, backups), how often the main features
  were used since the last report (counters nosd keeps per API area), and
  error counts by type (an error code such as `pool.unavailable`, never its
  message). No names, paths, IP addresses, hostnames or file data. The
  exact fields and the privacy text go to Thiago for sign-off.
- **Error and problem reports (only when sent):** where nOS shows an error,
  and from "Report a problem" in the web UI and the apps, a form with the
  error, the recent nOS logs and system details, built like the support
  bundle and redacted the same way (26: passwords, tokens and keys
  removed), shown in full before sending, with a description and an
  optional contact email. The apps add their own version and the phone's
  OS version, and send through nosd, which adds its part.
- **nOS:** a `nos-telemetry.timer` (daily, with a random delay) runs a
  sender that builds the report from nosd's local API and posts it over
  HTTPS. nosd turns the timer on and off through the agent (45). Consent is
  on by default; the timer starts only once setup is finished. Settings has
  the switch and shows the last report sent, as sent.
- **Setup wizard:** the step says what is sent and offers to turn it off,
  drawn with the nithron-site session (D-6).
- **Collector:** a small Go service on Nithron's server, behind Caddy at
  `telemetry.nos.nithron.com`. Usage and reports go to separate stores. It
  checks each against its schema, with size and rate limits. Usage is
  stored by date without the sender's IP (Caddy's access log for the site
  off or without IPs), the latest per install and day. Reports are kept 90
  days, 180 when tied to a critical issue, and can be deleted on request.
  It is deployed only with Thiago's OK; he adds the DNS record.
- **Admin panel (Thiago, 19:37):** a proper service on Nithron's server,
  behind its own sign-in (with a second factor), that handles all of it:
  - usage: feature use and error counts over time, by version;
  - reports: an inbox to read them, mark one critical (kept 180 days
    instead of 90), link it to an issue, and delete it, on request or by
    hand;
  - the package repository: what each suite (stable, beta) holds, with
    versions, dates and checksums. Publishing stays in CI, signed with the
    archive key kept offline; the panel never holds that key.
  Thiago marks a report critical by hand in the panel (19:39); nothing is
  marked automatically. Later, nAI on the server marks them: the panel
  keeps who or what set the flag, so an automatic source fits without a
  redesign (post-v1).
- **Docs:** the first-boot guide and the installer and updates pages say
  what is sent, that it is on by default, and how to turn it off.
- **Tests:** the usage report holds only the allowed fields; consent on and
  off through the API and the agent; nothing is sent before setup finishes;
  an error report is redacted and sent only on the user's action; the
  collector refuses oversized or malformed input, keeps no IP with usage
  data, and deletes reports past their time.

---

## Post-v1 (not part of this plan)

- ZFS pools (D-1).
