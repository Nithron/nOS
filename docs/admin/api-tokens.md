# API tokens

Services and scripts that talk to nOS without a browser, such as Nithron
Intelligence (nAI), a backup script or `nosctl`, use an API token instead of a
session.

## Make one

**Settings → API tokens → New token** (administrators only). Give it:

- **A name**, one per service, so you can revoke each on its own.
- **Access per area:** none, read, or read and change.

  | Area | Covers |
  |------|--------|
  | Shares | `/api/v1/shares`, `/api/v1/smb` |
  | Pools and disks | `/api/v1/pools`, `/storage`, `/disks`, `/devices`, `/smart`, `/scrub`, `/balance` |
  | Pool snapshots | `/api/v1/pools/{id}/snapshots` |
  | Backups | `/api/v1/backup` |
  | Apps | `/api/v1/apps` |
  | Health and monitoring | `/api/v1/health`, `/dashboard`, `/metrics`, `/monitor`, `/events`, `/system/{info,services,metrics}` |

- **An expiry:** 30 days, 90 days, 1 year or never.

The token is shown once. nOS keeps only its SHA-256, in
`/etc/nos/api-tokens.json`, and can't show it again.

## Use it

```bash
curl -H "Authorization: Bearer nos_at_…" https://nos.local/api/v1/shares
```

A token acts as the administrator who made it, but only on the routes its
areas allow: reading needs `<area>:read`, and any change needs `<area>:write`.
Any other route answers 403, and so do the routes no token can ever reach:
sign-in, users and groups, tokens, setup, network, updates, recovery,
support and the system settings. If that administrator is deleted or stops
being one, the token stops working. A token needs no CSRF token.
Paths with encoded characters (such as `%2f`) are refused with a token.

Give "read and change" only where a service needs it. With it a token can do
what an administrator can in that area:

- **Pools:** includes destroying or importing a pool.
- **Shares:** includes setting SMB passwords.
- **Health:** includes restarting services and adding alert channels, which can carry webhook addresses.

With `nosctl`, pass the token as its API token. Tokens are made in the web
UI, because making one needs a session.

## Revoke it

**Settings → API tokens**, then the bin icon on its row. Anything using the
token loses access at once. The list shows when each token was last used, and
from which address.
