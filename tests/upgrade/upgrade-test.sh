#!/usr/bin/env bash
# Update and rollback on an installed nOS, through the web API, as the
# Updates page does it. tests/smoke/iso-install-test.sh runs it (with
# UPGRADE_REPO) once the installed system is up: the system's nOS source
# then points at a signed repository with a newer nosd in its beta suite
# (next-version-repo.sh).
#
#   tests/upgrade/upgrade-test.sh <base URL> <admin> <password> <new nosd version>
#
# (iso-install-test.sh has finished first-boot setup with that admin.)
#
# Checks: an installed app keeps running through the update and the
# rollback; a new install is on the stable channel, which doesn't offer the
# new nosd; switching to beta (through the API, which switches the nOS APT
# source's suite) offers it; applying it saves /etc/nos
# and keeps the installed nosd's .deb first, installs it, and passes the
# check after the update; a rollback restores /etc/nos as it was before the
# update (a share made after the update is gone, one made before is kept),
# reinstalls the nosd that was there before, and nosd comes back.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?base URL, e.g. https://127.0.0.1:18443}"
USER_NAME="${2:?admin}"
USER_PASS="${3:?password}"
NEXT="${4:?the newer nosd version}"
WAIT="${UPGRADE_WAIT:-900}"

# On stderr: fail() also runs inside $(wait_progress ...), where stdout is
# captured and its message would be lost.
log() { echo "[upgrade-test] $*" >&2; }
fail() {
	log "FAIL: $*"
	exit 1
}
k() { curl -sk -m 30 "$@"; }

SESSION_INSECURE=1
# shellcheck source=../../scripts/live-ui/session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

# This test's own shares (the client test's share is there too).
share_names() { api GET /api/v1/shares | jq -r '.[].name | select(. == "before-update" or . == "after-update")' | sort | paste -sd ' ' -; }
make_share() { api POST /api/v1/shares "$(jq -nc --arg n "$1" --arg u "$USER_NAME" '{name:$n, owners:["user:"+$u]}')" >/dev/null; }

# wait_progress <state...>: until /updates/progress reaches one of the
# states. nosd restarts during the update (its package is upgraded) and
# after a rollback, so failed requests are retried.
wait_progress() {
	local p=""
	for _ in $(seq 1 $((WAIT / 5))); do
		p="$(api GET /api/v1/updates/progress 2>/dev/null || true)"
		for want in "$@"; do
			[ "$(jq -r '.state // empty' <<<"$p" 2>/dev/null)" = "$want" ] && { printf '%s' "$p"; return 0; }
		done
		sleep 5
	done
	fail "update progress did not reach $*: $(jq -c '{state,phase,message,error}' <<<"$p" 2>/dev/null || echo "$p")"
}

make_share before-update || fail "share before the update"

# The maintenance schedules are put in force by nos-agent on the real system
# (systemd-analyze, the timer drop-ins, daemon-reload, the timers
# restarted); any step failing answers 502.
log "changing the maintenance schedules"
status="$(api_status POST /api/v1/schedules '{"smartScan":"Sun 04:00","btrfsScrub":"*-*-01..07 05:00"}')"
[ "$status" = 200 ] || fail "schedules answered $status: $(cat "$API_BODY_FILE")"
[ "$(api GET /api/v1/schedules | jq -r .smartScan)" = "Sun 04:00" ] || fail "the schedule wasn't saved"
status="$(api_status POST /api/v1/schedules '{"smartScan":"not a calendar","btrfsScrub":"weekly"}')"
case "$status" in 400 | 502) ;; *) fail "an invalid calendar answered $status" ;; esac
log "ok: schedules applied"

# app_state: the whoami app's status ("running", "stopped", ...).
app_state() { api GET /api/v1/apps/whoami 2>/dev/null | jq -r '.status // empty' || true; }
# wait_app_running <when>: the app runs (it may take a moment after nosd
# or Docker restarts).
wait_app_running() {
	local state=""
	for _ in $(seq 1 40); do
		state="$(app_state)"
		[ "$state" = running ] && return 0
		sleep 3
	done
	fail "the app is '$state' $1, want running"
}

# An installed app must keep running through an update and a rollback of
# nos-apps-runtime (its prerm used to stop and disable every app on upgrade).
log "installing the whoami app"
status="$(api_status POST /api/v1/apps/install '{"id":"whoami","params":{"WHOAMI_PORT":"8080","WHOAMI_NAME":"nOS update test"}}')"
case "$status" in 2??) ;; *) fail "app install answered $status: $(cat "$API_BODY_FILE")" ;; esac
wait_app_running "after the install"
log "ok: the app runs"

# offered_nosd: the nosd version an update check offers (empty for none).
# The check's answer stays in $API_BODY_FILE (offered_in reads it again).
offered_nosd() {
	local status
	status="$(api_status POST /api/v1/updates/check)"
	[ "$status" = 200 ] || fail "update check answered $status: $(cat "$API_BODY_FILE")"
	offered_in "$API_BODY_FILE" nosd
}

# offered_in <check answer file> <package>: the version offered (empty for none).
offered_in() {
	jq -r --arg p "$2" '.latest_version.packages[]? | select(.name == $p) | .new_version' "$1"
}

