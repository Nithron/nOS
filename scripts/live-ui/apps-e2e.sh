#!/usr/bin/env bash
# Apps end to end, against the live container (run.sh calls it after
# first-boot setup): nosd installs the catalog's whoami app through the API,
# as the install wizard does; nos-agent prepares its folders and the
# container's own Docker runs it. The test checks the app is running, its
# container answers, and it is listed, then leaves it installed so the page
# walk opens an installed app's page.
#
#   scripts/live-ui/apps-e2e.sh <nosd base URL> <container> <user> <password>
#
# Needs curl, jq and docker. The container pulls traefik/whoami.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?nosd base URL, e.g. http://127.0.0.1:19000}"
NAME="${2:?container name}"
USER_NAME="${3:?user}"
USER_PASS="${4:?password}"
APP=whoami
WAIT="${APPS_WAIT:-180}"

log() { echo "[apps-e2e] $*"; }
in_box() { docker exec "$NAME" sh -c "$1"; }
fail() {
	log "FAIL: $*"
	log "--- nosd log"
	in_box 'tail -n 40 /var/log/nosd.log | cut -c1-400' 2>/dev/null || true
	log "--- nos-agent log"
	in_box 'tail -n 40 /var/log/nos-agent.log' 2>/dev/null || true
	log "--- docker"
	in_box 'docker ps -a; tail -n 20 /var/log/dockerd.log' 2>/dev/null || true
	exit 1
}

in_box 'docker info >/dev/null 2>&1' || fail "the container's Docker is not running"

# shellcheck source=session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

log "installing $APP"
status="$(api_status POST /api/v1/apps/install "$(jq -nc --arg id "$APP" '{id:$id, params:{WHOAMI_PORT:"8080", WHOAMI_NAME:"nOS live test"}}')")"
case "$status" in 2??) ;; *) fail "install answered $status: $(cat "$API_BODY_FILE")" ;; esac

state=""
for _ in $(seq 1 $((WAIT / 3))); do
	state="$(api GET "/api/v1/apps/$APP" 2>/dev/null | jq -r '.status // empty' || true)"
	[ "$state" = running ] && break
	[ "$state" = error ] && fail "the app went to error: $(api GET "/api/v1/apps/$APP" | jq -c .)"
	sleep 3
done
[ "$state" = running ] || fail "the app is '$state' after ${WAIT}s, want running"
log "ok: $APP is running"

in_box "docker ps --filter label=com.docker.compose.project=nos-app-$APP --format '{{.Names}}'" | grep -q . ||
	fail "no container for $APP"
answer="$(in_box 'curl -fsS -m 10 http://127.0.0.1:8080/')" || fail "the app does not answer on port 8080"
grep -q "Hostname" <<<"$answer" || fail "unexpected answer: $answer"
log "ok: its container answers"
# Through Caddy, as the web interface links it: nos-agent writes the app's
# snippet (handle_path /apps/<id>/*) and reloads Caddy when it installs it.
proxied="$(in_box "curl -fsSk -m 10 https://127.0.0.1/apps/$APP/")" ||
	fail "Caddy doesn't reach the app at /apps/$APP/: $(in_box 'ls /etc/caddy/Caddyfile.d; tail -n 5 /var/log/caddy/caddy.log' 2>&1)"
grep -q "Hostname" <<<"$proxied" || fail "unexpected answer through Caddy: $proxied"
log "ok: it answers through Caddy at /apps/$APP/"

# Logs come through nos-agent (nosd has no access to Docker): the recent
# lines, and the live stream (server-sent events), which whoami fills when
# it is called.
code="$(api_status GET "/api/v1/apps/$APP/logs?tail=20")"
[ "$code" = 200 ] || fail "logs answered $code: $(cat "$API_BODY_FILE")"
in_box 'curl -fsS -m 5 http://127.0.0.1:8080/ >/dev/null' || true
stream="$(curl -sS -m 8 -H "Cookie: $session_cookies" "$BASE/api/v1/apps/$APP/logs?follow=1&tail=5" || true)"
grep -q '^data: ' <<<"$stream" || fail "the live logs sent nothing: $(head -c 300 <<<"$stream")"
grep -q '^event: error' <<<"$stream" && fail "the live logs failed: $(grep -A1 '^event: error' <<<"$stream")"
log "ok: logs, recent and live"

