#!/bin/sh
# Renews the DNS-01 certificate (pre-v1 F-12) when fewer than 30 days are
# left, then gives the files to Caddy's group and reloads Caddy if the
# certificate changed; the result goes to renewal.json.
# nos-acme-renew.service loads the settings and the
# provider's credentials (systemd's EnvironmentFile, never a shell).
set -eu
path=/var/lib/nos/acme
crt="$path/certificates/$ACME_DOMAIN.crt"
key="$path/certificates/$ACME_DOMAIN.key"
before=$(sha256sum "$crt" 2>/dev/null || true)
set -- --accept-tos --email "$ACME_EMAIL" --dns "$ACME_PROVIDER" --domains "$ACME_DOMAIN" --path "$path" --server "$ACME_SERVER"
if [ -n "${ACME_RESOLVER:-}" ]; then
	set -- "$@" --dns.resolvers "$ACME_RESOLVER"
fi
# The result is kept for the HTTPS settings (F-12): a renewal that fails is
# what to see a month before the site's certificate ends.
result="$path/renewal.json"
now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
if ! out=$(lego "$@" renew --days "${ACME_DAYS:-30}" 2>&1); then
	why=$(printf '%s\n' "$out" | grep -v '^\s*$' | tail -n 1 | tr -d '"\\\000-\037' | cut -c1-400)
	printf '{"at":"%s","ok":false,"error":"%s"}\n' "$now" "$why" >"$result"
	printf '%s\n' "$out" >&2
	exit 1
fi
printf '{"at":"%s","ok":true}\n' "$now" >"$result"
chgrp caddy "$path" "$path/certificates" "$crt" "$key"
chmod 0750 "$path" "$path/certificates"
chmod 0640 "$crt" "$key"
after=$(sha256sum "$crt")
if [ "$before" != "$after" ]; then
	systemctl reload caddy
fi
