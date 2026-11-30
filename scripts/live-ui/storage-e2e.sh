#!/usr/bin/env bash
# Storage end to end, against the live container (run.sh calls it after
# first-boot setup): nosd and nos-agent create a RAID1 pool on two fresh
# loop devices through the API, as the web interface does, then the test
# checks the pool on the system (mount, profile, subvolumes, /etc/fstab),
# changes its mount options (fstab line and remount),
# takes and lists a snapshot, scrubs it, refuses a device that is in use,
# destroys the pool again, and imports an existing btrfs filesystem.
#
#   scripts/live-ui/storage-e2e.sh <nosd base URL> <container> <user> <password>
#
# Needs curl, jq and docker (the container is privileged: loop devices).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?nosd base URL, e.g. http://127.0.0.1:19000}"
NAME="${2:?container name}"
USER_NAME="${3:?user}"
USER_PASS="${4:?password}"
POOL=e2epool
MOUNT="/srv/pool/$POOL"
LOOPS=()

log() { echo "[storage-e2e] $*"; }
in_box() { docker exec "$NAME" sh -c "$1"; }
fail() {
	log "FAIL: $*"
	log "--- nosd log"
	in_box 'tail -n 40 /var/log/nosd.log | cut -c1-400' 2>/dev/null || true
	log "--- nos-agent log"
	in_box 'tail -n 40 /var/log/nos-agent.log' 2>/dev/null || true
	exit 1
}
cleanup() {
	in_box "umount $MOUNT 2>/dev/null; umount /srv/pool/e2eimport 2>/dev/null; sed -i '\\| /srv/pool/e2eimport |d' /etc/fstab; true" >/dev/null 2>&1 || true
	for dev in "${LOOPS[@]}"; do
		in_box "losetup -d $dev" >/dev/null 2>&1 || true
	done
	in_box "rm -f /var/lib/e2e-*.img" >/dev/null 2>&1 || true
}
trap cleanup EXIT

log "signing in as $USER_NAME"
# shellcheck source=session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

