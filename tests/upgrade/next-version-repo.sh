#!/usr/bin/env bash
# Makes a signed APT repository, laid out like nos.nithron.com/apt, for the
# upgrade test: the nosd package from <debs dir> repacked as version
# <version>+upgradetest1 (same files) in the beta suite, and an empty stable
# suite, built by packaging/apt-repo/build-repo.sh and signed with a
# throwaway key whose public half is <repo dir>/test-key.asc. Prints the new
# version.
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

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
dpkg-deb -R "$deb" "$work/pkg"
version="$(sed -n 's/^Version: //p' "$work/pkg/DEBIAN/control")"
next="$version+upgradetest1"
sed -i "s/^Version: .*/Version: $next/" "$work/pkg/DEBIAN/control"
mkdir -p "$REPO/pool/beta" "$REPO/pool/stable"
dpkg-deb --root-owner-group -b "$work/pkg" "$REPO/pool/beta/nosd_${next}_amd64.deb" >/dev/null

export GNUPGHOME="$work/gnupg"
install -d -m 700 "$GNUPGHOME"
gpg --batch --quiet --pinentry-mode loopback --passphrase '' \
	--quick-generate-key "nOS upgrade test key" ed25519 sign never 2>/dev/null
fpr="$(gpg --list-keys --with-colons | awk -F: '/^fpr/ { print $10; exit }')"
"$ROOT/packaging/apt-repo/build-repo.sh" "$REPO" "$fpr" stable beta >&2
gpg --armor --export "$fpr" >"$REPO/test-key.asc"
echo "$next"
