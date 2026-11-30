# nOS 1.0 release checklist

Every item says what proves it: a job in `.github/workflows/ci.yml` (by its
name, as GitHub shows it) or a check a person makes. Nothing is ticked in
advance. On release day, tick each item against the CI run of the tagged
commit and the manual checks, and leave a note where something isn't true.
What isn't built or proven yet is in `docs/dev/pre-v1-plan.md`.

## 1. Proven by CI on every change

| Item | CI job | What it runs |
|---|---|---|
| [ ] Go code is clean | Lint & Static Analysis | golangci-lint, staticcheck and govulncheck on nosd and nos-agent; `go.mod` tidy; version strings match `VERSION`; the TOTP window property test |
| [ ] Web code is clean | Lint & Static Analysis | ESLint, the interface rules (shared icons, no raw colours), the type check, `npm audit` of runtime dependencies (high and above) |
| [ ] Unit tests pass | Test (backend, agent, web) | `go test ./...` for nosd and nos-agent, the web tests, the nosd systemd sandbox smoke test |
| [ ] Sync engine and CLI | Go modules (sync-core, nosctl) | lint, build and tests of each |
| [ ] Every endpoint the web calls exists | Contract: FE-BE endpoint check | the web's API paths against nosd's routes |
| [ ] It works end to end | E2E: sync, storage, every page | nosd and nos-agent in a container: the sync client, storage (RAID1 on loop devices), SMB from a client, backups (schedules, retention, replication over SSH), app lifecycle, API tokens, WireGuard, alert delivery, an ACME certificate (Let's Encrypt's test CA), and a walk of every page |
| [ ] Packages build | Build Debian packages | every package from this commit |
| [ ] Uninstall is clean (D-13) | Packages install, remove and purge | install on Debian with systemd, make a share, remove (nothing serves, settings kept), purge (settings gone); the data in `/srv` is always kept |
| [ ] The ISO builds | Build ISO (amd64) | the ISO, the app catalog's files checked, the GRUB theme |
| [ ] The ISO installs and works | ISO install test (bios), (uefi), (uefi-sb) | unattended install in QEMU; the installed system booted with BIOS, UEFI, and UEFI with Secure Boot on (Microsoft's keys), and nOS reports which; the setup code on the console and the API; nos-agent applies shares; WebDAV; no unit fails at boot; a share from another machine over SMB and NFS; update to the next version and roll back |
| [ ] Desktop sync client builds | Desktop client (ubuntu-latest, windows-latest, macos-latest) | lint and build on each system |
| [ ] Android app builds and syncs | Mobile (Android) | type check, lint, tests, the APK, the JVM tests; on an emulator, files kept on the phone and camera upload |
| [ ] iOS app builds | Mobile (iOS) | the shared sync logic's tests on an iOS simulator; the app built for the simulator, unsigned |
| [ ] Docs build | Build Documentation | `mkdocs build --strict`: a broken link or a missing page fails |
| [ ] Release files are signed | SBOMs and checksums | an SBOM per package and for the ISO; `SHA256SUMS` signed with the archive key and verified |

## 2. Not proven yet

Each is open in the pre-v1 plan and must be done or decided before 1.0.

- [ ] **Booting the ISO itself with Secure Boot.** CI boots the installed
  system with Secure Boot on, but starts the installer with it off. Booting
  the USB stick with Secure Boot on is in the hardware list (issue 23).
- [ ] **Real hardware.** nOS has only been installed in QEMU: the list in
  `docs/dev/hardware-test.md` (issue 23).
- [ ] **The features still to build.** Section E of the plan (F-1 to F-16),
  each with its own done-when.
- [ ] **Performance.** Nothing measures boot time, memory, API latency or
  page loads. The earlier targets (boot under 90 s, idle memory under
  512 MB, API p95 under 100 ms, the web UI loaded in 3 s) were never
  measured. Before 1.0, measure them in CI or drop them from this list.
- [ ] **Test coverage.** CI doesn't measure it; there is no gate.
- [ ] **Dependency updates.** govulncheck and `npm audit` run in CI; nothing
  proposes updates (no Dependabot or Renovate).
- [ ] **Signed apps.** Android, Windows, macOS and iOS builds are signed only
  once their keys are in the repository's secrets (issue 20).

## 3. Checked by hand before the release

Done by the project lead on the release candidate, with a note of what was
used.

- [ ] **Hardware** (issue 23): `docs/dev/hardware-test.md`, on at least two
  machines (one with BIOS, one with UEFI and Secure Boot, one of them with a
  real disk array), its results table filled in.
- [ ] **Browsers and a screen reader:** the web interface in Firefox, Safari
  and Chrome, and with a screen reader.
- [ ] **Phones:** the signed Android app and the iOS app on real phones:
  pairing, Keep on this phone, camera upload.
- [ ] **Desktop sync:** on Windows, macOS and Linux: pairing, a two-way
  sync, a conflict.
- [ ] **Release notes and changelog:** `.github/RELEASE_NOTES.md` and
  `CHANGELOG.md` say what this release is, and nothing it isn't.

## 4. What a release publishes

Made by the release jobs when the release is published:

- **Upload Release Assets:**
  - the ISO;
  - `SHA256SUMS` and `SHA256SUMS.asc`;
  - an SBOM per package and for the ISO;
  - a zip of each CI build: the ISO, the packages, the web interface, the
    desktop clients and the Android debug APK.
- **Signed client builds:** the signed Android APK when its key exists.
  Windows, macOS and iOS follow when their keys do.
- **Publish to the package repository:** the packages in the APT repository
  at `https://nos.nithron.com/apt`. A release goes to `stable` (and
  `beta`), a pre-release to `beta`.
- **Promote to the stable suite:** when a pre-release is promoted to a
  release (untick "Set as a pre-release"), the packages and docs it
  attached go to `stable` and `/docs`, unchanged.

- [ ] The release page has the ISO, `SHA256SUMS`, `SHA256SUMS.asc` and the
  SBOMs, and `gpg --verify SHA256SUMS.asc` passes with the archive key.
- [ ] `apt update` on an installed system sees the new version in its
  channel.
- [ ] A pre-release stays a pre-release on GitHub after its run, and its
  packages are in `beta` only. Promoted, the same files are in `stable`
  (the promote job's log lists them) and `/docs` shows its documentation.
- [ ] The website's download page points at this release (tell the
  nithron-site maintainers).

## 5. Licences

- [ ] `LICENSE` and `NOTICE` are current, and the SBOMs list the third-party
  components and their licences.

## Sign-off

- [ ] Project lead: _________________ Date: _______

Don't publish 1.0 while any item above is unticked without a note saying why.
