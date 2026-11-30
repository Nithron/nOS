# Signing nOS releases

What a release is signed with, where each key lives, and what is still
waiting for an account (pre-v1 plan, feature F-6).

## Signed today

| What | Key | Where it's checked |
|------|-----|--------------------|
| APT repository (`Release`, `InRelease`) | the archive key `334BFF99…36B79960` (secret `NOS_APT_SIGNING_KEY`) | apt, on every update |
| `SHA256SUMS` of the ISO and every `.deb`, attached to the release as `SHA256SUMS.asc` | the same archive key | `gpg --verify SHA256SUMS.asc` |

To check a download:

```bash
curl -fsSLO https://nos.nithron.com/apt/nos-archive-keyring.asc
gpg --show-keys nos-archive-keyring.asc        # fingerprint 334B FF99 2242 4D14 F803  3611 D654 50EA 36B7 9960
gpg --no-default-keyring --keyring ./nos-archive-keyring.asc --verify SHA256SUMS.asc
sha256sum -c --ignore-missing SHA256SUMS.asc
```

## Prepared, waiting for a key

The `sign-clients` job runs on every published release. Each step says
"not set" and skips until its secrets are added in the repository settings
(**Settings → Secrets and variables → Actions**).

### Android

Secrets: `ANDROID_KEYSTORE_B64` (the keystore, base64), `ANDROID_KEYSTORE_PASSWORD`,
`ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`.

The release key is the app's identity for good: an update signed with
another key can't replace it on a phone. Keep the keystore offline as well.
To make one:

```bash
keytool -genkeypair -keystore nithronsync-release.p12 -storetype PKCS12 \
  -alias nithronsync -keyalg RSA -keysize 4096 -validity 10000 -dname "CN=Nithron"
base64 -w0 nithronsync-release.p12   # the value of ANDROID_KEYSTORE_B64
```

`scripts/release/android-release.sh` builds the signed APK, checks it with
`apksigner`, and the job attaches it to the release.

### Windows desktop app

Secrets: `WINDOWS_CERT_PFX_B64`, `WINDOWS_CERT_PASSWORD` (an OV or EV code-signing
certificate). Not wired into the build yet: it needs the certificate to test
against.

### macOS desktop app and the iOS app

Secrets: `APPLE_CERT_P12_B64`, `APPLE_CERT_PASSWORD`, `APPLE_TEAM_ID`,
`APPLE_API_KEY_P8_B64`, `APPLE_API_KEY_ID`, `APPLE_API_ISSUER` (a Developer ID
certificate for the desktop app and notarisation; an App Store Connect API
key for the iOS app). Not wired in yet: it needs the Apple developer account.
Until then CI builds the iOS app for the simulator only, unsigned.
