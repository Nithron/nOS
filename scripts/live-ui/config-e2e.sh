#!/usr/bin/env bash
# Settings export and import (F-9), across two installs: run.sh runs it with
# ONLY=config-export on one container (makes settings, exports them to
# $NOS_CONFIG_FILE), then with ONLY=config-import on a fresh one (imports
# the file, exports again, and compares). scripts/live-ui/config-roundtrip.sh
# runs both.
#
#   scripts/live-ui/config-e2e.sh <export|import> <nosd base URL> <container> <user> <password>
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
MODE="${1:?export or import}"
BASE="${2:?nosd base URL}"
NAME="${3:?container name}"
USER_NAME="${4:?user}"
USER_PASS="${5:?password}"
FILE="${NOS_CONFIG_FILE:?NOS_CONFIG_FILE: where the settings file goes}"

log() { echo "[config-e2e] $*"; }
fail() {
	log "FAIL: $*"
	docker exec "$NAME" sh -c 'tail -n 30 /var/log/nosd.log | cut -c1-400' 2>/dev/null || true
	exit 1
}

# shellcheck source=session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

# The parts compared: what a new install takes over unchanged.
compare() { jq -S '{users: .users, groups: [.groups[] | del(.created_at, .updated_at)], shares: .shares, policy: .policy, appearance: .appearance}' "$1"; }

if [ "$MODE" = export ]; then
	log "settings to carry over"
	api POST /api/v1/users '{"username":"maria","password":"Maria-Secret-1","roles":["user"]}' >/dev/null || fail "user"
	api POST /api/v1/groups '{"name":"family","description":"The household","members":["maria"]}' >/dev/null || fail "group"
	api POST /api/v1/shares '{"name":"Photos","description":"Family photos","owners":["group:family"],"smb":{"enabled":true},"nfs":{"enabled":false}}' >/dev/null || fail "share"
	pol="$(api GET /api/v1/policy)" || fail "policy"
	api PUT /api/v1/policy "$(jq -c '.shares.guest_access_forbidden = true' <<<"$pol")" >/dev/null || fail "set the policy"
	api GET /api/v1/system/export >"$FILE" || fail "export"
	jq -e '.format == "nos-config" and (.users | length) >= 2 and (.shares | length) >= 1' "$FILE" >/dev/null || fail "export: $(head -c 300 "$FILE")"
	! grep -q "Maria-Secret-1" "$FILE" || fail "the export holds a password"
	log "ok: exported to $FILE"
	exit 0
fi

log "importing on a fresh install"
[ -s "$FILE" ] || fail "no settings file at $FILE"
dry="$(api POST '/api/v1/system/import?dry_run=1' "$(cat "$FILE")")" || fail "dry run"
api GET /api/v1/shares/Photos >/dev/null 2>&1 && fail "the dry run changed something"
res="$(api POST /api/v1/system/import "$(cat "$FILE")")" || fail "import"
jq -e '[.items[] | select((.section == "users" or .section == "groups" or .section == "shares" or .section == "policy") and .result == "failed")] | length == 0' <<<"$res" >/dev/null ||
	fail "import: $(jq -c '[.items[] | select(.result == "failed")]' <<<"$res")"
pw="$(jq -r '.items[] | select(.section == "users" and .name == "maria") | .password' <<<"$res")"
[ -n "$pw" ] && [ "$pw" != null ] || fail "maria has no one-time password: $res"
curl -fsS -o /dev/null -H 'Content-Type: application/json' -d "$(jq -nc --arg p "$pw" '{username:"maria",password:$p}')" "$BASE/api/v1/auth/login" || fail "maria can't sign in with her one-time password"
again="$(mktemp)"
api GET /api/v1/system/export >"$again" || fail "export again"
diff <(compare "$FILE") <(compare "$again") || fail "the new install's settings differ from the file"
docker exec "$NAME" test -d /srv/shares/Photos || fail "the share's folder wasn't made"
failed="$(jq -c '[.items[] | select(.result == "failed") | {section, name, detail}]' <<<"$res")"
[ "$failed" = "[]" ] || log "not taken over: $failed"
log "ok: $(jq '.items | length' <<<"$res") items imported ($(jq -c '[.items[] | .result] | group_by(.) | map({(.[0]): length}) | add' <<<"$res")); the settings match; dry run: $(jq '.items | length' <<<"$dry") items"
