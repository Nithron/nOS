#!/usr/bin/env bash
# Writes and signs the indexes of nOS's APT repository from its packages.
#
#   packaging/apt-repo/build-repo.sh <repo dir> <key> <suite>...
#
# <repo dir> holds pool/<suite>/*.deb, one folder per suite (stable, beta).
# For each suite this writes dists/<suite>/main/binary-amd64/Packages(.gz),
# copies of them under by-hash/SHA256/ (so a client that read the old
# InRelease still finds the Packages it names while a publish is under way),
# and Release, InRelease and Release.gpg signed with <key> (a key id or
# fingerprint in gpg's keyring; set GNUPGHOME to choose the keyring).
#
# A client's source (deb822):
#   Types: deb
#   URIs: https://nos.nithron.com/apt
#   Suites: stable
#   Components: main
#   Signed-By: /usr/share/keyrings/nos-archive-keyring.asc
#
# Needs apt-ftparchive (apt-utils), gpg and gzip.
set -euo pipefail

REPO="${1:?repository folder}"
KEY="${2:?signing key id}"
shift 2
[ "$#" -gt 0 ] || { echo "name at least one suite" >&2; exit 2; }
KEEP_BY_HASH="${KEEP_BY_HASH:-3}" # index versions kept under by-hash/

cd "$REPO"
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
for suite in "$@"; do
	case "$suite" in stable | beta) ;; *) echo "unknown suite: $suite" >&2; exit 2 ;; esac
	mkdir -p "pool/$suite"
	bin="dists/$suite/main/binary-amd64"
	mkdir -p "$bin/by-hash/SHA256"

	# Filename: fields are relative to the repository root (the source's URI).
	apt-ftparchive packages "pool/$suite" >"$bin/Packages"
	gzip -9nc "$bin/Packages" >"$bin/Packages.gz"
	for f in "$bin/Packages" "$bin/Packages.gz"; do
		cp -p "$f" "$bin/by-hash/SHA256/$(sha256sum "$f" | cut -d' ' -f1)"
	done
	# Keep the newest few, the ones clients may still ask for.
	ls -1t "$bin/by-hash/SHA256" | tail -n +"$((KEEP_BY_HASH * 2 + 1))" |
		while read -r old; do rm -f "$bin/by-hash/SHA256/$old"; done

	rm -f "dists/$suite/Release" "dists/$suite/InRelease" "dists/$suite/Release.gpg"
	apt-ftparchive \
		-o APT::FTPArchive::Release::Origin=nOS \
		-o APT::FTPArchive::Release::Label=nOS \
		-o APT::FTPArchive::Release::Suite="$suite" \
		-o APT::FTPArchive::Release::Codename="$suite" \
		-o APT::FTPArchive::Release::Architectures=amd64 \
		-o APT::FTPArchive::Release::Components=main \
		-o APT::FTPArchive::Release::Acquire-By-Hash=yes \
		-o APT::FTPArchive::Release::Description="nOS packages, $suite channel" \
		release "dists/$suite" >"$tmp"
	mv "$tmp" "dists/$suite/Release"
	chmod 644 "dists/$suite/Release"

	gpg --batch --yes --local-user "$KEY" --digest-algo SHA512 \
		--clearsign -o "dists/$suite/InRelease" "dists/$suite/Release"
	gpg --batch --yes --local-user "$KEY" --digest-algo SHA512 \
		--armor --detach-sign -o "dists/$suite/Release.gpg" "dists/$suite/Release"
	echo "[build-repo] $suite: $(grep -c '^Package:' "$bin/Packages" || true) packages"
done
