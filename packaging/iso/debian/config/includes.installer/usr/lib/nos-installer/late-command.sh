#!/bin/sh
# nOS installer: final steps on the installed system (/target).
#
# Run by the preseed's late_command inside the Debian installer (busybox sh),
# after live-installer has copied the live system to the disk. Any failure
# makes the installer show an error instead of finishing with a broken system.
set -eu

log() { echo "nos-late: $*"; logger -t nos-late "$*" 2>/dev/null || true; }
fail() { log "ERROR: $*"; exit 1; }

T=/target

# 1. The nOS services must be on the disk. If the live image was built
#    without them, stop here rather than produce a system with no web UI.
for f in /usr/bin/nosd /usr/sbin/nos-agent /usr/share/nos/web/index.html; do
	[ -e "$T$f" ] || fail "$f is missing from the installed system; the ISO was built without the nOS packages"
done
log "nOS packages present"

# 2. APT sources for updates, including Debian security updates. contrib is
#    needed for ZFS. Docker's repository list, if the live system has one, is
#    kept as is in sources.list.d.
cat > "$T/etc/apt/sources.list" <<'EOF'
deb http://deb.debian.org/debian trixie main contrib non-free-firmware
deb http://deb.debian.org/debian trixie-updates main contrib non-free-firmware
deb http://security.debian.org/debian-security trixie-security main contrib non-free-firmware
EOF
# nOS's own repository: updates to nOS come from here. The suite is the
# update channel (stable; the Updates page switches it to beta and back).
[ -e "$T/usr/share/keyrings/nos-archive-keyring.asc" ] ||
	fail "the nOS archive key is missing from the installed system"
cat > "$T/etc/apt/sources.list.d/nos.sources" <<'EOF'
Types: deb
URIs: https://nos.nithron.com/apt
Suites: stable
Components: main
Signed-By: /usr/share/keyrings/nos-archive-keyring.asc
EOF
log "APT sources written"

# 2b. Btrfs compression. The installer's Btrfs "compress" option is only an
#     on/off switch (it means zlib), so set the algorithm the layout intends.
if grep -q '[[:space:]]btrfs[[:space:]]' "$T/etc/fstab"; then
	awk 'BEGIN { OFS = "\t" }
	     $3 == "btrfs" && $4 !~ /compress=zstd/ {
	         if ($4 ~ /compress(=[^,]*)?/) sub(/compress(=[^,]*)?/, "compress=zstd:3", $4)
	         else $4 = $4 ",compress=zstd:3"
	     }
	     { print }' "$T/etc/fstab" > "$T/etc/fstab.nos" &&
		mv "$T/etc/fstab.nos" "$T/etc/fstab"
	log "Btrfs mounts use compress=zstd:3"
fi

# 2c. The network runs on systemd-networkd (pre-v1 D-16), which nOS's
#     settings change one interface at a time and can revert. The installer
#     set the interface up for ifupdown in /etc/network/interfaces: the same
#     settings go into the interface's networkd file, and ifupdown keeps only
#     the loopback. DNS goes through systemd-resolved.
nd="$T/etc/systemd/network"
mkdir -p "$nd" "$T/etc/network"
ifaces="$T/etc/network/interfaces"
wrote=""
if [ -f "$ifaces" ]; then
	# One "name method address netmask gateway dns" line per interface
	# stanza (busybox awk). A netmask in dotted form becomes a prefix.
	awk '
	function prefix(m,   n, i, o, b) {
		if (m ~ /^[0-9]+$/) return m
		n = split(m, o, "."); b = 0
		for (i = 1; i <= n; i++) {
			while (o[i] > 0) { b += o[i] % 2; o[i] = int(o[i] / 2) }
		}
		return b
	}
	function flush() {
		if (name != "" && name != "lo") {
			a = addr
			if (a != "" && a !~ /\//) a = a "/" prefix(mask == "" ? "24" : mask)
			print name, method, (a == "" ? "-" : a), (gw == "" ? "-" : gw), (dns == "" ? "-" : dns)
		}
		name = ""; method = ""; addr = ""; mask = ""; gw = ""; dns = ""
	}
	$1 == "iface" { flush(); name = $2; method = $4; next }
	$1 == "address" { addr = $2 }
	$1 == "netmask" { mask = $2 }
	$1 == "gateway" { gw = $2 }
	$1 == "dns-nameservers" { for (i = 2; i <= NF; i++) dns = dns (dns == "" ? "" : ",") $i }
	END { flush() }' "$ifaces" > /tmp/nos-ifaces || fail "cannot read $ifaces"
	while read -r name method addr gw dns; do
		case "$name" in *[!A-Za-z0-9_.-]*|"") continue ;; esac
		f="$nd/10-$name.network"
		printf '[Match]\nName=%s\n\n[Network]\n' "$name" > "$f"
		if [ "$method" = static ] && [ "$addr" != "-" ]; then
			echo "Address=$addr" >> "$f"
			[ "$gw" = "-" ] || echo "Gateway=$gw" >> "$f"
			[ "$dns" = "-" ] || echo "$dns" | tr ',' '\n' | sed 's/^/DNS=/' >> "$f"
		else
			echo "DHCP=yes" >> "$f"
		fi
		log "network: $name ($method) moved to $f"
		wrote="$wrote $name"
	done < /tmp/nos-ifaces
fi
if [ -z "$wrote" ]; then
	# The installer configured no interface (no DHCP answer): every wired
	# interface asks for an address. The settings page writes the
	# interface's own file (10-*), which comes first.
	printf '[Match]\nName=en* eth*\n\n[Network]\nDHCP=yes\n' > "$nd/90-nos-dhcp.network"
	log "network: no interface from the installer; wired interfaces use DHCP"
fi
printf '# The network is set up by systemd-networkd: /etc/systemd/network.\nauto lo\niface lo inet loopback\n' > "$ifaces"
ln -sf ../run/systemd/resolve/stub-resolv.conf "$T/etc/resolv.conf"
for unit in systemd-networkd.service systemd-resolved.service; do
	in-target systemctl enable "$unit" || fail "cannot enable $unit"
done
log "network: systemd-networkd and systemd-resolved enabled"

# 3. Services that must start on first boot. nosd shows the first-boot setup
#    code on the console; nos-issue-reload.path refreshes the login prompts.
for unit in nosd.service nos-agent.service nos-firewall.service nos-certgen.service caddy.service; do
	in-target systemctl enable "$unit" || fail "cannot enable $unit"
done
# (the nosd package also enables nos-issue-reload.path itself)
for unit in nos-issue-reload.path docker.service ssh.service; do
	in-target systemctl enable "$unit" 2>/dev/null || log "optional unit $unit not enabled"
done

# 4. The console administrator may use sudo (and docker when present).
user="$(debconf-get passwd/username 2>/dev/null || true)"
if [ -n "$user" ]; then
	in-target usermod -aG sudo "$user" || log "cannot add $user to sudo"
	if in-target getent group docker >/dev/null 2>&1; then
		in-target usermod -aG docker "$user" || log "cannot add $user to docker"
	fi
fi

# 5. Boot menu name.
mkdir -p "$T/etc/default/grub.d"
echo 'GRUB_DISTRIBUTOR="nOS"' > "$T/etc/default/grub.d/nos.cfg"
in-target update-grub || log "update-grub failed; the boot menu keeps the Debian name"

log "done"
