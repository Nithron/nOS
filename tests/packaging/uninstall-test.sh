#!/usr/bin/env bash
# Install, use, remove and purge the nOS packages on Debian with systemd
# (pre-v1 #22, decision D-13): a share is made through the API, so nos-agent
# writes Samba's and NFS's configuration. Removing nOS must stop serving it
# (no nOS service running, no share exported) and keep the settings and the
# data; purging must take nOS's settings and state too, and still never the
# data in /srv.
#
#   tests/packaging/uninstall-test.sh <folder with the .debs>
#
# It boots systemd in a container, so it runs in CI only (CI=true). A
# privileged container with systemd booted on a desktop took over the host:
# getty opened the host's /dev/tty1 and hung up the user's session, sysctl
# rewrote the host kernel's settings, udev re-triggered every device.
#
# So the container is systemd-nspawn's, made to boot systemd. It gets its
# own user namespace (its root is not the host's), its own /dev, a private
# network and no host paths, and every unit that reaches for the host is
# masked. The script checks the masks before it boots and the user
# namespace after. (Docker's unprivileged containers give systemd a
# read-only cgroup tree; Podman's couldn't start nOS's sandboxed units.)
set -euo pipefail
if [ "${CI:-}" != true ]; then
	echo "uninstall-test: boots systemd in a container; it runs in CI only (CI=true)" >&2
	exit 2
fi
DEBS="$(cd "${1:?folder with the nOS .debs}" && pwd)"
for tool in podman systemd-nspawn machinectl nsenter; do
	command -v "$tool" >/dev/null || { echo "uninstall-test: needs $tool" >&2; exit 2; }
done
NAME=nos-uninstall-test
IMAGE=nos-uninstall-test
log() { echo "[uninstall-test] $*"; }
ctr() { sudo podman "$@"; }
running() { sudo machinectl show "$NAME" >/dev/null 2>&1; }
leader() { sudo machinectl show "$NAME" -p Leader --value 2>/dev/null; }
# A command in the container: all its namespaces, its user namespace too.
in_box() { sudo nsenter --target "$(leader)" --all -- /bin/bash -c "$1"; }
fail() {
	log "FAIL: $*"
	if running; then
		in_box 'journalctl -n 40 --no-pager' 2>/dev/null | tail -n 40 || true
	else
		log "the container stopped; its console:"
		tail -n 60 "$work/nspawn.log" 2>/dev/null | tr -cd '\11\12\15\40-\176' || true
	fi
	exit 1
}

