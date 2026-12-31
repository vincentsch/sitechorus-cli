# Logging in

sitechorus logs in to a WordPress site through your browser, once. After
that, every command works from the terminal without another login. One
installation of sitechorus works with any number of sites.

## Log in

```console
$ sitechorus login example.com --scope read,write,translate,manage
Approve this login in your browser:
  https://example.com/wp-admin/admin.php?page=sitechorus-connect&user_code=WDJB-MJHT
  Code: WDJB-MJHT
The code works until 10:42, about 10 minutes.
Logged in to Example Site (https://example.com) as Vincent. Scopes: read, write, translate, manage.
```

sitechorus finds the SiteChorus API on the site, asks the site for a login
code, and opens the approval page in your browser with the code filled in.
Log in to WordPress if you need to, check that the code matches, and
approve. sitechorus waits for the approval and saves the login. It never
sees your password.

This example asks for all four permissions because it goes on to manage
languages. Without `--scope`, a login asks for `read`, `write` and
`translate` (see Scopes below).

- `--no-browser` only shows the address, which carries the code, and the
  code itself, for example when the browser is on another computer. A coding
  agent can start the login this way and hand you both.
- `--scope read,write` asks for fewer permissions, and
  `--scope read,write,translate,manage` adds `manage` (see Scopes below).
- `--name shop` saves the site under another name.
- `--use` makes this site the current site (the first login always does).
- `--force` replaces an existing login without asking.
- `--dry-run` shows the address, the name, the scopes and whether an
  existing login would be replaced, and changes nothing.

`sitechorus login` without an address logs in again to the current site.
If the code runs out before you approve, run the command again.

Some hosts remove the `Authorization` header before WordPress sees it.
sitechorus notices this during login, says so in one line, and sends the
token in `X-SiteChorus-Authorization` instead.

### Logging in through a coding agent

An agent can run the login for you:

```console
$ sitechorus login example.com --no-browser --json
```

The address and the code go to standard error, also with `--json`, so the
agent can pass them on to you while the command waits. The address carries
the code, so it opens the approval page with the code filled in. Check that
the code matches and approve. The agent then gets one JSON result:

```json
{
  "profile": "example-com",
  "site": { "url": "https://example.com", "name": "Example Site" },
  "user": { "id": 1, "display_name": "Vincent" },
  "scopes": ["read", "write", "translate"],
  "expires_at": "2026-11-07T11:00:00Z",
  "env_token_active": false
}
```

An agent never asks for your WordPress password. When a command exits with
3, the login is missing or has ended, and the agent starts a new one the
same way. When nobody approves the code in time, the login says when the
code expired, and the agent tells you so and starts a new login only when
you ask for one. When a command exits with 4 because the login lacks
`manage`, the agent asks you before it logs in again with
`--scope read,write,translate,manage`.

## Several sites

Each login is saved as a site, named after its address: `example.com`
becomes `example-com`, and `127.0.0.1:8123` becomes `127-0-0-1-8123`.
Commands work on the current site.

```console
$ sitechorus sites list
   NAME         URL                       USER     LOGIN
*  example-com  https://example.com       Vincent  logged in
   shop         https://shop.example.com  Vincent  logged in
$ sitechorus sites use shop
$ sitechorus whoami --site example-com
```

- `--site <name>` or `SITECHORUS_SITE` picks a saved site for one command.
- `--site-url <address>` or `SITECHORUS_SITE_URL` names a site by address.
  sitechorus uses the saved login of that address if there is one.
- `sites show [name]` shows a site's settings and login.
- `sites rename <old> <new>` renames a site; its login moves with it.
- `sites remove <name>` logs out of the site and forgets it. It asks first,
  or needs `--confirm` when it cannot ask. `--local` skips the site, for
  sites that are gone.

If you remove the current site, no site is current until you run
`sitechorus sites use <name>` or log in again.

## Check the login

- `sitechorus whoami` asks the site who you are: the user, the scopes, how
  sitechorus is logged in and when the access token expires.
- `sitechorus auth status` answers from this computer only. It sends nothing
  and never renews the login.
- `sitechorus doctor` checks the site and the login and explains how to fix
  problems (see below).

## Log out

`sitechorus logout` ends the login on the site, then removes it from this
computer. The saved site stays, so `sitechorus login` logs in to it again.
If the site cannot be reached, nothing is removed; `--local` removes the
login from this computer without asking the site.

## Scopes

A login holds some of these permissions. sitechorus asks for `read`,
`write` and `translate` unless you pass `--scope`, and you can narrow them
on the approval page. Add `manage` when you manage languages and their
market details, translation sources, settings, imports, the export or
tokens from sitechorus:
`sitechorus login example.com --scope read,write,translate,manage`. Leaving
it out keeps a login that only translates from changing how the site is set
up.

