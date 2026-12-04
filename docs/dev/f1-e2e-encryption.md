# F-1: end-to-end encrypted sync shares (design, for review)

Status: **design, reviewed** (pre-v1 plan F-1, step 1). Thiago answered the
five review questions on 2026-12-04 (below, "Thiago's answers"): the design
stands as written for v1. The decision is D-20 in the plan's log; what he
moved to later versions is in `docs/dev/v2-notes.md`.

Revision 3 (2026-12-03): after two rounds of an independent security
review. Revision 1 had two critical problems (a server could hand a new
device a share key of its own, and the six-digit check code could be
ground) and four more; revision 2 fixed them but compared the check code
only after the share key was sent, and left the recovery wrap
unauthenticated. All are fixed below; the changes are listed at the end.

## What it is

A share can be made **end-to-end encrypted**. The NithronSync clients
(desktop, daemon, Android, iOS) encrypt each file's contents and each name
before upload, and decrypt after download. nOS stores and serves only
ciphertext and never holds a key that opens it. Only devices the user has
approved, or someone with the share's recovery key, can read the files.

## Threat model

**Protected against** (they learn no file contents and no names, and can't
change a file or move it to another name unnoticed):

- someone who controls the nOS server: its administrator, an attacker who
  breaks in, a stolen disk, a backup of the share (local, SSH or cloud);
- other nOS users, apps and services on the same server;
- a removed device, for files written after the share key was rotated
  (see "Removing a device"), as long as it can't get them from the server.

**Not protected against** (stated in the docs and in the UI):

- **What the server still sees:**
  - how many files and folders there are and how they nest;
  - each file's size, within the chunk overhead;
  - when files change, how often, and which device changed them;
  - which parts of a file changed: chunk boundaries follow the content, so
    a known file can be recognised by its chunk sizes;
  - equal chunks within a file and across its versions;
  - that two names are the same, in any folders. So the server can confirm
    a guessed name.
- **A server that misbehaves:**
  - It can delete files, withhold changes, or serve **an older version** of
    a file (rollback).
  - It cannot serve one file's contents under another name, change a file,
    or make one up: the clients notice.
  - A signed per-share manifest against rollback is a later step, not v1.
- **The approval step:** a new device is approved by comparing a check code
  on both devices (below). A user who approves without comparing can be
  fooled by a server that swapped keys.
- **A removed device**, for names (they never change key) and for files it
  already had. If the server leaks new ciphertext to it, it reads changes to
  files it knew until each file is written again after the rotation (see
  "Removing a device").
- **A removed device working with the server:** it still holds the
  recovery MAC key, which comes from the recovery key and can't be rotated
  without a new recovery key. Together they could forge a recovery wrap
  carrying a share key of their choosing, for whoever recovers next. To
  close this, make a new recovery key after removing a device (the app
  offers it).
- **A server that hides newer recovery wraps** and serves an older one:
  recovery then gets an older share key version (files written since can't
  be read until a device re-approves). That is a loss of access, not a
  forgery.
- **An approved device that is compromised:** it reads everything it syncs.
- **The user's own loss:** with every approved device lost and the recovery
  key lost, the files are gone for good. Nobody can recover them, Nithron
  included.

## What changes for an encrypted share

- **Sync only:**
  - The share can't be served by SMB, NFS, the web interface or apps, which
    would only see ciphertext. nOS refuses to turn those on for it, and
    WebDAV answers only device tokens there.
  - Every path on the wire, in nOS's logs and stores, and on its disk is the
    encrypted one: file transfers, the change feed, conflict reports and the
    activity log.
- **Chosen when the share is created, and fixed:** encryption is turned on
  for a new, empty share and can't be turned off (only the share deleted).
- **Names up to 163 bytes** (UTF-8, after normalising to NFC) per file or
  folder name. This is the limit an encrypted name leaves within the file
  system's 255. A longer name stays on the device and is listed as not
  synced, with the reason.
- **Snapshots and backups** keep working, of ciphertext. A file restored
  from one is read by syncing it back to a device.

