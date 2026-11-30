#!/usr/bin/env bash
# CI's side of publishing: loads the signing key and the deploy key from the
# job's secrets, then runs publish.sh. Used by the release run and by the
# promotion of a pre-release (.github/workflows/ci.yml).
#
#   packaging/apt-repo/ci-publish.sh <debs dir> <tag> <prerelease> <docs dir>
#
# Environment: SIGNING_KEY, SSH_PRIVATE_KEY, KNOWN_HOSTS (secrets), and
# publish.sh's NOS_APT_KEY and NOS_REPO_REMOTE.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
: "${SIGNING_KEY:?the repository signing key}" "${SSH_PRIVATE_KEY:?the deploy key}" "${KNOWN_HOSTS:?the repository server host key}"

export GNUPGHOME="${RUNNER_TEMP:-$(mktemp -d)}/gnupg"
install -d -m 700 "$GNUPGHOME"
printf '%s\n' "$SIGNING_KEY" | gpg --batch --import
install -d -m 700 ~/.ssh
printf '%s\n' "$SSH_PRIVATE_KEY" >~/.ssh/nos_repo
chmod 600 ~/.ssh/nos_repo
printf '%s\n' "$KNOWN_HOSTS" >~/.ssh/known_hosts
export RSYNC_RSH="ssh -i $HOME/.ssh/nos_repo -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=yes"
exec bash "$ROOT/packaging/apt-repo/publish.sh" release "$1" "$2" "$3" "$4"