| Scope | Allows |
| --- | --- |
| `read` | read languages, content, translation status and settings |
| `write` | create and link translations and edit translated text |
| `translate` | start and cancel translation jobs, including paid ones, and start a new SEO check |
| `manage` | languages and their market details, translation sources, settings, imports from Polylang, the export and tokens |

A login never allows more than your WordPress user may do. When a command
needs a scope the login does not have, it exits with 4 and names the login
that asks for it, such as
`sitechorus login example.com --scope read,write,translate,manage`.

## How logins stay valid

The access token lasts one hour. sitechorus renews it by itself shortly
before it expires, and again if the site refuses it. Each renewal also
replaces the refresh token. Several sitechorus commands running at the same
time share one renewal, so they do not log each other out.

The login ends after 30 days without use, and at most 90 days after you
logged in. `auth status` shows about when. When it has ended, commands exit
with 3 and ask you to log in again. When the site cannot be reached during
a renewal, the command exits with 2 and the login is kept, so the next
command works once the site is back.

## CI and scripts

A login that renews itself does not suit CI, because each run would lose
the renewed token. Use a personal access token instead. Create one from a
login with the `manage` scope:

```console
$ sitechorus auth token create --name "Deploy script" --scopes read,write --expires-in-days 90
sc_pat_...
```

The token is shown once. Store it right away, for example as a CI secret.
You can also create one on your WordPress profile page, under SiteChorus.
Then:

```sh
export SITECHORUS_SITE_URL=https://example.com
export SITECHORUS_TOKEN=sc_pat_...
sitechorus api get /editions
```

A token in `SITECHORUS_TOKEN` is used as it is and never renewed. It takes
precedence over a saved login until you unset it. On hosts that remove the
`Authorization` header, also set `SITECHORUS_AUTH_HEADER=x-sitechorus`.

## Where logins are stored

- `config.yaml` holds the saved sites and the current site, in
  `~/.config/sitechorus/` on Linux (the user configuration folder on macOS
  and Windows). `--config` or `SITECHORUS_CONFIG` use another file.
- `credentials.json` next to it holds the tokens, readable only by you, in
  a folder only you can open. `--auth-file` or `SITECHORUS_AUTH_FILE` use
  another file.
- `sitechorus.lock` next to them makes sure two commands never change the
  files at the same time.

sitechorus does not use the system keychain. Tokens never appear in its
output, logs or error messages, except the new token that
`auth token create` prints once.

## What doctor checks

`sitechorus doctor` runs these checks, one line each, and shows a fix for
each problem:

| Check | What it looks at |
| --- | --- |
| Site | The site answers. |
| SiteChorus | The plugin is active, with an API version this sitechorus knows. |
| Permalinks | Pretty or plain permalinks. Plain permalinks work through `?rest_route=`. |
| Authorization header | Whether the header reaches WordPress, tested on every run. If the host removes it, doctor shows the `.htaccess` line that fixes it and tests the `X-SiteChorus-Authorization` fallback. |
| HTTPS | The site uses HTTPS, or is a development host such as `localhost`. |
| Login | There is a saved login or a token in `SITECHORUS_TOKEN`. |
| Access token | When the access token expires. |
| Renewal | Whether the login can still be renewed. |
| Scopes | The site accepts the login, and which scopes it has. |

A removed `Authorization` header with a working fallback is a warning, not
a failure. doctor exits with 0 when nothing failed, 3 when there is no
usable login, and 2 when another check failed. With `--json` it prints
`{ "site", "ok", "checks": [ { "id", "status", "message", "fix" } ] }`.

## JSON results

| Command | `--json` result |
| --- | --- |
| `login` | `{ profile, site: { url, name }, user: { id, display_name }, scopes, expires_at, env_token_active }` |
| `logout` | `{ action: "logout", dry_run, changed, profile, connection, revoked, removed_local }` |
| `whoami` | the site's `GET /me` answer plus `profile`, `site: { url, name }` and `credential_source` (`stored` or `environment`) |
| `auth status` | `{ profile, site_url, credential_source, scopes, access_expires_at, refresh_expires_at_estimate }`, with `null` for what is not known |
| `auth token create` | the site's answer `{ token, token_type, connection }` |
| `sites list` | `{ items: [ { name, url, current, logged_in, user } ], next_cursor: null }` |
| `sites show` | one `sites list` item plus `rest_root`, `auth_header`, `scopes` and `access_expires_at` |
| `sites use`, `rename`, `remove` | `{ action, dry_run, changed, site }` |
| `doctor` | `{ site, ok, checks }` |

With `--dry-run`, `logout`, `sites use`, `sites rename` and `sites remove`
print their result with `"dry_run": true`. `login --dry-run` prints
`{ action: "login", dry_run, changed, profile, site_url, scopes,
replaces_login }`, and `auth token create --dry-run` prints the request it
would send. None of them contacts the site or changes a file.