## Keys

| Key | Made by | Where it lives |
|---|---|---|
| Share key, 32 random bytes, numbered (version 1, 2, ...) | The first device that syncs the share | On approved devices; on nOS only wrapped |
| Device key pair, X25519 | Each device, when paired | Private key on the device (below); public key registered with nOS |
| Recovery key, 32 random bytes | The first device, shown once as 13 groups of 4 letters and digits, the last group a checksum | With the user (printed or in a password manager) |
| Recovery key pair, X25519 | Derived from the recovery key (HKDF) | Public key inside every wrapped share key; private key never stored |
| Recovery MAC key, 32 bytes | Derived from the recovery key (HKDF) | Inside every wrapped share key, so every approved device has it; never on nOS in the clear |
| File key, 32 random bytes per file | The device that writes the file under a share key version for the first time | In the file's header, wrapped |

**Device private keys stay on the device:**

| Platform | Where |
|---|---|
| macOS, iOS | The Keychain, this device only |
| Windows | The credential store |
| Linux | The Secret Service; for the headless daemon, a 0600 file in its config, protected only by the account (stated in the docs) |
| Android | Encrypted with a non-exportable Keystore AES key, since Keystore holds no X25519 key below API 31 |

**Derived keys:** from each share key version, HKDF-SHA256 derives a
**content key** and a **content nonce key** (they wrap the file keys) and a
**name key** with its **name nonce key**. Names always use version 1's, so a
rotation doesn't rename every file.

**Wrapping a share key for a device:**

- The sender S (an approved device) wraps the share key for the receiver R
  with X25519 twice: an ephemeral key to R, and S's own key to R.
- HKDF-SHA256 takes both shared secrets. Its info has fixed role labels
  ("sender", "receiver") with S's and R's public keys, the share id and the
  key version.
- The result encrypts with ChaCha20-Poly1305. Its associated data is the
  share id, the key version and both public keys again.
- The payload holds the share key, S's public key, the recovery public key
  and the recovery MAC key.
- Only S could have made it, and R accepts it only from a sender it has
  pinned (below).
- The first device's wrap to itself and the wrap to the recovery key use the
  same format, with the receiving public key written out.

**Approving a new device** (B, by an approved device A), in two steps, so
the user compares before any key is sent:

1. On A, the user picks B in the list of waiting devices. A records an
   approval offer on nOS: A's public key and B's, and no wrap.
2. B shows the check code from A's public key, its own, and the share id.
   A shows the code from the same values as A holds them. The code is
   SHA-256 over them, as eight groups of four digits (about 106 bits), or a
   QR code for a phone to scan.
3. The user confirms on both. B pins A's public key; A uploads the wrap for
   the B key it holds. B accepts only a wrap whose sender is the key it
   pinned. A's Confirm is enabled only once A shows the code, and the UI
   says to compare it with B's before pressing it.

A server that swapped B's key toward A, or A's toward B, makes the two
codes differ, and nothing has been sent.

**Recovery:** a device given the recovery key derives the recovery key pair
and the recovery MAC key.

- Every recovery wrap also carries an HMAC with the recovery MAC key over
  the whole wrap. The first device makes it with the recovery key in hand.
  A device that later wraps a new version for the recovery key holds the
  MAC key from its own wrapped payload, and makes it the same way.
- The recovering device checks that MAC (in constant time), so nOS, which
  never sees the MAC key, can't give it a share key of its own. The
  recovery private key and the MAC key come from the recovery key with
  different HKDF info.
- It then wraps the share key for itself and joins as an approved device.

**The first device:**

- It makes the share key only if nOS says the share is `pending` and holds
  no wrapped key.
- A share that is already `ready` before any of the user's devices synced it
  is shown as an error, not as "waiting for approval". A server that made
  its own first key would otherwise slip in there.

## Formats

