#!/usr/bin/env bash
# Builds NithronSync's release APK signed with the release key (F-6).
#   ANDROID_KEYSTORE_B64      the keystore (PKCS12 or JKS), base64
#   ANDROID_KEYSTORE_PASSWORD its password
#   ANDROID_KEY_ALIAS         the key's alias
#   ANDROID_KEY_PASSWORD      the key's password (often the same)
# Writes clients/mobile/android/app/build/outputs/apk/release/NithronSync-<version>.apk
# and checks its signature with apksigner. Without the keystore it says so
# and exits 0 (a release isn't held up until Thiago provides the key).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
APP="$ROOT/clients/mobile/android"
if [ -z "${ANDROID_KEYSTORE_B64:-}" ]; then
	echo "::notice::ANDROID_KEYSTORE_B64 is not set: no signed Android APK for this release (see docs/dev/signing.md)"
	exit 0
fi
: "${ANDROID_KEYSTORE_PASSWORD:?}" "${ANDROID_KEY_ALIAS:?}"
work="$(mktemp -d)"
trap 'rm -rf "$work"; rm -f "$APP/keystore.properties"' EXIT
printf '%s' "$ANDROID_KEYSTORE_B64" | base64 -d > "$work/release.keystore"
cat > "$APP/keystore.properties" <<PROPS
storeFile=$work/release.keystore
storePassword=$ANDROID_KEYSTORE_PASSWORD
keyAlias=$ANDROID_KEY_ALIAS
keyPassword=${ANDROID_KEY_PASSWORD:-$ANDROID_KEYSTORE_PASSWORD}
PROPS
(cd "$APP" && ./gradlew assembleRelease -PreactNativeArchitectures="${ANDROID_ABIS:-arm64-v8a,x86_64}" --no-daemon -q)
apk="$APP/app/build/outputs/apk/release/app-release.apk"
[ -f "$apk" ] || { echo "::error::no release APK"; exit 1; }
apksigner="$(ls "${ANDROID_HOME:-$ANDROID_SDK_ROOT}"/build-tools/*/apksigner | sort -V | tail -1)"
"$apksigner" verify --print-certs "$apk" | head -3
version="$(node -p "require('$ROOT/clients/mobile/package.json').version")"
mv "$apk" "$APP/app/build/outputs/apk/release/NithronSync-$version.apk"
