#!/usr/bin/env bash
# Publishes a release to nOS's APT repository at https://nos.nithron.com/apt
# (and, for a stable release, the documentation at /docs).
#
#   packaging/apt-repo/publish.sh release <debs dir> <tag> <prerelease> [docs dir]
#   packaging/apt-repo/publish.sh init
#
# release: <tag> must be v<VERSION>. A pre-release (<prerelease> = true) goes
#   to the beta suite only; a release goes to stable and beta. Each suite
#   keeps the newest $KEEP versions of each package.
# init: publishes the empty suites, so a new install's update check works
#   before the first release.
#
# The server only serves files: this script fetches the repository, adds the
# packages, signs the indexes here and uploads the result, in an order that
# never shows a client an index whose files aren't there yet (packages, then
# indexes by hash, then the signed Release files, and only then removes what
# was pruned).
#
# Environment:
#   NOS_REPO_REMOTE  user@host whose rrsync root is the site folder
#                    (deploy/nos.nithron.com/setup.sh)
#   NOS_APT_KEY      the signing key's fingerprint, in gpg's keyring
#   RSYNC_RSH        ssh command with the deploy key (default: ssh)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
KEYRING="$ROOT/packaging/deb/nos/nos-archive-keyring.asc"
REMOTE="${NOS_REPO_REMOTE:?user@host of the repository server}"
KEY="${NOS_APT_KEY:?signing key fingerprint}"
KEEP="${KEEP:-5}"
MODE="${1:?release or init}"

log() { echo "[publish] $*" >&2; }
fail() {
	echo "::error::$*" >&2
	exit 1
}

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
repo="$work/apt"
push() { rsync -rlt --chmod=D755,F644 "$@"; }

# add_debs <suite> <debs dir>: copies the packages into the suite's pool. A
# package already there with the same file is skipped (a re-run); one with
# the same version and other contents, or an older version than the suite
# has, stops the publish.
add_debs() {
	local suite="$1" dir="$2" deb name ver arch file have newest
	mkdir -p "$repo/pool/$suite"
	for deb in "$dir"/*.deb; do
		name="$(dpkg-deb -f "$deb" Package)"
		ver="$(dpkg-deb -f "$deb" Version)"
		arch="$(dpkg-deb -f "$deb" Architecture)"
		file="$repo/pool/$suite/${name}_${ver#*:}_${arch}.deb"
		if [ -e "$file" ]; then
			cmp -s "$deb" "$file" || fail "$suite already has $name $ver with other contents"
			continue
		fi
		newest=""
		for have in "$repo/pool/$suite/${name}"_*.deb; do
			[ -e "$have" ] || continue
			[ "$(dpkg-deb -f "$have" Package)" = "$name" ] || continue
			have="$(dpkg-deb -f "$have" Version)"
			if [ -z "$newest" ] || dpkg --compare-versions "$have" gt "$newest"; then newest="$have"; fi
		done
		if [ -n "$newest" ] && dpkg --compare-versions "$ver" lt "$newest"; then
			fail "$suite has $name $newest, newer than $ver"
		fi
		cp "$deb" "$file"
		log "$suite: + $name $ver"
	done
}

# prune <suite>: keeps the newest $KEEP versions of each package.
prune() {
	local suite="$1" name deb
	for name in $(for deb in "$repo/pool/$suite"/*.deb; do [ -e "$deb" ] && dpkg-deb -f "$deb" Package; done | sort -u); do
		for deb in "$repo/pool/$suite"/*.deb; do
			if [ "$(dpkg-deb -f "$deb" Package)" = "$name" ]; then
				printf '%s %s\n' "$(dpkg-deb -f "$deb" Version)" "$deb"
			fi
		done | sort_versions | head -n -"$KEEP" | while read -r _ deb; do
			log "$suite: - $(basename "$deb")"
			rm -f "$deb"
		done
	done
}

# sort_versions: "<version> <rest>" lines, oldest first, by Debian's ordering.
sort_versions() {
	local lines=() line i j
	while read -r line; do lines+=("$line"); done
	for ((i = 1; i < ${#lines[@]}; i++)); do
		line="${lines[i]}"
		for ((j = i - 1; j >= 0; j--)); do
			dpkg --compare-versions "${lines[j]%% *}" gt "${line%% *}" || break
			lines[j + 1]="${lines[j]}"
		done
		lines[j + 1]="$line"
	done
	[ "${#lines[@]}" -eq 0 ] || printf '%s\n' "${lines[@]}"
}

# upload: packages, then the indexes and their by-hash copies, then the
# signed Release files, then deletions.
upload() {
	push "$repo/pool/" "$REMOTE:apt/pool/"
	push --exclude=Release --exclude=InRelease --exclude=Release.gpg "$repo/dists/" "$REMOTE:apt/dists/"
	push --delay-updates "$repo/" "$REMOTE:apt/"
	push --delete "$repo/" "$REMOTE:apt/"
}

log "fetching the repository from $REMOTE"
mkdir -p "$repo"
rsync -rlt "$REMOTE:apt/" "$repo/" || fail "could not fetch the repository"
cp "$KEYRING" "$repo/nos-archive-keyring.asc"

case "$MODE" in
init)
	"$ROOT/packaging/apt-repo/build-repo.sh" "$repo" "$KEY" stable beta
	upload
	;;
release)
	debs="${2:?debs dir}"
	tag="${3:?release tag}"
	prerelease="${4:?true or false}"
	docs="${5:-}"
	want="v$(tr -d '[:space:]' <"$ROOT/VERSION")"
	[ "$tag" = "$want" ] || fail "the tag $tag is not the release version $want (VERSION)"
	compgen -G "$debs/*.deb" >/dev/null || fail "no packages in $debs"
	suites=(beta)
	[ "$prerelease" = true ] || suites+=(stable)
	for suite in "${suites[@]}"; do
		add_debs "$suite" "$debs"
		prune "$suite"
	done
	"$ROOT/packaging/apt-repo/build-repo.sh" "$repo" "$KEY" "${suites[@]}"
	upload
	if [ "$prerelease" != true ] && [ -n "$docs" ]; then
		log "publishing the documentation"
		push --delete "$docs/" "$REMOTE:docs/"
	fi
	;;
*) fail "unknown mode $MODE" ;;
esac
log "done: https://nos.nithron.com/apt"
