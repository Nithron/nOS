#!/usr/bin/env bash
# The network settings on an installed nOS (pre-v1 found 131, D-16).
#
#   network-test.sh <base URL> <admin> <password> before-restart
#   network-test.sh <base URL> <admin> <password> after-restart
#
# before-restart: the interface the installer set up is on DHCP through
# systemd-networkd; a change to a static address that nobody confirms is
# reverted; the same change confirmed with the page's one-time token (no
# session, as from the new address) is kept.
# after-restart: the address is still static.
#
# QEMU's user network gives the machine 10.0.2.15/24, its router 10.0.2.2
# and DNS 10.0.2.3; the static address is the same, so the test keeps
# reaching the machine.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?base URL, e.g. https://127.0.0.1:18443}"
USER_NAME="${2:?admin}"
USER_PASS="${3:?password}"
PHASE="${4:?before-restart or after-restart}"
ADDR=10.0.2.15/24

log() { echo "[network-test] $*" >&2; }
fail() {
	log "FAIL: $*"
	exit 1
}

# After a restart nosd takes a while to answer.
for _ in $(seq 1 60); do
	case "$(curl -sk -m 5 -o /dev/null -w '%{http_code}' "$BASE/api/v1/setup/state" 2>/dev/null || true)" in
		200 | 410) break ;;
	esac
	sleep 5
done

SESSION_INSECURE=1
# shellcheck source=../../scripts/live-ui/session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

iface="$(api GET /api/v1/network/interfaces | jq -r --arg a "$ADDR" '.interfaces[] | select(.ipv4_address | index($a)) | .name' | head -n 1)"
[ -n "$iface" ] || fail "no interface has $ADDR: $(api GET /api/v1/network/interfaces | jq -c .)"
dhcp() { api GET "/api/v1/network/interfaces/$iface" | jq -r .dhcp; }

if [ "$PHASE" = after-restart ]; then
	[ "$(dhcp)" = false ] || fail "$iface is back on DHCP after the restart"
	log "ok: $iface kept its static address after the restart"
	exit 0
fi

[ "$(dhcp)" = true ] || fail "$iface: the installer's DHCP isn't in its systemd-networkd file"
log "ok: $iface is on DHCP through systemd-networkd"

static() {
	jq -nc --arg a "$ADDR" --arg t "$1" '{dhcp:false, ipv4_address:$a, ipv4_gateway:"10.0.2.2", dns:["10.0.2.3"], confirm_token:$t}'
}
new_token() { head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n'; }

# Not confirmed: back to DHCP when the time runs out.
token="$(new_token)"
status="$(api_status POST "/api/v1/network/interfaces/$iface" "$(static "$token")")"
[ "$status" = 202 ] || fail "the change answered $status: $(cat "$API_BODY_FILE")"
revert_at="$(jq -r .revert_at "$API_BODY_FILE")"
[ "$(api GET /api/v1/network/pending | jq -r .pending)" = true ] || fail "the change isn't waiting to be confirmed"
[ "$(dhcp)" = false ] || fail "the static address wasn't written"
log "waiting for the unconfirmed change to be reverted (at $revert_at)"
deadline=$(( $(date -d "$revert_at" +%s) + 30 ))
while [ "$(dhcp 2>/dev/null || echo error)" != true ]; do
	[ "$(date +%s)" -lt "$deadline" ] || fail "the unconfirmed change wasn't reverted by $revert_at"
	sleep 3
done
[ "$(api GET /api/v1/network/pending | jq -r .pending)" = false ] || fail "a reverted change still waits"
log "ok: the unconfirmed change was reverted"

# Confirmed with the token, without a session: kept.
token="$(new_token)"
status="$(api_status POST "/api/v1/network/interfaces/$iface" "$(static "$token")")"
[ "$status" = 202 ] || fail "the change answered $status: $(cat "$API_BODY_FILE")"
kept=""
for _ in $(seq 1 10); do
	kept="$(curl -sk -m 10 -H 'Content-Type: application/json' -d "$(jq -nc --arg t "$token" '{token:$t}')" \
		"$BASE/api/v1/network-confirm" | jq -r '.status // empty' 2>/dev/null || true)"
	[ "$kept" = kept ] && break
	sleep 2
done
[ "$kept" = kept ] || fail "the confirmation wasn't taken"
sleep 5
[ "$(dhcp)" = false ] || fail "the confirmed change didn't stay"
log "ok: the confirmed change is kept"
