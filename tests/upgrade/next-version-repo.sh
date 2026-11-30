#!/usr/bin/env bash
# Makes a signed APT repository, laid out like nos.nithron.com/apt, for the
# upgrade test: the nosd, nos-apps-runtime and nos-agent packages from <debs dir>
# repacked as version <version>+upgradetest1 (same files) in the beta suite,
# and an empty stable
# suite, built by packaging/apt-repo/build-repo.sh and signed with a
# throwaway key whose public half is <repo dir>/test-key.asc. Prints nosd's
# new version.
#
#   tests/upgrade/next-version-repo.sh <debs dir> <repo dir>
#
# Needs dpkg-deb, apt-ftparchive (apt-utils) and gpg.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
DEBS="${1:?folder with the nosd .deb}"
REPO="${2:?output folder}"
deb="$(find "$DEBS" -name 'nosd_*_amd64.deb' | head -n 1)"
[ -n "$deb" ] || { echo "no nosd_*_amd64.deb in $DEBS" >&2; exit 1; }
apps="$(find "$DEBS" -name 'nos-apps-runtime_*.deb' | head -n 1)"
[ -n "$apps" ] || { echo "no nos-apps-runtime .deb in $DEBS" >&2; exit 1; }
agent="$(find "$DEBS" -name 'nos-agent_*_amd64.deb' | head -n 1)"
[ -n "$agent" ] || { echo "no nos-agent_*_amd64.deb in $DEBS" >&2; exit 1; }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$REPO/pool/beta" "$REPO/pool/stable"
# repack <deb>: the same files as version <version>+upgradetest1 in beta;
# prints the new version.
repack() {
	local pkg="$work/pkg-$(basename "$1")" version next name arch
	dpkg-deb -R "$1" "$pkg"
	version="$(sed -n 's/^Version: //p' "$pkg/DEBIAN/control")"
	name="$(sed -n 's/^Package: //p' "$pkg/DEBIAN/control")"
	arch="$(sed -n 's/^Architecture: //p' "$pkg/DEBIAN/control")"
	next="$version+upgradetest1"
	sed -i "s/^Version: .*/Version: $next/" "$pkg/DEBIAN/control"
	dpkg-deb --root-owner-group -b "$pkg" "$REPO/pool/beta/${name}_${next}_${arch}.deb" >/dev/null
	echo "$next"
}
# nosd, and nos-apps-runtime so that the update runs its maintainer
# scripts with apps installed (they used to stop and disable every app).
next="$(repack "$deb")"
repack "$apps" >/dev/null
# nos-agent runs the update itself: it is upgraded and rolled back too
# (pre-v1 #50).
repack "$agent" >/dev/null

export GNUPGHOME="$work/gnupg"
install -d -m 700 "$GNUPGHOME"
gpg --batch --quiet --pinentry-mode loopback --passphrase '' \
	--quick-generate-key "nOS upgrade test key" ed25519 sign never 2>/dev/null
fpr="$(gpg --list-keys --with-colons | awk -F: '/^fpr/ { print $10; exit }')"
"$ROOT/packaging/apt-repo/build-repo.sh" "$REPO" "$fpr" stable beta >&2
gpg --armor --export "$fpr" >"$REPO/test-key.asc"
echo "$next"
