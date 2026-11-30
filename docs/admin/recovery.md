# Recovery (Console-only)

Recovery mode enables local-only administrative actions when you have console access.

## Enable recovery
- At the boot menu, press `e` and add `nos.recovery=1` to the `linux` line, then boot (this needs the console). Or, as root, set `NOS_RECOVERY=1` for nosd (`systemctl edit nosd`, then `systemctl restart nosd`).
- In recovery mode, `/api/v1/recovery/*` and `/api/v1/setup/recover` answer requests made on the machine itself (127.0.0.1/::1, not through the web proxy). Outside recovery mode they don't exist.

## Endpoints
- Reset password:
  ```bash
  curl -sS -X POST http://127.0.0.1:9000/api/v1/recovery/reset-password \
    -H 'Content-Type: application/json' \
    -d '{"username":"admin","password":"NewStrongPassword123!"}'
  ```
- Disable 2FA:
  ```bash
  curl -sS -X POST http://127.0.0.1:9000/api/v1/recovery/disable-2fa \
    -H 'Content-Type: application/json' \
    -d '{"username":"admin"}'
  ```
- Generate one-time setup OTP:
  ```bash
  curl -sS -X POST http://127.0.0.1:9000/api/v1/recovery/generate-otp
  ```

## Safety notes
- Physical access implies high trust; anyone with console can use recovery.
- Boot normally again (or remove `NOS_RECOVERY`) after use, and rotate credentials as needed.