log "two empty disks (loop devices)"
for i in 1 2; do
	# A privileged container sees the host's /dev as it was at start: make
	# the next loop device's node if it is new.
	dev="$(in_box "truncate -s 512M /var/lib/e2e-$i.img && d=\$(losetup -f | cut -d' ' -f1) && { [ -e \$d ] || mknod \$d b 7 \${d#/dev/loop}; } && losetup \$d /var/lib/e2e-$i.img && echo \$d")" || fail "losetup"
	LOOPS+=("$dev")
	# run.sh detaches whatever is listed here if this script dies first
	in_box "echo $dev >> /run/live-ui-loop"
done
log "disks: ${LOOPS[*]}"
devices="$(printf '%s\n' "${LOOPS[@]}" | jq -R . | jq -sc .)"
spec="$(jq -nc --arg n "$POOL" --arg m "$MOUNT" --argjson d "$devices" \
	'{name:$n, mountpoint:$m, devices:$d, raidData:"raid1", raidMeta:"raid1"}')"

# The existing pool's disk is refused (it is mounted).
pool1_dev="$(in_box "findmnt -no SOURCE /mnt/pool1")" || fail "pool1 is not mounted"
code="$(api_status POST /api/v1/pools/plan-create "$(jq -nc --arg d "$pool1_dev" '{name:"busy", devices:[$d]}')")"
[ "$code" = 409 ] || fail "a pool on the mounted $pool1_dev: $code $(cat "$API_BODY_FILE")"
log "ok: a disk in use is refused"

log "planning $POOL"
plan="$(api POST /api/v1/pools/plan-create "$spec")" || fail "plan-create: $plan"
jq -e '.plan.steps | map(.command) | any(test("mkfs.btrfs"))' <<<"$plan" >/dev/null || fail "no mkfs step in the plan: $plan"
mount_options="$(jq -r .mountOptions <<<"$plan")"
in_box "test ! -e $MOUNT" || fail "planning created $MOUNT"

log "creating $POOL"
tx="$(api POST /api/v1/pools/apply-create "$(jq -c --arg o "$mount_options" '. + {mountOptions:$o, confirm:"CREATE"}' <<<"$spec")" | jq -r .tx_id)"
[ -n "$tx" ] && [ "$tx" != null ] || fail "apply-create gave no transaction"
for _ in $(seq 1 120); do
	status="$(api GET "/api/v1/pools/tx/$tx/status")"
	[ "$(jq -r '.finishedAt // empty' <<<"$status")" != "" ] && break
	sleep 1
done
jq -e .ok <<<"$status" >/dev/null || fail "create transaction: $status"
log "ok: transaction $tx finished"

# On the system: mounted, RAID1, the default subvolumes, a real fstab line.
[ "$(in_box "findmnt -no FSTYPE $MOUNT")" = btrfs ] || fail "$MOUNT is not a mounted btrfs"
in_box "btrfs filesystem df $MOUNT" | grep -q '^Data, RAID1' || fail "data is not RAID1: $(in_box "btrfs filesystem df $MOUNT")"
for sv in data snaps apps; do
	in_box "btrfs subvolume show $MOUNT/$sv" >/dev/null || fail "no subvolume $sv"
done
uuid="$(in_box "findmnt -no UUID $MOUNT")"
line="$(in_box "grep ' $MOUNT ' /etc/fstab")" || fail "no fstab line for $MOUNT"
[[ "$line" == "UUID=$uuid $MOUNT btrfs "*nofail* ]] || fail "fstab line: $line (uuid $uuid)"
log "ok: mounted RAID1 with data, snaps and apps; fstab: $line"

pools="$(api GET /api/v1/pools)"
jq -e --arg m "$MOUNT" 'any(.[]; .mount == $m)' <<<"$pools" >/dev/null || fail "GET /pools lacks $MOUNT: $pools"
log "ok: the pool is listed"

# Mount options: nos-agent rewrites this pool's fstab line (UUID and nofail
# kept, the other lines untouched) and remounts it. This used to replace the
# line with a literal "UUID=<uuid>" line, so the next boot lost the pool.
log "changing the mount options"
pool_id="$(jq -r --arg m "$MOUNT" '.[] | select(.mount == $m) | .id' <<<"$pools")"
others_before="$(in_box "grep -v ' $MOUNT ' /etc/fstab")"
code="$(api_status POST "/api/v1/pools/$pool_id/mount-options" '{"mountOptions":"compress=zstd:6,noatime"}')"
[ "$code" = 200 ] || fail "mount-options: $code $(cat "$API_BODY_FILE")"
jq -e '.rebootRequired == false' "$API_BODY_FILE" >/dev/null || fail "not applied at once: $(cat "$API_BODY_FILE")"
line="$(in_box "grep ' $MOUNT ' /etc/fstab")" || fail "the fstab line for $MOUNT is gone"
[ "$line" = "UUID=$uuid $MOUNT btrfs compress=zstd:6,noatime,nosuid,nodev,nofail 0 0" ] || fail "fstab line after the change: $line"
[ "$(in_box "grep -v ' $MOUNT ' /etc/fstab")" = "$others_before" ] || fail "other fstab lines changed"
opts="$(in_box "findmnt -no OPTIONS $MOUNT")"
for o in compress=zstd:6 nosuid nodev; do
	grep -q "\(^\|,\)$o\(,\|$\)" <<<"$opts" || fail "remounted without $o: $opts"
done
code="$(api_status POST "/api/v1/pools/$pool_id/mount-options" '{"mountOptions":"noatime,suid"}')"
[ "$code" = 400 ] || [ "$code" = 422 ] || fail "suid accepted: $code"
log "ok: mount options applied: $line"

log "snapshot of $MOUNT/data"
in_box "echo before > $MOUNT/data/restore-me.txt"
code="$(api_status POST /api/v1/backup/snapshots/create "$(jq -nc --arg s "$MOUNT/data" '{subvolumes:[$s], tag:"e2e"}')")"
[ "$code" -lt 300 ] || fail "snapshot create: $code $(cat "$API_BODY_FILE")"
snap=""
for _ in $(seq 1 30); do
	snap="$(api GET /api/v1/backup/snapshots | jq -r --arg m "$MOUNT" '[.snapshots[]? | select((.path // .subvolume // "") | startswith($m))][0].path // empty')"
	[ -n "$snap" ] && break
	sleep 1
done
[ -n "$snap" ] || fail "the snapshot isn't listed: $(api GET /api/v1/backup/snapshots)"
[ "$(in_box "btrfs property get -ts '$snap' ro")" = "ro=true" ] || fail "snapshot $snap isn't read-only"
log "ok: snapshot $snap"

# Restore: the data subvolume goes back to the snapshot through the backup
# API. It never worked: nos-agent deleted the subvolume while it still held
# its own .snapshots (nested subvolumes), and the delete failed.
snap_id="$(api GET /api/v1/backup/snapshots | jq -r --arg p "$snap" '.snapshots[] | select(.path == $p) | .id')"
[ -n "$snap_id" ] || fail "no id for $snap"
in_box "echo after > $MOUNT/data/restore-me.txt && echo x > $MOUNT/data/made-later.txt"
log "restoring $MOUNT/data from $snap_id"
code="$(api_status POST /api/v1/backup/restore/apply "$(jq -nc --arg id "$snap_id" --arg t "$MOUNT/data" '{source_type:"local", source_id:$id, restore_type:"full", target_path:$t}')")"
[ "$code" = 202 ] || fail "restore apply: $code $(cat "$API_BODY_FILE")"
job="$(jq -r .id "$API_BODY_FILE")"
state=""
for _ in $(seq 1 60); do
	state="$(api GET "/api/v1/backup/jobs/$job" | jq -r '.state // empty')"
	case "$state" in succeeded | failed) break ;; esac
	sleep 1
done
[ "$state" = succeeded ] || fail "restore job $state: $(api GET "/api/v1/backup/jobs/$job" | jq -c '{error,logs}')"
[ "$(in_box "cat $MOUNT/data/restore-me.txt")" = before ] || fail "restore-me.txt wasn't restored"
in_box "test ! -e $MOUNT/data/made-later.txt" || fail "a file made after the snapshot survived the restore"
in_box "btrfs subvolume show $snap" >/dev/null || fail "the snapshot itself is gone after the restore"
in_box "ls $MOUNT/data/.snapshots" | grep -q -- '-pre-rollback$' || fail "no pre-rollback snapshot: $(in_box "ls $MOUNT/data/.snapshots")"
[ -z "$(in_box "ls -A $MOUNT | grep -E '^\.data\.(old|restore)-'" || true)" ] || fail "left behind: $(in_box "ls -A $MOUNT")"
[ "$(in_box "btrfs property get -ts $MOUNT/data ro")" = "ro=false" ] || fail "the restored subvolume is read-only"
log "ok: restored, the snapshots kept"

log "scrub"
api POST /api/v1/scrub/start "$(jq -nc --arg m "$MOUNT" '{mount:$m}')" >/dev/null || fail "scrub start"
for _ in $(seq 1 60); do
	scrub="$(api GET "/api/v1/pools/scrub/status?mount=$MOUNT")"
	[ "$(jq -r .status <<<"$scrub")" = finished ] && break
	sleep 1
done
jq -e '.status == "finished" and ((.errors // 0) == 0)' <<<"$scrub" >/dev/null || fail "scrub: $scrub"
log "ok: scrub finished without errors"

log "destroying $POOL"
code="$(api_status POST "/api/v1/pools/$pool_id/plan-destroy" '{"wipe":true,"force":true}')"
[ "$code" = 200 ] || fail "plan-destroy: $code $(cat "$API_BODY_FILE")"
code="$(api_status POST "/api/v1/pools/$pool_id/apply-destroy" '{"confirm":"DESTROY","wipe":true,"force":true}')"
[ "$code" = 200 ] || fail "apply-destroy: $code $(cat "$API_BODY_FILE")"
in_box "! findmnt $MOUNT >/dev/null" || fail "$MOUNT is still mounted"
in_box "! grep -q ' $MOUNT ' /etc/fstab" || fail "the fstab line is still there"
for dev in "${LOOPS[@]}"; do
	[ -z "$(in_box "wipefs -n $dev")" ] || fail "$dev still has a signature"
done
api GET /api/v1/pools | jq -e --arg m "$MOUNT" 'all(.[]; .mount != $m)' >/dev/null || fail "the destroyed pool is still listed"
log "ok: unmounted, out of fstab, disks wiped"

# Import: an existing btrfs filesystem (made here on the first disk, as one
# brought from another machine) becomes a pool through nos-agent's one
# operation: mounted nosuid,nodev, the pool subvolumes made, and the fstab
# line added only once the mount worked. (It used to write the fstab line
# first, ignore every error, and the agent refused the subvolumes.)
IMPORT_MOUNT=/srv/pool/e2eimport
log "importing an existing btrfs filesystem"
in_box "mkfs.btrfs -q -f -L e2eimport ${LOOPS[0]}" >/dev/null || fail "mkfs for the import"
import_uuid="$(in_box "blkid -s UUID -o value ${LOOPS[0]}")"
code="$(api_status POST /api/v1/pools/import "$(jq -nc --arg u "$import_uuid" --arg m "$IMPORT_MOUNT" '{uuid:$u, mountpoint:$m, mountOptions:"noatime,compress=zstd:3"}')")"
[ "$code" = 200 ] || fail "import: $code $(cat "$API_BODY_FILE")"
[ "$(in_box "findmnt -no FSTYPE $IMPORT_MOUNT")" = btrfs ] || fail "the imported pool isn't mounted"
opts="$(in_box "findmnt -no OPTIONS $IMPORT_MOUNT")"
for o in nosuid nodev; do grep -q "\(^\|,\)$o\(,\|$\)" <<<"$opts" || fail "imported without $o: $opts"; done
for sv in data snaps apps; do
	in_box "btrfs subvolume show $IMPORT_MOUNT/$sv" >/dev/null || fail "the import made no subvolume $sv"
done
line="$(in_box "grep ' $IMPORT_MOUNT ' /etc/fstab")" || fail "no fstab line for the import"
[ "$line" = "UUID=$import_uuid $IMPORT_MOUNT btrfs noatime,compress=zstd:3,nosuid,nodev,nofail 0 0" ] || fail "import fstab line: $line"
code="$(api_status POST /api/v1/pools/import "$(jq -nc --arg u "$import_uuid" '{uuid:$u, mountpoint:"/srv/pool/again"}')")"
[ "$code" = 502 ] || fail "importing the same pool twice answered $code"
in_box "umount $IMPORT_MOUNT && sed -i '\\| $IMPORT_MOUNT |d' /etc/fstab && wipefs -qa ${LOOPS[0]}" || fail "cleaning up the import"
log "ok: imported: $line"

# Quotas (F-8): a share's limit is a Btrfs qgroup on its subvolume. On an
# install /srv/shares is on the Btrfs root; here (overlayfs) a Btrfs disk is
# mounted there for the check, and taken away after.
log "a share with a 32 MiB quota"
qdev="$(in_box "truncate -s 512M /var/lib/e2e-q.img && d=\$(losetup -f | cut -d' ' -f1) && { [ -e \$d ] || mknod \$d b 7 \${d#/dev/loop}; } && losetup \$d /var/lib/e2e-q.img && echo \$d")" || fail "losetup for the quota check"
LOOPS+=("$qdev")
in_box "echo $qdev >> /run/live-ui-loop"
in_box "mkfs.btrfs -q -f $qdev && mkdir -p /srv/shares && mount $qdev /srv/shares" || fail "a Btrfs /srv/shares"
code="$(api_status POST /api/v1/shares '{"name":"quotacheck","owners":["user:'"$USER_NAME"'"],"quota_bytes":33554432}')"
[ "$code" = 201 ] || fail "share with a quota: $code $(cat "$API_BODY_FILE")"
in_box "btrfs qgroup show -reF --raw /srv/shares/quotacheck" | grep -q 33554432 || fail "no 32 MiB limit on the subvolume: $(in_box 'btrfs qgroup show -reF /srv/shares/quotacheck' 2>&1)"
if in_box "dd if=/dev/zero of=/srv/shares/quotacheck/big bs=1M count=48 conv=fsync status=none" 2>/dev/null; then
	fail "48 MiB went into a share limited to 32 MiB"
fi
usage="$(api GET /api/v1/shares/quotacheck/usage)" || fail "usage"
jq -e '.quota and .limit == 33554432 and .used > 0 and .used <= 33554432' <<<"$usage" >/dev/null || fail "usage: $usage"
api DELETE /api/v1/shares/quotacheck >/dev/null || fail "delete the quota share"
in_box "umount /srv/shares" || fail "unmount the Btrfs /srv/shares"
log "ok: writing past the quota failed; usage $(jq -c . <<<"$usage")"

log "passed"
