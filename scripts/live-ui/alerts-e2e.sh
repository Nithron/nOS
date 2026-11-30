#!/usr/bin/env bash
# Alert delivery end to end, against the live container (run.sh calls it after
# first-boot setup). live-sink stands in for a mail server and a webhook
# receiver inside the container. An email channel and a signed webhook
# channel are made through the API, and each channel's test arrives. Then a
# rule that is always true (memory use above 0 %) fires at the next rule
# evaluation and reaches both, once (pre-v1 issue 22).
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
api DELETE "/api/v1/monitor/alerts/channels/$mail_id" >/dev/null || fail "delete the email channel"
api DELETE "/api/v1/monitor/alerts/channels/$hook_id" >/dev/null || fail "delete the webhook channel"
in_box 'pkill -x live-sink' || true
log "ok"
