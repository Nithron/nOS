#!/bin/sh
# Renews the DNS-01 certificate (pre-v1 F-12) when fewer than 30 days are
# left, then gives the files to Caddy's group and reloads Caddy if the
# certificate changed. nos-acme-renew.service loads the settings and the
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
lego "$@" renew --days "${ACME_DAYS:-30}"
chgrp caddy "$crt" "$key"
chmod 0640 "$crt" "$key"
after=$(sha256sum "$crt")
if [ "$before" != "$after" ]; then
	systemctl reload caddy
fi
