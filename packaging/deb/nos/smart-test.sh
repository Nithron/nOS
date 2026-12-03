#!/bin/bash
# Starts a SMART short self-test on every disk that isn't removable. The
# drive runs it on its own (about two minutes) and keeps the result in its
# self-test log, which the SMART scan and the Disk Health page read.
# A disk without SMART, or busy with a test, is logged and skipped.
set -uo pipefail

list_json=$(lsblk --bytes --json -o NAME,PATH,TYPE,RM)
devices=$(echo "$list_json" | jq -r '.blockdevices[] | select(.type=="disk" and (.rm|not or .rm==false)) | .path // ("/dev/"+.name)')

for dev in $devices; do
  # The exit status is a bit mask; bits 0 to 2 mean the test didn't start.
  # The others are the disk's own state, which a failing disk sets (pre-v1
  # found 140).
  out=$(smartctl -t short "$dev" 2>&1)
  rc=$?
  if (( rc & 7 )); then
    out=$(smartctl -d nvme -t short "$dev" 2>&1)
    rc=$?
  fi
  if (( rc & 7 )); then
    echo "smart-test: $dev: not started: $(echo "$out" | tail -n 1)"
  else
    echo "smart-test: $dev: short self-test started"
  fi
done
exit 0
