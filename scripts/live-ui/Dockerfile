# A throwaway nOS for the live UI pass: the real nosd and nos-agent with the
# system tools they drive (Samba, NFS, ACLs, Btrfs, SMART, nftables) and a
# Docker engine of its own for apps. There is no systemd: the systemctl here
# runs the nos-app@ units only, so other service reloads only warn. Built by
# scripts/live-ui/run.sh.
FROM debian:trixie

RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      samba smbclient acl nfs-kernel-server btrfs-progs smartmontools nftables \
      iproute2 procps util-linux passwd ca-certificates curl tar gzip \
      openssh-server openssh-client \
 && rm -rf /var/lib/apt/lists/*

# Docker and Compose v2 from Debian (docker.io, docker-compose), as on nOS,
# with the other tools nos-apps-runtime depends on.
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      docker.io docker-cli docker-compose iptables rsync jq wireguard-tools \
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
RUN chmod 0755 /usr/lib/nos/apps/*.sh /usr/local/bin/systemctl /usr/local/bin/systemd-run
COPY entrypoint.sh /entrypoint.sh

EXPOSE 9000
ENTRYPOINT ["/bin/sh", "/entrypoint.sh"]
