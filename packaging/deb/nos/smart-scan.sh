#!/bin/bash
set -uo pipefail

out_dir=/var/lib/nos/health/smart
mkdir -p "$out_dir"

list_json=$(lsblk --bytes --json -O -o NAME,PATH,TYPE,RM)
devices=$(echo "$list_json" | jq -r '.blockdevices[] | select(.type=="disk" and (.rm|not or .rm==false)) | .path // ("/dev/"+.name)')
for dev in $devices; do
  base=$(basename "$dev" | tr '/' '_')
  tmp=$(mktemp)
  # smartctl's exit status is a bit mask: bits 0 and 1 mean it couldn't run
  # or open the device; the others are the disk's own state (failing,
  # errors logged), with the output complete (pre-v1 found 140).
  smartctl -H -A -l selftest -j "$dev" >"$tmp" 2>/dev/null
  rc=$?
  if (( rc & 3 )); then
    smartctl -H -A -l selftest -j -d nvme "$dev" >"$tmp" 2>/dev/null
    rc=$?
  fi
  if (( rc & 3 )); then
    echo '{"error":"smartctl failed"}' >"$tmp"
  fi
  mv "$tmp" "$out_dir/$base.json"
done


