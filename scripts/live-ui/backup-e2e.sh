#!/usr/bin/env bash
# Backups end to end (pre-v1 #22, F-10): a schedule runs on its own and its
# retention prunes; a snapshot is replicated over SSH (btrfs send/receive)
# to another Btrfs disk; then the schedule is removed; a deleted file is
# restored from a snapshot.
#
#   scripts/live-ui/backup-e2e.sh <nosd base URL> <container> <user> <password>
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?nosd base URL}"
NAME="${2:?container name}"
USER_NAME="${3:?user}"
USER_PASS="${4:?password}"
SRC=/srv/pool/bk
DST=/srv/replica

# To stderr: a helper's failure inside $(...) still shows.
log() { echo "[backup-e2e] $*" >&2; }
in_box() { docker exec "$NAME" sh -c "$1"; }
fail() {
	log "FAIL: $*"
	in_box 'tail -n 40 /var/log/nosd.log | cut -c1-400' 2>/dev/null || true
	in_box 'tail -n 20 /var/log/nos-agent.log' 2>/dev/null || true
	exit 1
}
LOOPS=()
cleanup() {
	in_box "umount $SRC $DST" >/dev/null 2>&1 || true
	for d in "${LOOPS[@]}"; do in_box "losetup -d $d" >/dev/null 2>&1 || true; done
	in_box "rm -f /var/lib/e2e-bk-*.img" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# shellcheck source=session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

disk() { # name mountpoint
	local d
	d="$(in_box "truncate -s 512M /var/lib/e2e-bk-$1.img && d=\$(losetup -f | cut -d' ' -f1) && { [ -e \$d ] || mknod \$d b 7 \${d#/dev/loop}; } && losetup \$d /var/lib/e2e-bk-$1.img && echo \$d")" || fail "losetup $1"
	LOOPS+=("$d")
	in_box "echo $d >> /run/live-ui-loop; mkfs.btrfs -q -f $d && mkdir -p $2 && mount $d $2" || fail "a Btrfs disk at $2"
}
disk src "$SRC"
disk dst "$DST"
in_box "btrfs subvolume create $SRC/data >/dev/null && echo 'family photos' > $SRC/data/note.txt" || fail "the data subvolume"

log "a schedule every 10 s, keeping 2"
sched="$(api POST /api/v1/backup/schedules "$(jq -nc --arg s "$SRC/data" '{name:"e2e",enabled:true,subvolumes:[$s],frequency:{type:"cron",cron:"*/10 * * * * *"},retention:{min_keep:2}}')")" ||
	fail "create the schedule: $(cat "$API_BODY_FILE")"
sid="$(jq -r .id <<<"$sched")"
count() { api GET "/api/v1/backup/snapshots?subvolume=$SRC/data" | jq '.snapshots | length'; }
for _ in $(seq 1 30); do [ "$(count)" -ge 2 ] && break; sleep 2; done
[ "$(count)" -ge 2 ] || fail "the schedule made $(count) snapshots in 60 s"
sleep 35 # three or four more runs
n="$(count)"
[ "$n" -le 2 ] || fail "retention keeps 2, $n are there: $(api GET "/api/v1/backup/snapshots?subvolume=$SRC/data" | jq -c '[.snapshots[].created_at]')"
on_disk="$(in_box "ls $SRC/data/.snapshots 2>/dev/null | wc -l")"
[ "$on_disk" -le 2 ] || fail "retention: $on_disk snapshots on disk"
api DELETE "/api/v1/backup/schedules/$sid" >/dev/null || fail "delete the schedule"
log "ok: the schedule ran on its own; retention kept $n"

log "replicating over SSH to $DST"
in_box "rm -f /tmp/e2e_key /tmp/e2e_key.pub && ssh-keygen -q -t ed25519 -N '' -f /tmp/e2e_key && cat /tmp/e2e_key.pub >> /root/.ssh/authorized_keys && chmod 600 /root/.ssh/authorized_keys" || fail "the SSH key"
dest="$(api POST /api/v1/backup/destinations "$(jq -nc --arg p "$DST" '{name:"e2e replica",type:"ssh",enabled:true,host:"127.0.0.1",port:22,user:"root",path:$p}')")" ||
	fail "create the destination: $(cat "$API_BODY_FILE")"
did="$(jq -r .id <<<"$dest")"
key="$(in_box 'cat /tmp/e2e_key')"
api POST "/api/v1/backup/destinations/$did/key" "$(jq -nc --arg k "$key" '{key:$k}')" >/dev/null || fail "store the key: $(cat "$API_BODY_FILE")"
code="$(api_status POST "/api/v1/backup/destinations/$did/test")"
[ "$code" = 200 ] || fail "test the destination: $code $(cat "$API_BODY_FILE")"
snap="$(api GET "/api/v1/backup/snapshots?subvolume=$SRC/data" | jq -r '.snapshots | max_by(.created_at) | .id')"
job="$(api POST /api/v1/backup/replicate "$(jq -nc --arg d "$did" --arg s "$snap" '{destination_id:$d, snapshot_id:$s}')")" || fail "replicate: $(cat "$API_BODY_FILE")"
jid="$(jq -r .id <<<"$job")"
state=""
for _ in $(seq 1 60); do
	state="$(api GET "/api/v1/backup/jobs/$jid" | jq -r .state)"
	case "$state" in succeeded | completed) break ;; failed | canceled)
		in_box "cat /run/live-units/nos-backup-$jid.service.log" 2>/dev/null || true
		fail "replication $state: $(api GET "/api/v1/backup/jobs/$jid" | jq -c '{error, log: [.log_entries[].message]}')" ;;
	esac
	sleep 2
done
case "$state" in succeeded | completed) ;; *) fail "replication is '$state' after 120 s" ;; esac
got="$(in_box "find $DST -name note.txt -exec cat {} \; | head -1")"
[ "$got" = "family photos" ] || fail "the replica doesn't hold the file: '$got' ($(in_box "btrfs subvolume list $DST"))"
in_box "test -d $DST/data" || fail "the replica isn't in the share's folder on the destination: $(in_box "ls $DST")"
log "ok: replicated over SSH; the file is in the replica, in the share's folder"