# The lifecycle (pre-v1 #22): stop, start, restart, upgrade, remove, and
# install again (the page walk opens an installed app).
wait_state() { # want, seconds
	local s=""
	for _ in $(seq 1 $(($2 / 2))); do
		s="$(api GET "/api/v1/apps/$APP" 2>/dev/null | jq -r '.status // empty' || true)"
		[ "$s" = "$1" ] && return 0
		sleep 2
	done
	fail "the app is '$s', want $1"
}
container_running() { in_box "docker ps --filter label=com.docker.compose.project=nos-app-$APP --format '{{.Names}}'" | grep -q .; }
started_at() { in_box "docker inspect -f '{{.State.StartedAt}}' \$(docker ps -q --filter label=com.docker.compose.project=nos-app-$APP | head -1)"; }

code="$(api_status POST "/api/v1/apps/$APP/stop")"
case "$code" in 2??) ;; *) fail "stop answered $code: $(cat "$API_BODY_FILE")" ;; esac
wait_state stopped 60
container_running && fail "stopped, but its container still runs"
in_box 'curl -fsS -m 3 http://127.0.0.1:8080/ >/dev/null' && fail "stopped, but it still answers"
log "ok: stopped"

code="$(api_status POST "/api/v1/apps/$APP/start")"
case "$code" in 2??) ;; *) fail "start answered $code: $(cat "$API_BODY_FILE")" ;; esac
wait_state running 90
container_running || fail "started, but no container runs"
log "ok: started"

before="$(started_at)"
code="$(api_status POST "/api/v1/apps/$APP/restart")"
case "$code" in 2??) ;; *) fail "restart answered $code: $(cat "$API_BODY_FILE")" ;; esac
wait_state running 90
after="$(started_at)"
[ -n "$after" ] && [ "$after" != "$before" ] || fail "restart didn't restart the container ($before, $after)"
log "ok: restarted"

version="$(api GET "/api/v1/apps/$APP" | jq -r .version)"
code="$(api_status POST "/api/v1/apps/$APP/upgrade" "$(jq -nc --arg v "$version" '{version:$v}')")"
case "$code" in 2??) ;; *) fail "upgrade answered $code: $(cat "$API_BODY_FILE")" ;; esac
wait_state running 120
in_box 'curl -fsS -m 10 http://127.0.0.1:8080/ >/dev/null' || fail "after the upgrade it doesn't answer"
log "ok: upgraded (to $version again)"

code="$(api_status DELETE "/api/v1/apps/$APP?keep_data=false")"
case "$code" in 2??) ;; *) fail "remove answered $code: $(cat "$API_BODY_FILE")" ;; esac
for _ in $(seq 1 30); do container_running || break; sleep 2; done
container_running && fail "removed, but its container still runs"
api GET /api/v1/apps/installed | jq -e --arg id "$APP" '.items | map(.id) | index($id) | not' >/dev/null || fail "removed, but still listed"
in_box "test ! -e /srv/apps/$APP" || fail "removed without keeping data, but /srv/apps/$APP is still there"
log "ok: removed, data too"

status="$(api_status POST /api/v1/apps/install "$(jq -nc --arg id "$APP" '{id:$id, params:{WHOAMI_PORT:"8080", WHOAMI_NAME:"nOS live test"}}')")"
case "$status" in 2??) ;; *) fail "install again answered $status: $(cat "$API_BODY_FILE")" ;; esac
wait_state running 180
log "ok: installed again"

api GET /api/v1/apps/installed | jq -e --arg id "$APP" '.items | map(.id) | index($id)' >/dev/null ||
	fail "$APP is not in the installed list: $(api GET /api/v1/apps/installed | jq -c .)"
log "passed ($APP stays installed for the page walk)"