All with ChaCha20-Poly1305 (IETF, 12-byte nonce), HMAC-SHA256 and
HKDF-SHA256: in Go's standard and `x/crypto` libraries, in CryptoKit on iOS
15, and in Google Tink on Android (its API 24 floor has neither
ChaCha20-Poly1305 nor X25519 built in). The plan said XChaCha20; the
12-byte nonce is enough here because **every nonce is derived, never drawn
at random**. Each derivation hashes everything the encryption covers (the
plaintext and the associated data) with a one-byte label of what it is for.
So a nonce repeats only when the whole input repeats, and then the output
is the same too.

**A file** is a header, chunks, and a footer.

- **Header prefix:** magic `NOSE`, format version 1, the share key version.
- **Wrapped file key:** encrypted with that version's content key. Its
  associated data is the header prefix, so the version can't be changed
  unseen. Its nonce is HMAC over (label 0x02, the prefix, the file key),
  keyed with the content nonce key. The same file key always wraps to the
  same bytes, which the download delta needs.
- **Two keys from the file key:** HKDF-SHA256 makes an encryption key and a
  separate nonce key, so no key both encrypts and derives nonces.
- **Chunks:**
  - The plaintext is cut by content (FastCDC, 256 KiB to 4 MiB, 1 MiB on
    average).
  - Each chunk is stored as its length, its nonce and its ciphertext with
    tag. Its nonce is HMAC over (label 0x00, the plaintext chunk), keyed
    with the nonce key, first 12 bytes. The same chunk in the same file
    always encrypts to the same bytes.
  - The chunk's position is not in its associated data: it would change
    every following chunk after an insertion and undo the delta. The
    footer covers the order instead.
- **Footer:**
  - It holds the chunk count, a SHA-256 over all chunk tags in order, the
    plaintext size and the plaintext SHA-256.
  - It is encrypted with the encryption key. Its associated data is the
    file's **full plaintext path** in the share (NFC), so served under
    another name or folder it doesn't open. Its nonce is HMAC over (label
    0x01, the path, the footer's plaintext).
  - It catches chunks cut off, dropped, reordered or taken from another
    file, and the whole file moved or swapped. It also gives the plaintext
    hash without decrypting the file.

**Rules for reading:** a device decrypts into a temporary file and moves it
into place only after the footer has verified. No footer, no file: nothing
of a file whose footer fails is shown or kept. The same holds for streaming
on the phones.

**A rename** happens in two steps:

1. The renaming device moves the file on nOS (as today).
2. It rewrites the footer for the new path (its associated data is the
   path) as a small delta upload: the last block. The step stays in the
   device's queue until done, after a crash too.

Between the two steps the file at the new path opens only under the old
path. Another device accepts that only when the change feed showed this
rename (the old path given), and treats the file as "rename pending": it
keeps its copy and checks again later. Any other footer that fails is
refused. A device doesn't rename its own copy, or show the file at the new
path, until the rewritten footer opens under the new path. Otherwise a
rename made up by the server could rename a user's files. A folder rename
does the second step for each file in it, N small uploads, each of which
can meet a conflict like any write.

**After a key rotation,** a file written for the first time under the new
version gets a **new file key**. That costs one whole upload of the file,
so a removed device that knew the old file key can't read it any more.
Otherwise a changed file **keeps its file key**, so its unchanged chunks
encrypt to the same bytes as before. That keeps both deltas working on
ciphertext, with no change to nOS:

- **Upload:** the device encrypts the new version to a temporary file and
  computes the delta against nOS's block hashes of the stored ciphertext, as
  today.
- **Download:** the device re-encrypts its own copy with the same file key
  and path. Every nonce is derived, so that gives the stored bytes exactly,
  without keeping ciphertext around. Blocks are matched and fetched as
  today, the result is checked against nOS's hash, then decrypted.

**A name:**

- Each path component, normalised to NFC, is encrypted on its own. The
  nonce is HMAC over (label 0x03, the name), keyed with the name nonce key,
  first 12 bytes.
- It is stored as that nonce plus the ciphertext with its tag, in base64url
  without padding. A device checks the tag when it decrypts.