# F-10 part b: the next snapshot goes as an increment; the destination's
# snapshots are the restore points; one deleted here comes back.
wait_job() { # job id
	local st=""
	for _ in $(seq 1 60); do
		st="$(api GET "/api/v1/backup/jobs/$1" | jq -r .state)"
		case "$st" in succeeded | failed | canceled) break ;; esac
		sleep 2
	done
	echo "$st"
}
in_box "echo 'second' > $SRC/data/second.txt" || fail "a second file"
j2="$(api POST /api/v1/backup/snapshots/create "$(jq -nc --arg s "$SRC/data" '{subvolumes:[$s], tag:"second"}')" | jq -r .id)" || fail "a second snapshot"
[ "$(wait_job "$j2")" = succeeded ] || fail "the second snapshot"
snap2="$(api GET "/api/v1/backup/snapshots?subvolume=$SRC/data" | jq -r '.snapshots | max_by(.created_at) | .id')"
job2="$(api POST /api/v1/backup/replicate "$(jq -nc --arg d "$did" --arg s "$snap2" '{destination_id:$d, snapshot_id:$s}')" | jq -r .id)" || fail "replicate the second"
[ "$(wait_job "$job2")" = succeeded ] || fail "the second replication: $(api GET "/api/v1/backup/jobs/$job2" | jq -c '{error, log: [.log_entries[].message]}')"
[ "$(api GET "/api/v1/backup/jobs/$job2" | jq -r .incremental)" = true ] || fail "the second replication wasn't incremental"
log "ok: the second snapshot went as an increment"
api DELETE "/api/v1/backup/snapshots/$snap" >/dev/null || fail "delete the first snapshot here"
point="$(api GET /api/v1/backup/restore/points | jq -c --arg d "$did" '[.restore_points[] | select(.destination_id == $d)] | min_by(.timestamp)')"
[ "$(jq -r .share <<<"$point")" = data ] || fail "the destination's snapshots aren't restore points: $(api GET /api/v1/backup/restore/points | jq -c .)"
fj="$(api POST /api/v1/backup/restore/fetch "$(jq -nc --arg d "$did" --argjson p "$point" --arg s "$SRC/data" '{destination_id:$d, share:$p.share, name:$p.name, subvolume:$s}')" | jq -r .id)" ||
	fail "fetch: $(cat "$API_BODY_FILE")"
[ "$(wait_job "$fj")" = succeeded ] || fail "the fetch: $(api GET "/api/v1/backup/jobs/$fj" | jq -c '{error, log: [.log_entries[].message]}')"
back="$(api GET "/api/v1/backup/jobs/$fj" | jq -r .snapshot_id)"
api GET "/api/v1/backup/snapshots/$back/files?path=" | jq -e '.entries[] | select(.name == "note.txt")' >/dev/null || fail "the fetched snapshot has no note.txt"
api DELETE "/api/v1/backup/destinations/$did" >/dev/null || true
log "ok: a snapshot deleted here came back from the destination"

# A file deleted from the share comes back from a snapshot (F-10): it goes
# into a new folder, and nothing in the share is overwritten. (The snapshot
# is the one that came back from the destination.)
snap="$back"
log "restoring a deleted file from a snapshot"
in_box "rm $SRC/data/note.txt && echo 'kept' > $SRC/data/other.txt" || fail "delete the file"
api GET "/api/v1/backup/snapshots/$snap/files?path=" | jq -e '.entries[] | select(.name == "note.txt" and (.dir | not))' >/dev/null ||
	fail "the snapshot's listing has no note.txt: $(cat "$API_BODY_FILE" 2>/dev/null)"
