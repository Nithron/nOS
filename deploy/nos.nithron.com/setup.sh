#!/usr/bin/env bash
# One-time setup (safe to re-run) of nos.nithron.com on the shared Nithron
# VPS, as root:
#
#   ssh root@<vps> 'bash -s' -- "<CI public key>" < deploy/nos.nithron.com/setup.sh
#   scp deploy/nos.nithron.com/nos.caddy root@<vps>:/etc/caddy/sites.d/nos.caddy.new
#   (then re-run the first line: it validates and moves nos.caddy.new into place)
#
# It adds the nos-deploy user, whose SSH key can only run rsync inside
# /var/www/nos.nithron.com (rrsync), that folder, and the Caddy site. It
# touches nothing else on the server: no packages, no firewall rules, no other
# site or service; Caddy is reloaded only after its configuration validates.
set -euo pipefail

CI_KEY="${1:?public half of the CI deploy key: ssh-ed25519 AAAA... comment}"
ROOT_DIR=/var/www/nos.nithron.com
SITE=/etc/caddy/sites.d/nos.caddy

log() { echo "[nos-setup] $*"; }
[ "$(id -u)" = 0 ] || { echo "run as root" >&2; exit 1; }
case "$CI_KEY" in ssh-ed25519\ *) ;; *) echo "not an ssh-ed25519 public key" >&2; exit 1 ;; esac
command -v rrsync >/dev/null || { echo "rrsync is missing (part of rsync >= 3.2.4)" >&2; exit 1; }

# 1. The deploy user: no password, a shell only so rrsync can run.
if ! id nos-deploy >/dev/null 2>&1; then
	useradd --system --create-home --home-dir /home/nos-deploy --shell /bin/sh nos-deploy
	log "user nos-deploy added"
fi
install -d -o nos-deploy -g nos-deploy -m 700 /home/nos-deploy/.ssh
printf 'restrict,command="rrsync %s" %s\n' "$ROOT_DIR" "$CI_KEY" >/home/nos-deploy/.ssh/authorized_keys
chown nos-deploy:nos-deploy /home/nos-deploy/.ssh/authorized_keys
chmod 600 /home/nos-deploy/.ssh/authorized_keys
log "nos-deploy may only rsync inside $ROOT_DIR"

# 2. The files Caddy serves.
install -d -o nos-deploy -g nos-deploy -m 755 "$ROOT_DIR" "$ROOT_DIR/apt" "$ROOT_DIR/docs"

# 3. The Caddy site, if a new one was copied next to it.
if [ -f "$SITE.new" ]; then
	[ -f "$SITE" ] && cp -p "$SITE" "$SITE.old"
	mv "$SITE.new" "$SITE"
	chmod 644 "$SITE"
	if caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null 2>&1; then
		systemctl reload caddy
		rm -f "$SITE.old"
		log "Caddy serves nos.nithron.com"
	else
		caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile || true
		if [ -f "$SITE.old" ]; then mv "$SITE.old" "$SITE"; else rm -f "$SITE"; fi
		log "the new site did not validate; Caddy was left as it was"
		exit 1
	fi
fi
log "done"
