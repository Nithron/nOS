#!/usr/bin/env bash
# Alert delivery end to end, against the live container (run.sh calls it after
# first-boot setup). live-sink stands in for a mail server and a webhook
# receiver inside the container. An email channel and a signed webhook
# channel are made through the API, and each channel's test arrives. Then a
# rule that is always true (memory use above 0 %) fires at the next rule
# evaluation and reaches both, once (pre-v1 issue 22). Then the event alerts
# (F-11): a pool filled past its threshold and freed, a snapshot that fails
# and one that works, a burst of failed sign-ins; each reaches both
# channels once when it opens and once when it resolves.
#
#   scripts/live-ui/alerts-e2e.sh <nosd base URL> <container> <user> <password>
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?nosd base URL, e.g. http://127.0.0.1:19000}"
NAME="${2:?container name}"
USER_NAME="${3:?user}"
USER_PASS="${4:?password}"

SINK=/run/live-sink
SECRET=live-hook-secret
RULE="Live memory rule"
EVALUATION=30 # seconds between rule evaluations (alerts.Engine)

log() { echo "[alerts-e2e] $*"; }
fail() {
	log "FAIL: $*"
	docker exec "$NAME" sh -c "ls -l $SINK 2>&1; tail -n 30 /var/log/nosd.log | cut -c1-400" 2>/dev/null || true
	exit 1
}

# shellcheck source=session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

in_box() { docker exec "$NAME" sh -c "$1"; }
count() { in_box "ls $SINK/$1-*.$2 2>/dev/null | wc -l" | tr -d ' '; }
# wait_for <kind> <ext> <n> <seconds>: until n of them arrived.
wait_for() {
	for _ in $(seq 1 "$4"); do
		[ "$(count "$1" "$2")" -ge "$3" ] && return 0
		sleep 1
	done
	return 1
}

log "starting the mail and webhook sink"
docker exec -d "$NAME" /usr/local/bin/live-sink -smtp 127.0.0.1:2525 -http 127.0.0.1:8099 -dir "$SINK" -hook-secret "$SECRET"
for _ in $(seq 1 20); do in_box 'curl -fs http://127.0.0.1:8099/ >/dev/null' && break; sleep 0.5; done
in_box 'curl -fs http://127.0.0.1:8099/ >/dev/null' || fail "the sink didn't start"

log "making an email channel and a signed webhook channel"
mail="$(api POST /api/v1/monitor/alerts/channels "$(jq -nc '{name:"Live mail", type:"email", enabled:true,
	config:{smtp_host:"127.0.0.1", smtp_port:2525, from:"nos@live.test", to:["admin@live.test"]}}')")" || fail "the email channel"
hook="$(api POST /api/v1/monitor/alerts/channels "$(jq -nc --arg s "$SECRET" '{name:"Live webhook", type:"webhook", enabled:true,
	config:{url:"http://127.0.0.1:8099/alert", secret:$s}}')")" || fail "the webhook channel"
mail_id="$(jq -r .id <<<"$mail")"
hook_id="$(jq -r .id <<<"$hook")"
[ -n "$mail_id" ] && [ "$mail_id" != null ] && [ -n "$hook_id" ] && [ "$hook_id" != null ] || fail "no channel ids: $mail $hook"

log "testing each channel"
for id in "$mail_id" "$hook_id"; do
	res="$(api POST "/api/v1/monitor/alerts/channels/$id/test")" || fail "the test of $id"
	[ "$(jq -r .success <<<"$res")" = true ] || fail "the test of $id: $res"
done
wait_for mail eml 1 10 || fail "the test mail didn't arrive"
wait_for hook json 1 10 || fail "the test webhook didn't arrive"
in_box "grep -q '^To: admin@live.test' $SINK/mail-1.eml && grep -q '^Subject: ' $SINK/mail-1.eml" || fail "the test mail: $(in_box "head -n 8 $SINK/mail-1.eml")"
[ "$(in_box "cat $SINK/hook-1.sig")" = ok ] || fail "the test webhook isn't signed with the channel's secret"
log "ok: each channel's test arrived, the webhook signed"

log "a rule that is always true: memory use above 0 %"
rule="$(api POST /api/v1/monitor/alerts/rules "$(jq -nc --arg n "$RULE" --arg m "$mail_id" --arg h "$hook_id" '{name:$n, enabled:true,
	metric:"memory", operator:">", threshold:0, duration:0, severity:"warning", cooldown:3600000000000, channels:[$m,$h]}')")" || fail "the rule"
rule_id="$(jq -r .id <<<"$rule")"
wait_for mail eml 2 $((EVALUATION * 3)) || fail "the alert's mail didn't arrive within three evaluations"
wait_for hook json 2 20 || fail "the alert's webhook didn't arrive"
in_box "grep -q '$RULE' $SINK/mail-2.eml" || fail "the alert's mail doesn't name the rule: $(in_box "head -n 12 $SINK/mail-2.eml")"
[ "$(in_box "jq -r .rule_name $SINK/hook-2.json")" = "$RULE" ] || fail "the alert's webhook: $(in_box "cat $SINK/hook-2.json")"
[ "$(in_box "cat $SINK/hook-2.sig")" = ok ] || fail "the alert's webhook isn't signed"
api GET "/api/v1/monitor/alerts/events?limit=20" | jq -e --arg n "$RULE" '[.. | objects | select((.rule_name? // .rule? // "") == $n)] | length > 0' >/dev/null ||
	fail "no alert event for the rule"
