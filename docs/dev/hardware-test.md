# Hardware test before 1.0

nOS is tested in CI in QEMU only: BIOS, UEFI, and UEFI with Secure Boot
(`tests/smoke/iso-install-test.sh`). Before 1.0, a person runs this list on
real machines (pre-v1 plan, issue 23), at least:

- one machine booting with **BIOS** (or UEFI's legacy mode);
- one booting with **UEFI and Secure Boot on**;
- one of them with **a real disk array**: two or more disks for a mirror.

Use the release candidate's ISO, checked first:
`sha256sum -c SHA256SUMS --ignore-missing` and
`gpg --verify SHA256SUMS.asc`.

## On each machine

1. **Write the ISO to a USB stick** (`dd`, or a tool like Etcher) and boot it.
   With Secure Boot on, it must start without turning Secure Boot off.
2. **Install** with the defaults. Note how long it took.
3. **First boot:** the console shows the one-time setup code. Open
   `https://<address>/` from another computer, enter the code, make the
   first admin.
4. **How it booted:** signed in, open `https://<address>/api/v1/about`.
   `system.firmware` (`uefi` or `bios`) and `system.secure_boot` match how
   the machine is set.
5. **Storage:** the disks are all listed, with their health (SMART). Make a
   pool; on the array machine, a mirror of two disks.
6. **A share:** make one with SMB and NFS.
   - From Windows or macOS, open it over SMB with the user's password: copy
     a large file in and back.
   - From Linux, mount it over NFS as a user with the same user ID as shown
     under Users, then read that file.
7. **An app:** install one from the catalog and open it.
8. **Update:** switch to the beta channel if the release candidate's next
   build is there, update, then roll back.
9. **Restart** the machine: it comes back on its own, the pool mounted, the
   share and the app working.
10. **On the array machine:** pull one disk of the mirror while it runs (or
    power off, remove it, power on). nOS shows the pool degraded and still
    serves the share. Put the disk back and start a scrub.

## Results

One row per machine. A step that fails gets a note and an issue.

| Machine (model, firmware, Secure Boot, disks) | Date | Tester | Steps passed | Notes |
|---|---|---|---|---|
| | | | | |
| | | | | |