work="$(mktemp -d)"
ROOTFS="$work/rootfs"
nspawn_pid=""
cleanup() {
	if running; then sudo machinectl terminate "$NAME" >/dev/null 2>&1 || true; fi
	[ -n "$nspawn_pid" ] && sudo kill "$nspawn_pid" 2>/dev/null || true
	for _ in $(seq 1 20); do running || break; sleep 0.5; done
	sudo rm -rf "${work:?}"
}
trap cleanup EXIT
mkdir -p "$work/debs"
cp "$DEBS"/*.deb "$work/debs/"
cat >"$work/Dockerfile" <<'DOCKERFILE'
FROM debian:trixie
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends systemd systemd-sysv dbus curl jq ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY debs /debs
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends /debs/*.deb && rm -rf /var/lib/apt/lists/*
# Nothing that reaches for the host: consoles, udev, kernel settings,
# modules, logins, the clock, the NFS kernel server.
RUN systemctl mask getty.target getty@.service serial-getty@.service console-getty.service autovt@.service \
      systemd-udevd.service systemd-udevd-control.socket systemd-udevd-kernel.socket systemd-udev-trigger.service \
      systemd-udev-settle.service systemd-sysctl.service systemd-modules-load.service systemd-binfmt.service \
      proc-sys-fs-binfmt_misc.automount systemd-logind.service systemd-timesyncd.service \
      nfs-server.service nfs-kernel-server.service docker.service docker.socket
# Debian's container images forbid service actions while an image is built
# (policy-rc.d answers 101), which also skips the packages' own stops on
# remove. A real system has no such file, so the booted one doesn't either.
RUN rm -f /usr/sbin/policy-rc.d
DOCKERFILE
log "installing the packages"
ctr build -q -t "$IMAGE" "$work" >/dev/null || fail "the image"
# Before booting: every host-reaching unit is masked in the image.
for u in getty@tty1.service console-getty.service systemd-udevd.service systemd-sysctl.service systemd-modules-load.service systemd-logind.service; do
	st="$(ctr run --rm --entrypoint systemctl "$IMAGE" is-enabled "$u" 2>/dev/null || true)"
	[ "$st" = masked ] || fail "$u is '$st' in the image, not masked: refusing to boot it"
done
# The image as a directory for nspawn.
cid="$(ctr create "$IMAGE")"
sudo mkdir -p "$ROOTFS"
ctr export "$cid" | sudo tar -x -C "$ROOTFS"
ctr rm "$cid" >/dev/null
# --private-users=pick: a user namespace of its own (the tree is chowned to
# it); --private-network: only its own loopback; no --bind: no host paths.
# The console is copied to a log, read-only.
sudo systemd-nspawn --quiet --boot --directory "$ROOTFS" --machine "$NAME" \
	--private-users=pick --private-users-ownership=chown --private-network \
	--console=read-only >"$work/nspawn.log" 2>&1 &
nspawn_pid=$!
for _ in $(seq 1 60); do [ -n "$(leader)" ] && break; sleep 1; done
running || fail "the container didn't start"
[ "$(in_box 'cat /proc/1/uid_map' | awk '{print $2}')" != 0 ] || fail "its root is the host's root: refusing"
for _ in $(seq 1 90); do
	running || fail "the container stopped while booting"
	in_box 'systemctl is-active --quiet nosd' && break
	sleep 2
done
in_box 'systemctl is-active --quiet nosd && systemctl is-active --quiet nos-agent' || fail "nosd and nos-agent aren't running"

api=http://127.0.0.1:9000/api/v1
code=""
for _ in $(seq 1 30); do
	code="$(in_box "journalctl -u nosd --no-pager -o cat | grep -o 'setup code: [0-9]*' | tail -1 | grep -o '[0-9]*\$'" || true)"
	[ -n "$code" ] && break
	sleep 2
done
[ -n "$code" ] || fail "no setup code in nosd's log"
token="$(in_box "curl -fsS -H 'Content-Type: application/json' -d '{\"otp\":\"$code\"}' $api/setup/otp/verify" | jq -r .token)"
in_box "curl -fsS -H 'Content-Type: application/json' -H 'Authorization: Bearer $token' -d '{\"token\":\"$token\",\"username\":\"admin\",\"password\":\"Admin-Pass-1!\"}' $api/setup/first-admin >/dev/null && curl -fsS -H 'Content-Type: application/json' -H 'Authorization: Bearer $token' -d '{\"token\":\"$token\"}' $api/setup/complete >/dev/null" || fail "first-boot setup"
in_box "curl -fsS -c /tmp/c -H 'Content-Type: application/json' -d '{\"username\":\"admin\",\"password\":\"Admin-Pass-1!\"}' $api/auth/login >/dev/null" || fail "sign-in"
csrf="$(in_box "awk '\$6==\"nos_csrf\"{print \$7}' /tmp/c")"
in_box "curl -fsS -b /tmp/c -H 'X-CSRF-Token: $csrf' -H 'Content-Type: application/json' -d '{\"name\":\"Family\",\"owners\":[\"user:admin\"],\"smb\":{\"enabled\":true},\"nfs\":{\"enabled\":true,\"networks\":[\"10.0.0.0/8\"]}}' $api/shares >/dev/null" || fail "the share"
sleep 3
in_box 'echo kept > /srv/shares/Family/data.txt' || fail "a file in the share"
in_box 'grep -q "\[Family\]" /etc/samba/smb.conf.d/*.conf' || fail "Samba isn't sharing it: $(in_box 'ls /etc/samba/smb.conf.d; cat /etc/samba/smb.conf.d/* 2>/dev/null | head')"
in_box 'grep -q "/srv/shares/Family" /etc/exports.d/*.exports' || fail "NFS isn't exporting it"
in_box 'head -n 1 /etc/caddy/Caddyfile | grep -q "^# Managed by nOS"' || fail "Caddy isn't serving nOS's site: $(in_box 'head -n 3 /etc/caddy/Caddyfile')"
log "ok: installed; the share is served over SMB and NFS, and Caddy serves nOS's site"
# Caddy's systemd settings are the nos package's alone (pre-v1 #61: nos-web
# shipped one naming the removed nos-tls-gen unit and wrote another), and
# /etc/nos keeps nosd's mode at boot.
in_box '! systemctl cat caddy 2>/dev/null | grep -q nos-tls-gen && [ ! -e /etc/systemd/system/caddy.service.d/override.conf ] && [ ! -e /etc/systemd/system/caddy.service.d/caddy.override.conf ]' ||
	fail "Caddy has drop-ins nos-web shouldn't make: $(in_box 'ls -la /etc/systemd/system/caddy.service.d/ 2>&1; systemctl cat caddy 2>&1 | grep -n "nos-tls-gen\|^# /"')"
mode="$(in_box 'stat -c %a /etc/nos')"
[ "$mode" = 770 ] || fail "/etc/nos is $mode, want 770 (nosd's tmpfiles)"
log "ok: Caddy's settings are the nos package's only; /etc/nos is 0770"

# What nOS put in place, and what must stay.
report() {
	in_box 'echo "units active: $(systemctl list-units --state=active --no-legend --plain "nos*" "nithron*" | awk "{print \$1}" | tr "\n" " ")"
echo "samba: $(grep -ls "\[Family\]" /etc/samba/smb.conf.d/* 2>/dev/null | tr "\n" " ")"
echo "nfs: $(grep -ls /srv/shares/Family /etc/exports.d/* /etc/exports 2>/dev/null | tr "\n" " ")"
echo "caddy: $(head -n 1 /etc/caddy/Caddyfile 2>/dev/null)"
echo "etc/nos: $(ls /etc/nos 2>/dev/null | wc -l) files; var/lib/nos: $(ls /var/lib/nos 2>/dev/null | wc -l) entries"
echo "data: $(cat /srv/shares/Family/data.txt 2>/dev/null)"'
}
# The report must see what's there before it can see what's gone.
INSTALLED="$(report)"
grep -qE '^units active: .*nosd\.service' <<<"$INSTALLED" || fail "the report doesn't see nosd running: $INSTALLED"
pkgs="$(in_box "dpkg-query -W -f '\${Package}\n' 'nos*' nithronos 2>/dev/null | tr '\n' ' '")"
log "removing: $pkgs"
in_box "DEBIAN_FRONTEND=noninteractive apt-get remove -y $pkgs >/tmp/remove.log 2>&1" || fail "apt-get remove: $(in_box 'tail -n 20 /tmp/remove.log')"
report
REMOVED="$(report)"
log "purging"
in_box "DEBIAN_FRONTEND=noninteractive apt-get purge -y $pkgs >/tmp/purge.log 2>&1" || fail "apt-get purge: $(in_box 'tail -n 20 /tmp/purge.log')"
report
PURGED="$(report)"

check() { # what, text, pattern, want (match|nomatch)
	if grep -qE "$3" <<<"$2"; then [ "$4" = match ] || fail "$1: $(grep -E "$3" <<<"$2")"; else [ "$4" = nomatch ] || fail "$1: missing ($3)"; fi
}
check "after remove, a nOS unit still runs" "$REMOVED" '^units active: .*nos' nomatch
check "after remove, Samba still shares it" "$REMOVED" '^samba: .+' nomatch
check "after remove, NFS still exports it" "$REMOVED" '^nfs: .+' nomatch
check "after remove, Caddy still serves nOS's site" "$REMOVED" '^caddy: # Managed by nOS' nomatch
check "after remove, the settings are gone" "$REMOVED" '^etc/nos: [1-9]' match
check "after remove, the data is gone" "$REMOVED" '^data: kept' match
check "after purge, the settings are left" "$PURGED" '^etc/nos: 0 files' match
check "after purge, nOS's state is left" "$PURGED" 'var/lib/nos: 0 entries' match
check "after purge, the data is gone" "$PURGED" '^data: kept' match
log "PASS: removing stops serving and keeps settings and data; purging takes nOS's settings and state, never the data"