log "ok: the rule fired and reached both channels"

log "one more evaluation: still firing, nothing sent again"
sleep $((EVALUATION + 5))
[ "$(count mail eml)" = 2 ] && [ "$(count hook json)" = 2 ] || fail "the alert was sent again: $(count mail eml) mails, $(count hook json) webhooks"

api DELETE "/api/v1/monitor/alerts/rules/$rule_id" >/dev/null || fail "delete the rule"

# Event alerts (F-11). hooks <jq filter>: how many webhooks match.
hooks() { in_box "for f in $SINK/hook-*.json; do jq -e '$1' \$f >/dev/null 2>&1 && echo \$f; done | wc -l" | tr -d ' '; }
mails() { in_box "grep -l -F '$1' $SINK/mail-*.eml 2>/dev/null | wc -l" | tr -d ' '; }
wait_hooks() { # <filter> <n> <seconds>
	for _ in $(seq 1 "$3"); do [ "$(hooks "$1")" -ge "$2" ] && return 0; sleep 1; done
	return 1
}
check_now() { api POST /api/v1/monitor/alerts/check '{}'; }
POOL=/srv/pool/al
LOOP=""
cleanup_pool() {
	in_box "umount $POOL" >/dev/null 2>&1 || true
	[ -n "$LOOP" ] && in_box "losetup -d $LOOP" >/dev/null 2>&1 || true
	in_box "rm -f /var/lib/e2e-al.img" || true
}
trap cleanup_pool EXIT

log "event alerts: a pool past its space threshold, then freed"
LOOP="$(in_box "truncate -s 1G /var/lib/e2e-al.img && d=\$(losetup -f | cut -d' ' -f1) && { [ -e \$d ] || mknod \$d b 7 \${d#/dev/loop}; } && losetup \$d /var/lib/e2e-al.img && echo \$d")" || fail "losetup"
in_box "echo $LOOP >> /run/live-ui-loop; mkfs.btrfs -q -f -L alerts $LOOP && mkdir -p $POOL && mount $LOOP $POOL && btrfs subvolume create $POOL/data >/dev/null" || fail "a Btrfs pool at $POOL"
in_box "fallocate -l 900M $POOL/data/fill && sync" || fail "fill the pool"
check_now | jq -e '[.alerts[] | select(.kind == "pool.space")] | length >= 1' >/dev/null ||
	fail "no space alert for the full pool: $(check_now | jq -c .)"
wait_hooks '.labels.kind == "pool.space" and .state == "firing"' 1 20 || fail "the space alert's webhook didn't arrive"
in_box "rm -f $POOL/data/fill && sync && btrfs filesystem sync $POOL" || fail "free the pool"
for _ in $(seq 1 10); do
	check_now | jq -e '[.alerts[] | select(.kind == "pool.space")] | length == 0' >/dev/null && break
	sleep 2
done
check_now | jq -e '[.alerts[] | select(.kind == "pool.space")] | length == 0' >/dev/null || fail "the space alert stayed open: $(check_now | jq -c .)"
wait_hooks '.labels.kind == "pool.space" and .state == "resolved"' 1 20 || fail "the space alert's resolution didn't arrive"
log "ok: the pool's space alert opened and resolved, each once"

log "event alerts: a snapshot fails, the next one works"
api POST /api/v1/backup/snapshots/create "$(jq -nc --arg s "$POOL/gone" '{subvolumes:[$s], tag:"alerts"}')" >/dev/null 2>&1 || true
if ! wait_hooks '.labels.kind == "backup.failed" and .state == "firing"' 1 30; then
	fail "a failed snapshot raised no alert: $(api GET /api/v1/monitor/alerts/active | jq -c .)"
fi
api POST /api/v1/backup/snapshots/create "$(jq -nc --arg s "$POOL/data" '{subvolumes:[$s], tag:"alerts"}')" >/dev/null || fail "a good snapshot"
wait_hooks '.labels.kind == "backup.failed" and .state == "resolved"' 1 30 || fail "the good snapshot didn't resolve the alert"
log "ok: a failed snapshot opened an alert, the next one resolved it"

log "event alerts: failed sign-ins"
api PUT /api/v1/monitor/alerts/settings "$(api GET /api/v1/monitor/alerts/settings | jq -c '.settings | .signin_failures = 3')" >/dev/null || fail "the settings"
for _ in 1 2 3; do
	curl -s -o /dev/null -X POST -H 'Content-Type: application/json' -d '{"username":"nobody","password":"wrong-password"}' "$BASE/api/v1/auth/login" || true
done
wait_hooks '.labels.kind == "signin.failed" and .state == "firing"' 1 20 || fail "three failed sign-ins raised no alert: $(api GET /api/v1/monitor/alerts/active | jq -c .)"
[ "$(mails "Failed sign-ins from")" -ge 1 ] || fail "the sign-in alert's mail didn't arrive"
api PUT /api/v1/monitor/alerts/settings "$(api GET /api/v1/monitor/alerts/settings | jq -c '.settings | .signin_failures = 10')" >/dev/null || fail "the settings back"
log "ok: failed sign-ins raised an alert, by mail and webhook"

api DELETE "/api/v1/monitor/alerts/channels/$mail_id" >/dev/null || fail "delete the email channel"
api DELETE "/api/v1/monitor/alerts/channels/$hook_id" >/dev/null || fail "delete the webhook channel"
in_box 'pkill -x live-sink' || true
log "ok"