- It is deterministic: the same name gives the same ciphertext, which the
  paths need. It is the SIV construction, with the HMAC as the synthetic IV.
- Two local names that are equal after normalisation are a local conflict,
  shown on the device.

Every format carries its version, so a later one can be told apart. Test
vectors (keys, inputs, exact outputs) live in one file that the Go, Kotlin
and Swift tests all read. They cover the file and name formats, the wraps,
the two-step approval's codes, the recovery MAC, and the rename-pending
cases (a real rename, and one made up by the server).

## What nOS does, and doesn't need to change

nOS computes every hash, block hash, precondition and conflict check over
the bytes on disk. For an encrypted share those are the ciphertext, and it
all keeps working: `X-Nos-If-Hash`, the delta endpoint, the change feed and
`keepCopy` included. Devices keep two hashes per file: the plaintext one for
their side, and nOS's (ciphertext) one as the remote base.

New on nOS:

- **`Share.E2E`:** `none`, `pending` (made, no key yet) or `ready`. It is set
  only when the share is created. With `pending` or `ready`: no SMB, NFS or
  web file access, and WebDAV for device tokens only.
- **Device public keys:** `PUT /api/v1/sync/devices/{id}/key`, sent by the
  device itself. One key per device, replaced only by re-pairing.
- **Wrapped keys:**
  - `GET /api/v1/sync/shares/{id}/keys` returns this device's wrapped share
    keys and the recovery-wrapped one.
  - `PUT` the same path is used by an approved device to add wrapped keys
    for another device or a new version.
  - `POST /api/v1/sync/shares/{id}/e2e` is used by the first device. It
    sends the first wrapped keys and the recovery-wrapped key, and moves the
    share from `pending` to `ready`. It works once only.
- **Approvals:**
  - A device with a public key but no wrapped key for a `ready` share is
    listed as waiting.
  - An approved device records an approval offer for it
    (`POST /api/v1/sync/shares/{id}/approvals`: both public keys, no wrap),
    which the waiting device reads to show its check code.
  - The wrap follows through `PUT .../keys` once the user has confirmed both
    codes.
- **The store:** `/var/lib/nos/sync/e2e/` (0600, nos), written atomically.

## On the devices

**Desktop and daemon (sync-core):**

- The encryption package and the vectors.
- The engine encrypts on upload, decrypts on download, maps names both ways
  and keeps the two hashes.
- The conflict copy's name is made in plaintext, then encrypted. Conflict
  reports carry the encrypted path.
- Settings show each encrypted share's state: waiting for approval (with the
  check code), ready, or the error above.
- The first device shows the recovery key once and asks for one group of
  it back before going on (a nudge to save it; it can't prove the user
  did).

**Android and iOS:**

- They pin and upload whole files today, and encrypt and decrypt whole files
  in the same format. They don't do deltas.
- They list folders by decrypting the names PROPFIND returns.
- Camera upload into an encrypted share encrypts before upload.
- A phone can scan the desktop's check code as a QR code.

**The web interface:**

- Creating a share offers "End-to-end encrypted (sync only)", with what it
  means and what it doesn't protect.
- The share page shows the state and the devices waiting. Approval happens
  on a device, because the browser holds no key.

**Removing a device:**

- nOS deletes its wrapped keys.
- The next approved device to sync makes a new share key version and wraps
  it for the remaining devices and the recovery key.
- New files, and each old file the next time it is written, use the new
  version with a new file key.
- Re-encrypting every file at once is a later, separate choice.

## Order of work

1. This design, reviewed.
2. The sync-core encryption package and the shared test vectors (Go), then
   the same in Kotlin and Swift against those vectors.
3. nOS: `Share.E2E`, the refusals, device keys, wrapped keys and approvals,
   with tests.
4. The sync-core engine and the desktop app (first device, approval,
   recovery), then the daemon.
5. Android, then iOS.
6. Web: create an encrypted share, its state, the waiting devices (drawn with
   the nithron-site session, D-6).
