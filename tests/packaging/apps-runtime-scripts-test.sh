#!/usr/bin/env bash
# The nos-apps-runtime maintainer scripts against a stand-in systemctl that
# records its calls and lists two app units (one failed, which systemctl
# marks with a bullet). An update must leave the apps alone; only removing
# the package stops and disables them.
#
#   tests/packaging/apps-runtime-scripts-test.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
PRERM="$ROOT/packaging/deb/nos-apps-runtime/debian/prerm"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

cat >"$work/systemctl" <<'STUB'
#!/bin/sh
echo "$*" >>"$CALLS"
case "$1" in
list-units)
	# what systemctl prints, the failed unit with its bullet unless --plain
	case " $* " in *" --plain "*) b="" ;; *) b="● " ;; esac
	printf '  nos-app@whoami.service loaded active exited nOS App - whoami\n'
	printf '%snos-app@broken.service loaded failed failed nOS App - broken\n' "$b"
	;;
is-active) exit 0 ;;
esac
exit 0
STUB
chmod +x "$work/systemctl"

fails=0
run() { # <argument>: runs prerm, prints the systemctl calls
	: >"$work/calls"
	CALLS="$work/calls" PATH="$work:$PATH" bash "$PRERM" "$@" >/dev/null 2>&1 || {
		echo "prerm $* exited non-zero"
		fails=1
	}
	grep -v '^list-units\|^is-active' "$work/calls" || true
}
check() { # <description> <got> <want>
	if [ "$2" = "$3" ]; then
		echo "ok: $1"
	else
		printf 'FAIL: %s\n  got:  %s\n  want: %s\n' "$1" "$(echo "$2" | paste -sd'|')" "$(echo "$3" | paste -sd'|')"
		fails=1
	fi
}

check "an update leaves the apps running and enabled" "$(run upgrade 0.9.6)" ""
check "a failed update leaves them too" "$(run failed-upgrade 0.9.6)" ""
check "removing the package stops and disables every app" "$(run remove)" "stop nos-apps.target
stop nos-app@whoami.service
disable nos-app@whoami.service
stop nos-app@broken.service
disable nos-app@broken.service"
exit "$fails"
