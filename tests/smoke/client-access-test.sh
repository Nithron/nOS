#!/usr/bin/env bash
# Shares from a client on another machine, against an installed nOS.
# tests/smoke/iso-install-test.sh runs it with the VM's SMB and NFS ports
# forwarded to this machine, so the VM sees the client at 10.0.2.2, as a NAS
# sees a PC on its network. A share is made through the API.
# - SMB, with smbclient: the user's file goes in and comes back.
# - NFS: the share mounts. This machine's root is squashed, so the share
#   isn't theirs. As the user's ID, which the API shows, the SMB file reads
#   back, and a file written there arrives over SMB. Mounting needs root
#   here, so this half runs in CI only, or with NFS_MOUNT=1.
# (pre-v1 issue 22)
#
#   tests/smoke/client-access-test.sh <base URL> <user> <password> <SMB port> <NFS port>
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?base URL, e.g. https://127.0.0.1:18443}"
USER_NAME="${2:?user}"
USER_PASS="${3:?password}"
SMB_PORT="${4:?the SMB port forwarded to port 445 of the VM}"
NFS_PORT="${5:?the NFS port forwarded to port 2049 of the VM}"
SMB_PASS='Client-Smb-Passw0rd!'
SHARE=Clients
CLIENT_NET=10.0.2.0/24 # QEMU's user network: the VM sees this machine as 10.0.2.2

log() { echo "[client-access-test] $*" >&2; }
fail() {
	log "FAIL: $*"
	exit 1
}
command -v smbclient >/dev/null || fail "needs smbclient"

SESSION_INSECURE=1
# shellcheck source=../../scripts/live-ui/session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

tmp="$(mktemp -d)"
mnt=""
cleanup() {
	if [ -n "$mnt" ] && mountpoint -q "$mnt"; then sudo umount -f "$mnt" || true; fi
	rm -rf "${tmp:?}"
	if [ -n "$mnt" ]; then rmdir "$mnt" 2>/dev/null || true; fi
}
trap cleanup EXIT

log "a share for SMB and NFS, and an SMB password for $USER_NAME"
api POST /api/v1/smb/users "$(jq -nc --arg u "$USER_NAME" --arg p "$SMB_PASS" '{username:$u,password:$p}')" >/dev/null ||
	fail "the SMB password: $(cat "$API_BODY_FILE")"
made="$(api POST /api/v1/shares "$(jq -nc --arg n "$SHARE" --arg u "$USER_NAME" --arg net "$CLIENT_NET" \
	'{name:$n, owners:["user:"+$u], smb:{enabled:true}, nfs:{enabled:true, networks:[$net]}}')")" || fail "the share"
path="$(jq -r .path <<<"$made")"
[ -n "$path" ] && [ "$path" != null ] || fail "no path for the share: $made"

log "SMB from this machine"
smb() { smbclient "//127.0.0.1/$SHARE" -p "$SMB_PORT" -U "$USER_NAME%$SMB_PASS" -m SMB3 -c "$1" 2>&1; }
printf 'written over SMB\n' >"$tmp/hello.txt"
out=""
for _ in $(seq 1 12); do
	out="$(smb "lcd $tmp; put hello.txt; ls")" && grep -q hello.txt <<<"$out" && break
	sleep 5
done
grep -q hello.txt <<<"$out" || fail "SMB: $out"
smb "lcd $tmp; get hello.txt back.txt" >/dev/null || fail "SMB: reading the file back"
cmp -s "$tmp/hello.txt" "$tmp/back.txt" || fail "SMB: the file came back different"
smbclient "//127.0.0.1/$SHARE" -p "$SMB_PORT" -U "$USER_NAME%wrong-password" -m SMB3 -c ls >/dev/null 2>&1 &&
	fail "SMB: a wrong password got in"
log "ok: the share over SMB, the file in and back, a wrong password refused"

if [ "${CI:-}" != true ] && [ "${NFS_MOUNT:-}" != 1 ]; then
	log "NFS skipped: mounting needs root on this machine (CI does it; NFS_MOUNT=1 to run it here)"
	exit 0
fi
command -v mount.nfs4 >/dev/null || command -v mount.nfs >/dev/null || fail "needs the NFS client (nfs-common)"
uid="$(api GET /api/v1/users | jq -r --arg u "$USER_NAME" '.[] | select(.username==$u) | .unix_uid // empty')"
[ -n "$uid" ] || fail "the API shows no user ID for $USER_NAME"
log "NFS from this machine: $path, as user ID $uid"
mnt="$(mktemp -d)"
sudo timeout 60 mount -t nfs4 -o "port=$NFS_PORT,proto=tcp,vers=4.2" "127.0.0.1:$path" "$mnt" ||
	fail "NFS: mounting $path"
sudo ls "$mnt" >/dev/null 2>&1 && fail "NFS: this machine's root got into the share; the export doesn't squash it"
as_user() { sudo -u "#$uid" "$@"; }
[ "$(as_user cat "$mnt/hello.txt")" = "written over SMB" ] || fail "NFS: the SMB file, as user ID $uid: $(as_user cat "$mnt/hello.txt" 2>&1)"
printf 'written over NFS\n' | as_user tee "$mnt/from-nfs.txt" >/dev/null || fail "NFS: writing as user ID $uid"
sudo umount "$mnt"
smb "lcd $tmp; get from-nfs.txt nfs.txt" >/dev/null || fail "the NFS file over SMB"
[ "$(cat "$tmp/nfs.txt")" = "written over NFS" ] || fail "the NFS file came back over SMB as '$(cat "$tmp/nfs.txt")'"
log "ok: the share over NFS as the user's ID, root squashed, and the two protocols see the same files"