restored="$(api POST "/api/v1/backup/snapshots/$snap/restore" '{"paths":["note.txt"]}')" || fail "restore: $(cat "$API_BODY_FILE")"
folder="$(jq -r .folder <<<"$restored")"
case "$folder" in "Restored from snapshot "*) ;; *) fail "restored into '$folder'" ;; esac
got="$(in_box "cat '$SRC/data/$folder/note.txt'")"
[ "$got" = "family photos" ] || fail "the restored file holds '$got'"
[ "$(in_box "cat $SRC/data/other.txt")" = kept ] || fail "a file of the share changed"
in_box "test ! -e $SRC/data/note.txt" || fail "the restore wrote into the share's own folder"
code="$(api_status GET "/api/v1/backup/snapshots/$snap/files?path=../..")"
[ "$code" = 400 ] || fail "a path out of the snapshot answered $code"
log "ok: the deleted file is back, in '$folder'"
# F-10 part c: an rclone destination on S3 (VersityGW, an S3 gateway over a
# folder, in this container's Docker; MinIO no longer publishes images). The
# streams there are encrypted, nosd keeps no secret, the second snapshot goes
# as an increment, and one comes back through its chain.
log "an rclone destination on S3 (VersityGW)"
in_box "docker run -d --name e2e-s3 -p 127.0.0.1:9100:7070 versity/versitygw:latest --access e2eaccess --secret e2e-s3-secret --port :7070 posix /tmp >/dev/null" ||
	fail "start the S3 server"
for _ in $(seq 1 30); do [ "$(in_box "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9100/")" != 000 ] && break; sleep 2; done
cloud_req() {
	jq -nc --arg secret "$1" '{name:"e2e cloud", type:"rclone", backend:"s3", remote_path:"nos-e2e/office", enabled:true,
		params:{provider:"Other", access_key_id:"e2eaccess", secret_access_key:$secret, endpoint:"http://127.0.0.1:9100"}}'
}
# A wrong secret is refused when the destination is added, and said so.
code="$(api_status POST /api/v1/backup/destinations "$(cloud_req wrong-secret)")"
[ "$code" = 502 ] && jq -e '.error.code == "destination.credentials"' "$API_BODY_FILE" >/dev/null ||
	fail "a wrong S3 secret: $code $(cat "$API_BODY_FILE")"
code="$(api_status POST /api/v1/backup/destinations "$(cloud_req e2e-s3-secret)")"
[ "$code" = 201 ] || fail "create the rclone destination: $code $(cat "$API_BODY_FILE")"
cloud="$(cat "$API_BODY_FILE")"
cid="$(jq -r .id <<<"$cloud")"
jq -e '.recovery | test("Crypt password")' <<<"$cloud" >/dev/null || fail "no recovery text for the new destination"
in_box "! grep -rq e2e-s3-secret /var/lib/nos/backup/" || fail "nosd keeps the S3 secret"
code="$(api_status POST /api/v1/backup/replicate "$(jq -nc --arg d "$cid" --arg s "$snap2" '{destination_id:$d, snapshot_id:$s}')")"
[ "$code" = 409 ] && jq -e '.error.code == "destination.recovery_unconfirmed"' "$API_BODY_FILE" >/dev/null ||
	fail "a send before the recovery text was confirmed as saved: $code $(cat "$API_BODY_FILE")"
