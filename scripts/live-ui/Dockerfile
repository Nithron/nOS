# A throwaway nOS for the live UI pass: the real nosd and nos-agent with the
# system tools they drive (Samba, NFS, ACLs, Btrfs, SMART, nftables) and a
# Docker engine of its own for apps. There is no systemd: the systemctl here
# runs the nos-app@ units only, so other service reloads only warn. Built by
# scripts/live-ui/run.sh.
FROM debian:trixie

RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      samba smbclient acl nfs-kernel-server btrfs-progs smartmontools lego bind9 bind9-utils bind9-dnsutils nftables \
      iproute2 procps util-linux passwd ca-certificates curl tar gzip \
      openssh-server openssh-client rclone \
 && rm -rf /var/lib/apt/lists/*

# Docker and Compose v2 from Debian (docker.io, docker-compose), as on nOS,
# with the other tools nos-apps-runtime depends on.
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      docker.io docker-cli docker-compose iptables rsync jq wireguard-tools caddy openssl \
 && rm -rf /var/lib/apt/lists/*

RUN useradd --system --home-dir /var/lib/nos --shell /usr/sbin/nologin nos \
 && mkdir -p /etc/nos /var/lib/nos /srv/shares /srv/apps /etc/samba/smb.conf.d /etc/exports.d \
 && chown -R nos:nos /etc/nos /var/lib/nos \
 && printf '\ninclude = /etc/samba/smb.conf.d/nos-shares.conf\n' >> /etc/samba/smb.conf \
 && touch /etc/samba/smb.conf.d/nos-shares.conf

COPY nosd /usr/bin/nosd
COPY nos-agent /usr/sbin/nos-agent
COPY apps /usr/share/nos/apps
COPY nos-app-helper.sh nos-app-snapshot.sh /usr/lib/nos/apps/
COPY systemctl systemd-run /usr/local/bin/
# A mail server and webhook receiver for the alerts pass (sink/main.go).
COPY live-sink /usr/local/bin/live-sink
# Caddy as nOS runs it, for the ACME pass: nOS's Caddyfile, and a local
# certificate for the LAN site (gen-local-cert.sh's job on a real install).
COPY Caddyfile /etc/caddy/Caddyfile
RUN mkdir -p /etc/caddy/Caddyfile.d /etc/ssl/nos /var/log/caddy /var/lib/caddy /usr/share/nos/web \
 && openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 30 -subj /CN=nos-live \
      -keyout /etc/ssl/nos/key.pem -out /etc/ssl/nos/cert.pem 2>/dev/null \
 && { [ -e /usr/share/nos/web/index.html ] || echo '<!doctype html><title>nOS</title>' >/usr/share/nos/web/index.html; }
# Pebble, Let's Encrypt's test CA, and the certificate it serves its API
# with, for the ACME pass (run.sh builds it).
COPY acme-renew.sh /usr/lib/nos/acme-renew.sh
COPY pebble /usr/local/bin/pebble
COPY pebble-certs /usr/local/share/pebble
RUN chmod 0755 /usr/lib/nos/apps/*.sh /usr/local/bin/systemctl /usr/local/bin/systemd-run
COPY entrypoint.sh /entrypoint.sh

EXPOSE 9000
ENTRYPOINT ["/bin/sh", "/entrypoint.sh"]
