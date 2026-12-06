# nos.nithron.com

nOS's APT repository (`/apt`) and documentation (`/docs`), served as plain
files by the Caddy on the shared Nithron VPS (the website's server, set up
from the nithron-site repository; it also runs Niro).

The address alone (`https://nos.nithron.com/`) opens `/docs/` once a stable
release has put the documentation there; until then it opens nOS's page on
nithron.com (`https://nithron.com/labs/nithronos/`).

| What | Where |
|---|---|
| DNS | Cloudflare: `nos` `A` record to the VPS, proxied, SSL/TLS Full (strict), like `nithron.com` |
| Caddy site | `/etc/caddy/sites.d/nos.caddy`, from [`nos.caddy`](nos.caddy); the website's Caddyfile imports `sites.d/*.caddy` |
| Files | `/var/www/nos.nithron.com/{apt,docs}`, owned by `nos-deploy` |
| Uploads | `nos-deploy`, whose only key is CI's and can only run rsync inside that folder (`rrsync`) |
| Signing | in CI, never on the server: the key is the `NOS_APT_SIGNING_KEY` secret |

## How a release gets there

Publishing a release on GitHub runs CI; once every check passes (the
`v1 Release Gate`), the `Publish to the package repository` job runs
[`packaging/apt-repo/publish.sh`](../../packaging/apt-repo/publish.sh). It
fetches the repository, adds the release's packages (a pre-release to `beta`,
a release to `stable` and `beta`), keeps the five newest versions of each
package, signs the indexes and uploads them; a stable release also replaces
`/docs`. The tag must be `v` + the `VERSION` file, and a package can't be
replaced by other contents under the same version or by an older one.

GitHub holds:

| Name | Kind | What |
|---|---|---|
| `NOS_APT_SIGNING_KEY` | secret | the archive signing key, private half (armored) |
| `NOS_APT_KEY` | variable | its fingerprint, `334BFF9922424D14F8033611D65450EA36B79960` |
| `NOS_REPO_SSH_KEY` | secret | the deploy key's private half |
| `NOS_REPO_KNOWN_HOSTS` | secret | the VPS's SSH host key |
| `NOS_REPO_HOST` | variable | the VPS's address |

The archive key's public half is
[`packaging/deb/nos/nos-archive-keyring.asc`](../../packaging/deb/nos/nos-archive-keyring.asc),
installed by the `nos` package. An offline copy of the private half and its
revocation certificate is kept outside GitHub by the maintainer.

## Setting the server up (done on 2026-11-29)

On 2026-12-05 the sites moved to a new VPS: the site folder and the
`nos-deploy` user were copied over as they were, and CI's `NOS_REPO_HOST`
and `NOS_REPO_KNOWN_HOSTS` were changed to the new server.

As root, with the deploy key's public half:

```sh
scp deploy/nos.nithron.com/nos.caddy root@<vps>:/etc/caddy/sites.d/nos.caddy.new
ssh root@<vps> 'bash -s' -- '"ssh-ed25519 AAAA... github-actions-publish@nos"' < deploy/nos.nithron.com/setup.sh
```

[`setup.sh`](setup.sh) adds the user, the folder and the site. It installs no
packages and changes no firewall rule or other service; Caddy is reloaded (no
connection is dropped) only if the configuration validates, and otherwise left
as it was. To change the site later, copy the new `nos.caddy` as
`nos.caddy.new` and run `setup.sh` again.

Then publish the empty suites once, so a new install's update check works
before the first release (`apt-utils`, `gpg` and `rsync` needed, with the
signing key in gpg's keyring):

```sh
RSYNC_RSH="ssh -i <deploy key>" NOS_REPO_REMOTE=nos-deploy@<vps> \
NOS_APT_KEY=334BFF9922424D14F8033611D65450EA36B79960 \
  packaging/apt-repo/publish.sh init
```

## Changing a key

- **Deploy key:** make a new pair, run `setup.sh` with the new public half
  (it replaces the old one) and update `NOS_REPO_SSH_KEY`.
- **Signing key:** add the new public key to `nos-archive-keyring.asc` next
  to the old one and release that `nos` package, signed with the old key,
  before signing with the new one, so installed systems trust it before they
  need it. Check first that apt on Debian 13 (`sqv`) accepts the two-key file. If the old key is
  compromised, publish its revocation certificate and do the same at once.
