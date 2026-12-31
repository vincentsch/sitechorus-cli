# Security

## Report a problem

Report a security issue privately through **Security > Report a
vulnerability** on the GitHub repository. If that does not work for you,
email hello@sitechorus.com and leave the exploit details out of the first
message. Include the sitechorus version and the steps to reproduce. Leave
tokens, account details and private content out of the report, and do not
test against someone else's WordPress site.

## Where credentials live

`sitechorus login` stores its tokens in `credentials.json` next to the config
file (`~/.config/sitechorus/` on Linux), readable only by you, in a folder
only you can open. The file is replaced in one step, so it is never half
written, and a lock file (`sitechorus.lock`) keeps two commands from
changing it at the same time. sitechorus does not use the system keychain.
A token in the `SITECHORUS_TOKEN` environment variable is kept in memory
only.

`sitechorus logout` ends the login on the site before it removes the tokens
from this computer. The login's tokens are sent only to the site's own login
addresses, on the same host as the site.

## What is never shown

Access tokens, refresh tokens and device codes never appear in output, logs
or error messages. sitechorus hides any token it knows of, wherever it would
appear, and never puts a request header or a request body with a secret into
an error. It does not send a token over plain HTTP, except to development
hosts (`localhost`, `127.0.0.1`, `*.test` and `*.local`), and it does not
follow a redirect that would take the token to another host.

`sitechorus api` does not send to the routes that log in or create tokens.

## The one command that prints a token

`sitechorus auth token create` shows the personal access token it has just
created, once, in its own result: the line it prints, or the `token` field
with `--json`. Handing that token to you is the whole point of the command.
The login used to create it stays hidden in the same output, and the new
token never appears in an error, a dry-run preview or any other command's
output. No other command prints a token.
