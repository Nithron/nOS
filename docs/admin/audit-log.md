# Audit log

**Settings → Audit log** (administrators only) lists what was done on this
nOS, newest first, and who did it.

## What is in it

- **Changes:** every change made with a session or an API token. It records
  who made it, by which (signed in, or which token), from which address, the
  route (for example `DELETE /api/v1/users/{id}` and the id) and the result.
  Refused changes are there too, marked "Failed".
- **Sign-ins:** every sign-in, with the name tried, whether it worked, and the
  address.
- **Setup and recovery:** setup steps and recovery-mode resets.

Request bodies are never written, so passwords and keys don't end up in the
log. A sync device's own calls are not in it; they are in the device's sync
activity. nos-agent's privileged work isn't logged twice: each step is asked
for by an audited nosd route, and the agent keeps its own `authpriv` log.

## Tampering shows

Each entry carries the SHA-256 of the one before it. The page says
"The log is whole" when every entry still matches. If a line was changed or
removed, it says at which entry. The check is `GET /api/v1/audit/verify`.

## Keeping and exporting

The log is in `/var/lib/nos/audit/` (`audit.jsonl`, readable by nosd only).
It starts a new file at 8 MB, and files older than the retention (365 days by
default, 30 to 3650, set on the page) are deleted.

**Export CSV** gives a spreadsheet. A cell that starts like a formula is
quoted, so a spreadsheet won't run it. **Export JSON** gives the entries with
their hashes, so the chain can be checked elsewhere. Both export what the
search shows. The support bundle includes the log as it is.

Only an administrator with a session can read or export it. No API token can,
whatever its access.