7. End to end in CI:
   - two devices sync an encrypted share through a real nOS;
   - no plaintext name or content is anywhere on nOS's disk, logs, activity
     log, conflict store or wrapped-key store;
   - a file moved or swapped on the server is refused;
   - a third device is approved with the check code, then one with the
     recovery key;
   - a key swapped by the server makes the codes differ before any wrap is
     sent; a recovery wrap made by the server is refused, including one
     with a valid file but the wrong share key;
   - a removed device can't read a file written after it went.
8. The docs (`docs/sync/security.md`) say exactly what is and isn't
   protected, as above.

## Questions for the review

1. Recovery: a recovery key shown once, with no password-based recovery and
   no recovery by nOS or Nithron. Losing every device and the key loses the
   files.
2. Sync only: an encrypted share is never served by SMB, NFS, the web or
   apps.
3. Only new, empty shares, and encryption can't be turned off.
4. The leaks and the rollback listed under "Not protected against", stated
   in the UI and the docs.
5. Primitives: ChaCha20-Poly1305 with derived 12-byte nonces rather than the
   plan's XChaCha20, and Google Tink as a new dependency on Android.

## Thiago's answers (2026-12-04)

1. **Recovery:** the recovery key only, as designed. Recovery by an
   administrator or by Nithron (key escrow) is a possible option for a
   future enterprise edition of nOS, not for v1.
2. **Sync only:** as designed.
3. **Only new, empty shares, fixed:** as designed for v1. Converting an
   existing share is for v2.
4. **What isn't protected:** agreed, stated in the UI and the docs as
   listed; to be reviewed again for v2 (size padding, a signed manifest
   against rollback).
5. **Primitives:** ChaCha20-Poly1305 with derived nonces, and Google Tink
   on Android.

## Changes in revision 3 (after the second review)

- **Blocking:** approval is in two steps. The codes are compared before A
  sends the wrap, and B pins A's key first. The code no longer covers the
  share key, which B hasn't got yet, and is about 106 bits.
- **Blocking:** recovery wraps carry a MAC with a key derived from the
  recovery key, which every approved device holds and nOS never sees. nOS
  can't forge one.
- **Rename:** the order is defined, and so is the rename-pending window and
  what a device accepts in it. The cost of a folder rename is stated.
- **Wrap binding:** fixed role labels in the KDF; the share id, the version
  and both keys are in the AEAD's associated data too; the first device's
  self-wrap and the recovery wrap use the same format.
- **Linux headless daemon:** it keeps the private key in a 0600 file, stated
  as such.
- **From the final pass:**
  - the residual risk of a removed device working with the server against
    recovery is stated, with its remedy (a new recovery key);
  - a device renames nothing locally until the new footer opens;
  - Confirm waits for the code;
  - the MAC check is constant-time with separate HKDF info;
  - the vectors and the CI test cover these cases.

## Changes from revision 1 (after the security review)

**Critical:**

- The share key is wrapped with the approving device's own key as well, and
  carries that key. A server can no longer hand a new device a share key of
  its own.
- The check code is about 80 bits and covers both devices, the share and the
  share key. It can't be ground; the six-digit one could.

**High:**

- The footer binds the file to its full path. A file moved or swapped by the
  server no longer opens. The rollback that remains is stated.
- A file gets a new file key when first written after a rotation. The claim
  about removed devices now says what it covers.
- The recovery public key travels inside every wrapped key and is pinned.
  nOS can no longer substitute it.
- Every path nOS sees is encrypted, including conflict reports and the
  activity log, and the end-to-end test checks it.

**Medium and low:**

- The header's wrap nonce is derived, so re-encrypting gives the stored
  bytes.
- The header prefix is authenticated.
- Nothing is released before the footer verifies.
- Names are normalised to NFC.
- Each derivation has its own label.
- The first device checks the share is still `pending`.
- The recovery key has a checksum group.
- The phone's private key is non-exportable.
- The threat model lists the chunk patterns, the name equality and the
  metadata.
