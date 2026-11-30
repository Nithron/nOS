#!/usr/bin/env bash
# The nos-agent and nosd maintainer scripts against a stand-in systemctl
# (and systemd-sysusers) that record their calls (pre-v1 #50). An update
# must not stop them: the update runs as its own unit, the new binary is put
# in place, and configure restarts them. If the new package fails to unpack,
# dpkg runs the old postinst with abort-upgrade, which must start the agent
# again: nosd rolls updates back through it.
#
#   tests/packaging/agent-nosd-scripts-test.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

for cmd in systemctl systemd-sysusers; do
	# shellcheck disable=SC2016 # $* and $CALLS are for the stand-in to expand
	printf '#!/bin/sh\necho "%s $*" >>"$CALLS"\nexit 0\n' "$cmd" >"$work/$cmd"
	chmod +x "$work/$cmd"
done

fails=0
run() { # <package> <script> <arguments...>: runs it, prints the systemctl calls
	local pkg="$1" script="$2"
	shift 2
	: >"$work/calls"
	CALLS="$work/calls" PATH="$work:$PATH" sh "$ROOT/packaging/deb/$pkg/debian/$script" "$@" >/dev/null 2>&1 || {
		echo "$pkg $script $* exited non-zero"
		fails=1
	}
	grep '^systemctl \(stop\|start\|restart\)' "$work/calls" || true
}
check() { # <description> <got> <want>
	if [ "$2" = "$3" ]; then
		echo "ok: $1"
	else
		printf 'FAIL: %s\n  got:  %s\n  want: %s\n' "$1" "$(echo "$2" | paste -sd'|')" "$(echo "$3" | paste -sd'|')"
		fails=1
	fi
}

check "an update doesn't stop nos-agent" "$(run nos-agent prerm upgrade 0.9.6)" ""
check "removing nos-agent stops it and the firewall unit" "$(run nos-agent prerm remove)" "systemctl stop nos-agent.service
systemctl stop nos-firewall.service"
check "configure restarts nos-agent (the new binary)" "$(run nos-agent postinst configure 0.9.5)" "systemctl restart nos-agent.service
systemctl start nos-firewall.service"
check "a failed unpack starts nos-agent again" "$(run nos-agent postinst abort-upgrade 0.9.6)" "systemctl start nos-agent.service"
check "a failed removal starts nos-agent again" "$(run nos-agent postinst abort-remove)" "systemctl start nos-agent.service"
check "an update doesn't stop nosd" "$(run nosd prerm upgrade 0.9.6)" ""
check "removing nosd stops it and the banner's path watch" "$(run nosd prerm remove)" "systemctl stop nosd.service
systemctl stop nos-issue-reload.path nos-issue-reload.service"
exit "$fails"