api POST "/api/v1/backup/destinations/$cid/recovery-saved" '{}' | jq -e .recovery_confirmed >/dev/null || fail "confirm the recovery text"
# A snapshot to send whole, then one that goes as an increment from it.
snapshot_now() { # tag; prints the new snapshot's id
	local j
	j="$(api POST /api/v1/backup/snapshots/create "$(jq -nc --arg s "$SRC/data" --arg t "$1" '{subvolumes:[$s], tag:$t}')" | jq -r .id)" || fail "snapshot $1"
	[ "$(wait_job "$j")" = succeeded ] || fail "snapshot $1"
	api GET "/api/v1/backup/snapshots?subvolume=$SRC/data" | jq -r '.snapshots | max_by(.created_at) | .id'
}
send_to() { # destination, snapshot; prints whether it went as an increment
	local j
	j="$(api POST /api/v1/backup/replicate "$(jq -nc --arg d "$1" --arg s "$2" '{destination_id:$d, snapshot_id:$s}')" | jq -r .id)" || fail "send to $1"
	[ "$(wait_job "$j")" = succeeded ] || fail "the send: $(api GET "/api/v1/backup/jobs/$j" | jq -c '{error, log: [.log_entries[].message]}')"
	api GET "/api/v1/backup/jobs/$j" | jq -r '.incremental // false' # omitted when false
}
in_box "echo 'cloud one' > $SRC/data/cloud1.txt" || fail "a file for the cloud"
c1="$(snapshot_now cloud1)"
[ "$(send_to "$cid" "$c1")" = false ] || fail "the first send to S3 wasn't whole"
in_box "echo 'cloud two' > $SRC/data/cloud2.txt" || fail "a second file for the cloud"
sleep 1
c2="$(snapshot_now cloud2)"
[ "$(send_to "$cid" "$c2")" = true ] || fail "the second send to S3 wasn't an increment"
n="$(api GET "/api/v1/backup/destinations/$cid/snapshots" | jq '.snapshots | length')"
[ "$n" = 2 ] || fail "the S3 destination lists $n snapshots"
in_box "rclone --config /etc/nos/backup/rclone.conf lsf -R $(jq -r .remote_name <<<"$cloud")-base: | grep -q 'data/'" &&
	fail "the share's name is readable on S3: the streams aren't encrypted"
log "ok: sent to S3 whole, then as an increment, encrypted, no secret kept by nosd"
# The second comes back through its chain while the first is still here.
last="$(api GET "/api/v1/backup/destinations/$cid/snapshots" | jq -c '[.snapshots[]] | max_by(.time)')"
api DELETE "/api/v1/backup/snapshots/$c2" >/dev/null || fail "delete the second snapshot here"
code="$(api_status POST /api/v1/backup/restore/fetch "$(jq -nc --arg d "$cid" --argjson p "$last" --arg s "$SRC/data" '{destination_id:$d, share:$p.share, name:$p.name, subvolume:$s}')")"
[ "$code" = 202 ] || fail "fetch from S3: $code $(cat "$API_BODY_FILE")"
fc="$(jq -r .id "$API_BODY_FILE")"
[ "$(wait_job "$fc")" = succeeded ] || fail "the fetch from S3: $(api GET "/api/v1/backup/jobs/$fc" | jq -c '{error, log: [.log_entries[].message]}')"
back2="$(api GET "/api/v1/backup/jobs/$fc" | jq -r .snapshot_id)"
api GET "/api/v1/backup/snapshots/$back2/files?path=" | jq -e '.entries[] | select(.name == "cloud2.txt")' >/dev/null || fail "the snapshot from S3 has no cloud2.txt"
api GET "/api/v1/backup/snapshots/$c1/files?path=" | jq -e '.entries[] | select(.name == "cloud1.txt")' >/dev/null || fail "the first snapshot here changed"
in_box "! ls -a $SRC/data/.snapshots | grep -q receiving" || fail "the fetch left its folder behind"
# The destination goes before its server, so no page lists one it can't
# reach (the page walk counts the 502 as a broken page).
api DELETE "/api/v1/backup/destinations/$cid" >/dev/null || fail "remove the S3 destination"
in_box "docker rm -f e2e-s3 >/dev/null" || true
log "ok: a snapshot came back from S3 through its streams"

# The same over SFTP, to any server, files only.
log "an rclone destination over SFTP"
in_box "docker run -d --name e2e-sftp -p 127.0.0.1:2222:22 atmoz/sftp e2e:e2e-sftp-pass:::upload >/dev/null" || fail "start the SFTP server"
# Docker's proxy takes the port at once; wait for sshd's own host key.
for _ in $(seq 1 30); do in_box "ssh-keyscan -T 3 -p 2222 127.0.0.1 2>/dev/null | grep -q ssh-" && break; sleep 2; done
code="$(api_status POST /api/v1/backup/destinations "$(jq -nc '{name:"e2e sftp", type:"rclone", backend:"sftp", remote_path:"upload/nos", enabled:true,
	params:{host:"127.0.0.1", port:"2222", user:"e2e", pass:"e2e-sftp-pass"}}')")"
[ "$code" = 201 ] || fail "create the SFTP destination: $code $(cat "$API_BODY_FILE")"
sid="$(jq -r .id "$API_BODY_FILE")"
api POST "/api/v1/backup/destinations/$sid/recovery-saved" '{}' >/dev/null || fail "confirm the SFTP recovery text"
send_to "$sid" "$c1" >/dev/null
n="$(api GET "/api/v1/backup/destinations/$sid/snapshots" | jq '.snapshots | length')"
[ "$n" = 1 ] || fail "the SFTP destination lists $n snapshots"
api DELETE "/api/v1/backup/destinations/$sid" >/dev/null || fail "remove the SFTP destination"
in_box "docker rm -f e2e-sftp >/dev/null" || true
log "ok: sent over SFTP"
log "passed"
