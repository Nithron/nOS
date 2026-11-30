#!/usr/bin/env bash
# API tokens end to end, against the live container (run.sh calls it after
# first-boot setup): an administrator makes a token with shares:read; it
# lists shares, gets 403 everywhere else (a change to shares, pools, users,
# tokens), and 401 once revoked (pre-v1 plan F-3).
#
#   scripts/live-ui/tokens-e2e.sh <nosd base URL> <container> <user> <password>
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?nosd base URL, e.g. http://127.0.0.1:19000}"
NAME="${2:?container name}"
USER_NAME="${3:?user}"
USER_PASS="${4:?password}"

log() { echo "[tokens-e2e] $*"; }
fail() {
	log "FAIL: $*"
	docker exec "$NAME" sh -c 'tail -n 30 /var/log/nosd.log | cut -c1-400' 2>/dev/null || true
	exit 1
}

# shellcheck source=session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

with_token() { # method path token -> HTTP status
	curl -sS -o /dev/null -w '%{http_code}' -X "$1" -H "Authorization: Bearer $3" -H 'Content-Type: application/json' -d '{}' "$BASE$2"
}

log "making a shares:read token"
made="$(api POST /api/v1/tokens '{"name":"live test","scopes":["shares:read"],"expires":"1d"}')" || fail "create the token"
tok="$(jq -r .value <<<"$made")"
id="$(jq -r .token.id <<<"$made")"
[[ "$tok" == nos_at_* ]] || fail "no token value: $made"
docker exec "$NAME" sh -c "grep -q '$tok' /etc/nos/api-tokens.json" && fail "the token is stored in clear"
[ "$(docker exec "$NAME" stat -c %a /etc/nos/api-tokens.json)" = 600 ] || fail "api-tokens.json is not 0600"

[ "$(with_token GET /api/v1/shares "$tok")" = 200 ] || fail "the token can't list shares"
for c in "POST /api/v1/shares" "GET /api/v1/pools" "GET /api/v1/users" "GET /api/v1/tokens" "POST /api/v1/updates/apply"; do
	got="$(with_token ${c% *} ${c#* } "$tok")"
	[ "$got" = 403 ] || fail "$c with shares:read answered $got"
done
api GET /api/v1/tokens | jq -e --arg id "$id" '.tokens[] | select(.id == $id) | .last_used_at != null and (has("hash") | not)' >/dev/null ||
	fail "the list doesn't show the last use, or shows the hash"

log "revoking it"
[ "$(api_status DELETE "/api/v1/tokens/$id")" = 204 ] || fail "revoke"
[ "$(with_token GET /api/v1/shares "$tok")" = 401 ] || fail "a revoked token still works"
log "ok"
