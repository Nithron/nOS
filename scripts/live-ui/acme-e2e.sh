#!/usr/bin/env bash
# HTTPS with an ACME certificate end to end, against the live container
# (run.sh calls it after first-boot setup). Pebble, Let's Encrypt's test CA,
# runs in the container, and nOS's own Caddy is pointed at it instead of
# Let's Encrypt (the only change to nOS's Caddyfile). Through the API the
# HTTPS settings ask for an HTTP-01 certificate for nas.live.test. Caddy gets
# it from Pebble over HTTP-01, serves it, and the API's check reports it
# active. Back to self-signed, the domain's certificate goes (pre-v1 issue 22).
#
#   scripts/live-ui/acme-e2e.sh <nosd base URL> <container> <user> <password>
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${1:?nosd base URL, e.g. http://127.0.0.1:19000}"
NAME="${2:?container name}"
USER_NAME="${3:?user}"
USER_PASS="${4:?password}"

DOMAIN=nas.live.test
PEBBLE=/usr/local/share/pebble
ROOT_PEM=/run/pebble-root.pem

log() { echo "[acme-e2e] $*"; }
fail() {
	log "FAIL: $*"
	docker exec "$NAME" sh -c 'tail -n 25 /var/log/caddy/caddy.log 2>/dev/null | cut -c1-400; tail -n 15 /var/log/pebble.log 2>/dev/null; tail -n 15 /var/log/nosd.log | cut -c1-400' 2>/dev/null || true
	exit 1
}

# shellcheck source=session.sh
. "$ROOT/scripts/live-ui/session.sh" || fail "sign-in"

in_box() { docker exec "$NAME" sh -c "$1"; }
cleanup() {
	docker exec "$NAME" sh -c 'pkill -x pebble; systemctl stop caddy; rm -f /usr/local/share/ca-certificates/pebble-root.crt; update-ca-certificates --fresh' >/dev/null 2>&1 || true
}
trap cleanup EXIT

log "Pebble, Let's Encrypt's test CA, in the container; $DOMAIN is this machine"
in_box "grep -q ' $DOMAIN\$' /etc/hosts || echo '127.0.0.1 $DOMAIN' >>/etc/hosts"
in_box "cat >/run/pebble.json <<JSON
{\"pebble\": {\"listenAddress\": \"127.0.0.1:14000\", \"managementListenAddress\": \"127.0.0.1:15000\",
  \"certificate\": \"$PEBBLE/cert.pem\", \"privateKey\": \"$PEBBLE/key.pem\",
  \"httpPort\": 80, \"tlsPort\": 443, \"ocspResponderURL\": \"\", \"externalAccountBindingRequired\": false}}
JSON"
docker exec -d "$NAME" sh -c 'PEBBLE_VA_NOSLEEP=1 PEBBLE_WFE_NONCEREJECT=0 exec pebble -config /run/pebble.json >/var/log/pebble.log 2>&1'
for _ in $(seq 1 40); do in_box "curl -fs --cacert $PEBBLE/pebble.minica.pem https://localhost:14000/dir >/dev/null" && break; sleep 0.25; done
in_box "curl -fs --cacert $PEBBLE/pebble.minica.pem https://localhost:14000/dir >/dev/null" || fail "Pebble didn't start"

log "nOS's Caddy, its ACME directory Pebble instead of Let's Encrypt"
in_box "grep -q acme_ca /etc/caddy/Caddyfile || sed -i '0,/^}/ s|^}|  acme_ca https://localhost:14000/dir\n  acme_ca_root $PEBBLE/pebble.minica.pem\n}|' /etc/caddy/Caddyfile"
in_box 'systemctl start caddy' || fail "Caddy didn't start"
in_box 'curl -fsk -o /dev/null https://127.0.0.1/api/v1/health' || fail "Caddy's LAN site doesn't reach nosd"

log "HTTPS settings: an HTTP-01 certificate for $DOMAIN"
api POST /api/v1/net/https/configure "$(jq -nc --arg d "$DOMAIN" '{mode:"http_01", domain:$d, email:"admin@live.test"}')" >/dev/null ||
	fail "configure: $(api_status POST /api/v1/net/https/configure "$(jq -nc --arg d "$DOMAIN" '{mode:"http_01", domain:$d, email:"admin@live.test"}')"; cat "$API_BODY_FILE")"
in_box "grep -q '^$DOMAIN {' /etc/caddy/Caddyfile.d/site-public.caddy" || fail "no public site in Caddy's configuration"
in_box "curl -fsk https://localhost:15000/roots/0 >$ROOT_PEM" || fail "Pebble's root"
got=""
for _ in $(seq 1 60); do
	if in_box "curl -fs -o /dev/null --resolve $DOMAIN:443:127.0.0.1 --cacert $ROOT_PEM https://$DOMAIN/api/v1/health"; then got=1; break; fi
	sleep 1
done
[ -n "$got" ] || fail "https://$DOMAIN isn't served with Pebble's certificate after 60 s"
issuer="$(in_box "openssl s_client -connect 127.0.0.1:443 -servername $DOMAIN </dev/null 2>/dev/null | openssl x509 -noout -issuer")"
grep -qi pebble <<<"$issuer" || fail "the certificate's issuer: $issuer"
lan="$(in_box "openssl s_client -connect 127.0.0.1:443 </dev/null 2>/dev/null | openssl x509 -noout -subject")"
grep -q 'CN *= *nos-live' <<<"$lan" || fail "the LAN site (by address, no name) lost its own certificate: $lan"
log "ok: Caddy got $DOMAIN's certificate over HTTP-01 and serves it ($issuer); the LAN site keeps its own"

log "the API's check, with Pebble's root trusted as Let's Encrypt's would be"
in_box "cp $ROOT_PEM /usr/local/share/ca-certificates/pebble-root.crt && update-ca-certificates >/dev/null 2>&1"
api POST /api/v1/net/https/test >/dev/null || fail "the API's check: $(api_status POST /api/v1/net/https/test; cat "$API_BODY_FILE")"
api GET /api/v1/net/https/config | jq -e '.status == "active" and (.expiry // .Expiry) != null' >/dev/null ||
	fail "the HTTPS settings don't show the certificate: $(api GET /api/v1/net/https/config)"

log "back to self-signed: $DOMAIN's certificate goes"
api POST /api/v1/net/https/configure '{"mode":"self_signed"}' >/dev/null || fail "back to self-signed"
in_box '[ ! -e /etc/caddy/Caddyfile.d/site-public.caddy ]' || fail "the public site is still there"
in_box "curl -fs -o /dev/null --resolve $DOMAIN:443:127.0.0.1 --cacert $ROOT_PEM https://$DOMAIN/api/v1/health" 2>/dev/null &&
	fail "$DOMAIN is still served with Pebble's certificate"

# DNS-01 (F-12): bind9 serves live.test on port 53 (lego checks the record
# on the zone's name server, ns.live.test, there) and takes updates signed
# with a TSIG key; pebble resolves through it; nOS gets a certificate by RFC 2136 with
# lego and serves it. Then a renewal (asked early) replaces it.
DNSNAME=dns.live.test
log "DNS-01: bind9 for live.test, pebble resolving through it"
in_box "grep -q ' $DNSNAME\$' /etc/hosts || echo '127.0.0.1 $DNSNAME ns.live.test' >>/etc/hosts"
in_box 'mkdir -p /run/named && tsig-keygen -a hmac-sha256 nos-acme >/run/named/tsig.key' || fail "the TSIG key"
TSIG_SECRET="$(in_box "sed -n 's/.*secret \"\(.*\)\";.*/\1/p' /run/named/tsig.key")"
[ -n "$TSIG_SECRET" ] || fail "no TSIG secret: $(in_box 'cat /run/named/tsig.key')"
in_box "cat >/run/named/live.test.zone <<ZONE
\\\$TTL 60
@ IN SOA ns.live.test. admin.live.test. 1 60 60 600 60
@ IN NS ns.live.test.
ns IN A 127.0.0.1
dns IN A 127.0.0.1
ZONE
cat >/run/named/named.conf <<CONF
options { directory \"/run/named\"; listen-on port 53 { 127.0.0.1; }; listen-on-v6 { none; }; recursion no; dnssec-validation no; pid-file \"/run/named/named.pid\"; };
include \"/run/named/tsig.key\";
zone \"live.test\" { type primary; file \"/run/named/live.test.zone\"; allow-update { key \"nos-acme\"; }; };
CONF
chown -R bind:bind /run/named" || fail "bind9's configuration"
docker exec -d "$NAME" sh -c 'exec named -g -u bind -c /run/named/named.conf >/var/log/named.log 2>&1'
for _ in $(seq 1 40); do in_box "dig +short @127.0.0.1 $DNSNAME A | grep -q 127.0.0.1" && break; sleep 0.25; done
in_box "dig +short @127.0.0.1 $DNSNAME A | grep -q 127.0.0.1" || fail "bind9 doesn't answer: $(in_box 'tail -n 20 /var/log/named.log')"
in_box 'pkill -x pebble' || true
docker exec -d "$NAME" sh -c 'PEBBLE_VA_NOSLEEP=1 PEBBLE_WFE_NONCEREJECT=0 exec pebble -config /run/pebble.json -dnsserver 127.0.0.1:53 >/var/log/pebble.log 2>&1'
for _ in $(seq 1 40); do in_box "curl -fs --cacert $PEBBLE/pebble.minica.pem https://localhost:14000/dir >/dev/null" && break; sleep 0.25; done
in_box "curl -fsk https://localhost:15000/roots/0 >$ROOT_PEM" || fail "Pebble's root (again)"

log "HTTPS settings: a DNS-01 certificate for $DNSNAME through RFC 2136"
body="$(jq -nc --arg d "$DNSNAME" --arg s "$TSIG_SECRET" '{mode:"dns_01", domain:$d, email:"admin@live.test", dns_provider:"rfc2136", directory:"staging",
	dns_credentials:{RFC2136_NAMESERVER:"127.0.0.1:53", RFC2136_TSIG_KEY:"nos-acme.", RFC2136_TSIG_SECRET:$s, RFC2136_TSIG_ALGORITHM:"hmac-sha256."}}')"
code="$(api_status POST /api/v1/net/https/configure "$body")"
[ "$code" = 200 ] || fail "configure DNS-01: $code $(cat "$API_BODY_FILE")"
st=""
for _ in $(seq 1 90); do
	st="$(api GET /api/v1/net/https/config | jq -r .status)"
	[ "$st" = active ] || [ "$st" = failed ] && break
	sleep 2
done
[ "$st" = active ] || fail "the DNS-01 certificate: $(api GET /api/v1/net/https/config | jq -c .) $(in_box 'cat /run/live-units/nos-acme-*.service.log 2>/dev/null | tail -n 20')"
in_box "grep -q 'tls /var/lib/nos/acme/certificates/$DNSNAME.crt' /etc/caddy/Caddyfile.d/site-public.caddy" || fail "the public site doesn't serve lego's files"
in_box "curl -fs -o /dev/null --resolve $DNSNAME:443:127.0.0.1 --cacert $ROOT_PEM https://$DNSNAME/api/v1/health" || fail "https://$DNSNAME isn't served with the DNS-01 certificate"
[ "$(in_box 'stat -c %a /etc/nos/acme/dns.env')" = 600 ] || fail "dns.env isn't root-only"
in_box "! grep -rqF '$TSIG_SECRET' /var/lib/nos/ /etc/nos/net* 2>/dev/null" || fail "the TSIG secret is kept outside dns.env"
api GET /api/v1/net/https/config | grep -qF "$TSIG_SECRET" && fail "the API answers the TSIG secret"
log "ok: lego got $DNSNAME's certificate by DNS-01, Caddy serves it, the key stays root-only"

log "DNS-01: a renewal asked early replaces the certificate"
before="$(in_box "openssl x509 -noout -fingerprint -sha256 -in /var/lib/nos/acme/certificates/$DNSNAME.crt")"
in_box 'set -a; . /etc/nos/acme/settings.env; set +a; ACME_DAYS=3650 systemd-run --wait --unit=nos-acme-renew-test --property=EnvironmentFile=/etc/nos/acme/dns.env /usr/lib/nos/acme-renew.sh' ||
	fail "the renewal: $(in_box 'cat /run/live-units/nos-acme-renew-test.service.log | tail -n 20')"
after="$(in_box "openssl x509 -noout -fingerprint -sha256 -in /var/lib/nos/acme/certificates/$DNSNAME.crt")"
[ "$before" != "$after" ] || fail "the renewal didn't replace the certificate"
served="$(in_box "openssl s_client -connect 127.0.0.1:443 -servername $DNSNAME </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256")"
[ "$served" = "$after" ] || fail "Caddy serves the old certificate after the renewal: $served"
in_box 'grep -q "\"ok\":true" /var/lib/nos/acme/renewal.json' || fail "the renewal's result isn't recorded: $(in_box 'cat /var/lib/nos/acme/renewal.json')"
api GET /api/v1/net/https/config | jq -e '.status == "active" and (.renewal_error // "") == "" and .last_renewal != null' >/dev/null ||
	fail "the HTTPS settings after the renewal: $(api GET /api/v1/net/https/config | jq -c .)"
log "ok: renewed and served"

api POST /api/v1/net/https/configure '{"mode":"self_signed"}' >/dev/null || fail "back to self-signed after DNS-01"
in_box 'pkill -x named' || true
log "ok"
