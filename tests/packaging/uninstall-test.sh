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
# rewrote the host kernel's settings, udev re-triggered every device. So the
# container is NOT privileged (no host /dev, /sys or /proc/sys), has its own
# cgroup namespace, and every unit that reaches for the host is masked; the
# script checks both before it boots anything.
#
# The container is Podman's (as root): with --systemd=always it gives an
# unprivileged container its own writable cgroup, which systemd needs. In an
# unprivileged Docker container /sys/fs/cgroup is read-only and systemd
# exits at once ("Failed to allocate manager object: Read-only file system").
set -euo pipefail
if [ "${CI:-}" != true ]; then
	echo "uninstall-test: boots systemd in a container; it runs in CI only (CI=true)" >&2
	exit 2
fi
DEBS="$(cd "${1:?folder with the nOS .debs}" && pwd)"
command -v podman >/dev/null || { echo "uninstall-test: needs podman" >&2; exit 2; }
NAME=nos-uninstall-test
IMAGE=nos-uninstall-test
log() { echo "[uninstall-test] $*"; }
ctr() { sudo podman "$@"; }
running() { [ "$(ctr inspect -f '{{.State.Running}}' "$NAME" 2>/dev/null)" = true ]; }
fail() {
	log "FAIL: $*"
	if running; then
		ctr exec "$NAME" journalctl -n 40 --no-pager 2>/dev/null | tail -n 40 || true
	else
		# Stopped: why, and what systemd said on its console.
		log "the container stopped: $(ctr inspect -f 'status={{.State.Status}} exit={{.State.ExitCode}} oom={{.State.OOMKilled}} error={{.State.Error}}' "$NAME" 2>/dev/null)"
		ctr logs --tail 80 "$NAME" 2>&1 || true
		log "the host's cgroups: $(stat -fc %T /sys/fs/cgroup); $(ctr --version 2>/dev/null)"
	fi
	exit 1
}
in_box() { ctr exec "$NAME" bash -c "$1"; }
trap 'ctr rm -f "$NAME" >/dev/null 2>&1 || true' EXIT

work="$(mktemp -d)"
trap 'ctr rm -f "$NAME" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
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
# The units' sandboxing (PrivateTmp, ProtectSystem and the like) needs
# CAP_SYS_ADMIN to set up their mount namespaces, which an unprivileged
# container doesn't have ("Failed to keep CAP_SYS_ADMIN"). This test is about
# the packages' scripts; the sandboxing is proven by the ISO install test on
# a real machine. So here, and only here, nOS's units go without it.
RUN for u in nosd nos-agent; do mkdir -p /etc/systemd/system/$u.service.d \
 && printf '[Service]\nPrivateTmp=no\nPrivateDevices=no\nProtectSystem=no\nProtectHome=no\nProtectKernelTunables=no\nProtectKernelLogs=no\nProtectKernelModules=no\nProtectControlGroups=no\nRestrictNamespaces=no\nReadWritePaths=\n' \
    >/etc/systemd/system/$u.service.d/uninstall-test.conf; done
# systemd learns it is in a container from $container (Podman sets it too).
ENV container=podman
STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
DOCKERFILE
log "installing the packages"
ctr build -q -t "$IMAGE" "$work" >/dev/null || fail "the image"
# Before booting: every host-reaching unit is masked in the image.
for u in getty@tty1.service console-getty.service systemd-udevd.service systemd-sysctl.service systemd-modules-load.service systemd-logind.service; do
	st="$(ctr run --rm --entrypoint systemctl "$IMAGE" is-enabled "$u" 2>/dev/null || true)"
	[ "$st" = masked ] || fail "$u is '$st' in the image, not masked: refusing to boot it"
done
ctr rm -f "$NAME" >/dev/null 2>&1 || true
# --systemd=always: a writable cgroup of its own, tmpfs on /run, /run/lock
# and /tmp, and SIGRTMIN+3 to stop. A tty, so systemd's console (its boot
# messages) reaches the container's log. Its own user namespace: the
# container's root is an unprivileged user on the host (uid 100000 on), so
# the CAP_SYS_ADMIN systemd needs to start nOS's units covers the container's
# namespaces only, never the host's.
ctr create --name "$NAME" --systemd=always --tty --cgroupns=private \
	--uidmap 0:100000:65536 --gidmap 0:100000:65536 --cap-add SYS_ADMIN \
	"$IMAGE" >/dev/null
[ "$(ctr inspect -f '{{.HostConfig.Privileged}}' "$NAME")" = false ] || fail "the container would be privileged: refusing"
ctr inspect "$NAME" | grep -q '100000' || fail "the container has no user namespace of its own: refusing"
ctr start "$NAME" >/dev/null
[ "$(ctr exec "$NAME" sh -c 'cat /proc/1/uid_map' | awk '{print $2}')" = 100000 ] || fail "its root isn't uid 100000 on the host"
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

# What nOS put in place, and what must stay.
report() {
	in_box 'echo "units active: $(systemctl list-units --state=active --no-legend "nos*" "nithron*" | awk "{print \$1}" | tr "\n" " ")"
echo "samba: $(grep -ls "\[Family\]" /etc/samba/smb.conf.d/* 2>/dev/null | tr "\n" " ")"
echo "nfs: $(grep -ls /srv/shares/Family /etc/exports.d/* /etc/exports 2>/dev/null | tr "\n" " ")"
echo "caddy: $(head -n 1 /etc/caddy/Caddyfile 2>/dev/null)"
echo "etc/nos: $(ls /etc/nos 2>/dev/null | wc -l) files; var/lib/nos: $(ls /var/lib/nos 2>/dev/null | wc -l) entries"
echo "data: $(cat /srv/shares/Family/data.txt 2>/dev/null)"'
}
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