# The newer nosd is in the beta suite only.
log "checking for updates on the stable channel"
[ "$(api GET /api/v1/updates/channel | jq -r .channel)" = stable ] || fail "a new install is not on the stable channel"
offered="$(offered_nosd)"
[ -z "$offered" ] || fail "the stable channel offers nosd $offered"
log "ok: stable offers no newer nosd"

log "switching to the beta channel"
status="$(api_status POST /api/v1/updates/channel '{"channel":"beta"}')"
[ "$status" = 200 ] || fail "channel switch answered $status: $(cat "$API_BODY_FILE")"
offered="$(offered_nosd)"
[ "$offered" = "$NEXT" ] || fail "the beta channel offers nosd '${offered:-nothing}', want $NEXT"
log "ok: nosd $NEXT is offered on beta"
# nos-agent runs the update, and is updated by it (pre-v1 #50).
agent_next="$(offered_in "$API_BODY_FILE" nos-agent)"
case "$agent_next" in *+upgradetest1) ;; *) fail "the beta channel offers nos-agent '${agent_next:-nothing}', want the test's newer one" ;; esac
log "ok: nos-agent $agent_next is offered on beta"

log "applying the update"
api POST /api/v1/updates/apply '{"packages":["nosd","nos-apps-runtime","nos-agent"]}' >/dev/null || fail "update apply"
progress="$(wait_progress success failed rolled_back)"
[ "$(jq -r .state <<<"$progress")" = success ] || fail "update ended $(jq -r .state <<<"$progress"): $(jq -c '{message,error,logs:[.logs[-12:][]?.message]}' <<<"$progress")"
snapshot="$(jq -r '.snapshot_id // empty' <<<"$progress")"
[ -n "$snapshot" ] || fail "the update saved no snapshot"
log "ok: updated (snapshot $snapshot)"

check="$(api POST /api/v1/updates/check)" || fail "update check after the update"
[ -z "$(jq -r '.latest_version.packages[]? | select(.name == "nosd") | .new_version' <<<"$check")" ] ||
	fail "nosd is still offered after the update: $(jq -c . <<<"$check")"
log "ok: nosd $NEXT is installed"
[ -z "$(jq -r '.latest_version.packages[]? | select(.name == "nos-agent") | .new_version' <<<"$check")" ] ||
	fail "nos-agent is still offered after the update: $(jq -c . <<<"$check")"
log "ok: nos-agent $agent_next is installed (and ran the rest of the update)"
kept="$(api GET /api/v1/updates/snapshots | jq -r --arg s "$snapshot" '.snapshots[] | select(.id == $s) | .description')"
case "$kept" in *"previous versions of 3 are kept"*) ;; *) fail "the snapshot does not keep the previous nosd, nos-apps-runtime and nos-agent: '$kept'" ;; esac
log "ok: the previous nosd, nos-apps-runtime and nos-agent are kept"
wait_app_running "after the update"
log "ok: the app still runs after the update"

make_share after-update || fail "share after the update"
[ "$(share_names)" = "after-update before-update" ] || fail "shares before the rollback: $(share_names)"

log "rolling back the update"
api POST /api/v1/updates/rollback "$(jq -nc --arg s "$snapshot" '{snapshot_id:$s}')" >/dev/null || fail "rollback"
# The previous nosd is reinstalled, then nosd restarts (and finishes the
# rollback) with the restored configuration.
progress="$(wait_progress rolled_back failed)"
[ "$(jq -r .state <<<"$progress")" = rolled_back ] || fail "rollback: $(jq -c '{message,error,logs:[.logs[-8:][]?.message]}' <<<"$progress")"
sleep 5
for _ in $(seq 1 60); do
	k -f "$BASE/api/v1/health" >/dev/null 2>&1 && break
	sleep 2
done
k -f "$BASE/api/v1/health" >/dev/null || fail "nosd did not come back after the rollback"
names=""
for _ in $(seq 1 10); do
	names="$(share_names 2>/dev/null || true)"
	[ -n "$names" ] && break
	sleep 3
done
[ "$names" = "before-update" ] || fail "shares after the rollback: '$names' (want before-update)"
log "ok: /etc/nos restored (the share made after the update is gone)"
# The test's next nosd is the same build under a newer package version, so
# the package version tells them apart: offered again means the old one is
# installed.
check="$(api POST /api/v1/updates/check)" || fail "update check after the rollback"
offered="$(jq -r '.latest_version.packages[]? | select(.name == "nosd") | .new_version' <<<"$check")"
[ "$offered" = "$NEXT" ] || fail "after the rollback the check offers nosd '${offered:-nothing}', want $NEXT again: $(jq -c . <<<"$check")"
log "ok: the nosd from before the update is installed again"
[ "$(jq -r '.latest_version.packages[]? | select(.name == "nos-agent") | .new_version' <<<"$check")" = "$agent_next" ] ||
	fail "after the rollback the check doesn't offer nos-agent $agent_next again: $(jq -c . <<<"$check")"
log "ok: the nos-agent from before the update is installed again, and runs"
wait_app_running "after the rollback"
log "ok: the app still runs after the rollback"

log "passed"
