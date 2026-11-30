#!/usr/bin/env bash
# SMB from a client (pre-v1 #22): a share's owners write, its readers only
# read, anyone else is refused, with the passwords set through nOS.
#
#   scripts/live-ui/smb-e2e.sh <nosd base URL> <container> <user> <password>
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?nosd base URL}"
NAME="${2:?container name}"
USER_NAME="${3:?user}"
USER_PASS="${4:?password}"

log() { echo "[smb-e2e] $*"; }
in_box() { docker exec "$NAME" sh -c "$1"; }
fail() {
	log "FAIL: $*"
	in_box 'tail -n 20 /var/log/nos-agent.log; tail -n 20 /var/log/smbd.log; testparm -s 2>/dev/null | tail -n 20' 2>/dev/null || true
	exit 1
}

# shellcheck source=session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

in_box 'pgrep -x smbd >/dev/null' || fail "smbd isn't running in the container"
for u in sam:Sam-Secret-1 rita:Rita-Secret-1 olga:Olga-Secret-1; do
	api POST /api/v1/users "$(jq -nc --arg u "${u%%:*}" --arg p "${u#*:}" '{username:$u,password:$p}')" >/dev/null || fail "user ${u%%:*}"
	api POST /api/v1/smb/users "$(jq -nc --arg u "${u%%:*}" --arg p "${u#*:}" '{username:$u,password:$p}')" >/dev/null || fail "SMB password for ${u%%:*}: $(cat "$API_BODY_FILE")"
done
code="$(api_status POST /api/v1/shares '{"name":"Office","owners":["user:sam"],"readers":["user:rita"],"smb":{"enabled":true}}')"
[ "$code" = 201 ] || fail "the share: $code $(cat "$API_BODY_FILE")"
sleep 2

smb() { # user%password command
	in_box "smbclient //127.0.0.1/Office -U '$1' -m SMB3 -c '$2' 2>&1"
}
smb sam%Sam-Secret-1 'put /etc/hostname report.txt' >/dev/null || fail "the owner can't write: $(smb sam%Sam-Secret-1 'put /etc/hostname report.txt')"
smb rita%Rita-Secret-1 'ls report.txt' | grep -q report.txt || fail "the reader can't read: $(smb rita%Rita-Secret-1 'ls')"
out="$(smb rita%Rita-Secret-1 'put /etc/hostname mine.txt' || true)"
grep -q "NT_STATUS_ACCESS_DENIED" <<<"$out" || fail "the reader could write: $out"
out="$(smb olga%Olga-Secret-1 'ls' || true)"
grep -qE "NT_STATUS_ACCESS_DENIED|NT_STATUS_BAD_NETWORK_NAME" <<<"$out" || fail "someone without access got in: $out"
out="$(smb sam%wrong-password 'ls' || true)"
grep -q "NT_STATUS_LOGON_FAILURE" <<<"$out" || fail "a wrong password got in: $out"
in_box 'test "$(stat -c %U /srv/shares/Office/report.txt)" = sam' || fail "the file isn't sam's on disk"
api DELETE /api/v1/shares/Office >/dev/null || true
log "ok: the owner writes, the reader reads only, others and wrong passwords are refused"
log "passed"
