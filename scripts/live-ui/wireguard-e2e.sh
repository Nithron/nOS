#!/usr/bin/env bash
# WireGuard end to end, against the live container (run.sh calls it after
# first-boot setup). WireGuard is turned on through the API; a device added
# through the API gets a client config, which a peer in its own network
# namespace (joined to the container by a veth pair) brings up with
# wg-quick, as a phone would import it. The peer completes a handshake and
# reaches nosd's API through the tunnel; once the device is removed it no
# longer can (pre-v1 issue 22).
#
# The tunnel needs the kernel's wireguard module. In CI the container loads
# it; on a desktop that would change the host's kernel, so the pass runs
# there only when the module is already loaded.
#
#   scripts/live-ui/wireguard-e2e.sh <nosd base URL> <container> <user> <password>
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?nosd base URL, e.g. http://127.0.0.1:19000}"
NAME="${2:?container name}"
USER_NAME="${3:?user}"
USER_PASS="${4:?password}"

NAS_LINK=10.99.0.1 # the container's end of the veth pair
PEER_LINK=10.99.0.2
TUNNEL=10.8.0.0/24
PORT=51820

log() { echo "[wireguard-e2e] $*"; }
fail() {
	log "FAIL: $*"
	docker exec "$NAME" sh -c 'wg show 2>&1; ip netns exec wgpeer wg show 2>&1; tail -n 30 /var/log/nosd.log | cut -c1-400; tail -n 20 /var/log/nos-agent.log 2>/dev/null | cut -c1-400' 2>/dev/null || true
	exit 1
}

if [ "${CI:-}" != true ] && [ ! -d /sys/module/wireguard ]; then
	log "skipped: the wireguard module isn't loaded, and loading it would change this machine's kernel (CI runs this pass)"
	exit 0
fi

# shellcheck source=session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

in_box() { docker exec "$NAME" sh -c "$1"; }
in_peer() { docker exec "$NAME" ip netns exec wgpeer sh -c "$1"; }
cleanup() {
	docker exec "$NAME" sh -c 'ip netns exec wgpeer wg-quick down wg1; rm -f /etc/wireguard/wg1.conf; ip netns del wgpeer; ip link del wgv0' >/dev/null 2>&1 || true
}
trap cleanup EXIT

log "a peer in its own network namespace, joined by a veth pair"
in_box "ip netns add wgpeer && ip link add wgv0 type veth peer name wgv1 && ip link set wgv1 netns wgpeer &&
	ip addr add $NAS_LINK/24 dev wgv0 && ip link set wgv0 up &&
	ip netns exec wgpeer ip addr add $PEER_LINK/24 dev wgv1 && ip netns exec wgpeer ip link set wgv1 up &&
	ip netns exec wgpeer ip link set lo up" || fail "the peer's namespace"

log "turning WireGuard on through the API"
api POST /api/v1/net/wg/enable "$(jq -nc --arg c "$TUNNEL" --arg e "$NAS_LINK" --argjson p "$PORT" \
	'{cidr:$c, listen_port:$p, endpoint_hostname:$e}')" >/dev/null || fail "enable: $(api_status POST /api/v1/net/wg/enable '{}'; cat "$API_BODY_FILE")"
[ "$(in_box 'wg show wg0 listen-port')" = "$PORT" ] || fail "wg0 isn't listening on $PORT"
nas_ip="$(in_box "ip -4 -o addr show wg0 | awk '{print \$4}' | cut -d/ -f1")"
[ -n "$nas_ip" ] || fail "wg0 has no address"

log "adding a device; its client config goes to the peer"
code="$(api_status POST /api/v1/net/wg/peers/add '{"name":"Live peer"}')"
[ "$code" = 200 ] || fail "add the device: HTTP $code: $(cat "$API_BODY_FILE")"
added="$(cat "$API_BODY_FILE")"
client="$(jq -r '.config // empty' <<<"$added")"
grep -q "^Endpoint = $NAS_LINK:$PORT$" <<<"$client" || fail "the client config's endpoint: $client"
peer_id="$(api GET /api/v1/net/wg/state | jq -r '.peers[]? | select(.name=="Live peer") | .id')"
[ -n "$peer_id" ] || fail "the device isn't in the state: $(api GET /api/v1/net/wg/state)"
# The peer's config goes where wg-quick reads configs (a host's AppArmor
# profile for it may allow /etc/wireguard only); the namespace is only the
# peer's network.
docker exec -i "$NAME" sh -c 'umask 077 && cat >/etc/wireguard/wg1.conf' <<<"$client"
in_peer 'wg-quick up wg1' >/dev/null 2>&1 || fail "wg-quick up on the peer: $(in_peer 'wg-quick up wg1' 2>&1 | tail -n 5)"

log "through the tunnel: a handshake, and nosd's API"
in_peer "curl -fsS -m 10 -o /dev/null http://$nas_ip:9000/api/v1/health" || fail "nosd isn't reachable through the tunnel"
handshake="$(in_box 'wg show wg0 latest-handshakes' | awk '{print $2}' | head -n 1)"
[ "${handshake:-0}" -gt 0 ] || fail "no handshake on the NAS's side"
api GET /api/v1/net/wg/state | jq -e '.peers[] | select(.name=="Live peer") | .last_handshake != null' >/dev/null ||
	fail "the API doesn't report the handshake: $(api GET /api/v1/net/wg/state)"
log "ok: the device's config works as handed out"

log "removing the device"
api POST "/api/v1/net/wg/peers/remove?id=$peer_id" >/dev/null || fail "remove the device"
[ -z "$(in_box 'wg show wg0 peers')" ] || fail "wg0 still has the peer"
in_peer "curl -fsS -m 5 -o /dev/null http://$nas_ip:9000/api/v1/health" 2>/dev/null && fail "the removed device still reaches nosd"

api POST /api/v1/net/wg/disable >/dev/null || fail "disable"
in_box 'ip link show wg0' >/dev/null 2>&1 && fail "wg0 is still there after disabling"
log "ok"
