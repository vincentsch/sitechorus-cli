# sitechorus auth token

Create, list and revoke personal access tokens

Personal access tokens are for CI and scripts, which cannot keep a login that renews itself. Create one with `sitechorus auth token create`, list yours with `sitechorus auth token list` and revoke one with `sitechorus auth token revoke <id>`.

A new token is shown once, in the output of create. Hand it to the person to store as a secret, such as a CI secret, and use it only through SITECHORUS_TOKEN.

## Inherited flags

```text
      --auth-file string   Path to the credentials file
      --config string      Path to the config file
      --dry-run            Show what a change would do without changing anything
      --include-meta       Wrap machine output as {data, meta} (commands that expose request metadata)
      --jq string          Transform stable JSON output with a jq expression (commands with machine output)
      --json               Output stable JSON instead of the human view
      --no-ansi            Disable all ANSI/control sequences in human output
      --no-color           Disable color in human output
      --no-pager           Never use a pager for long human output
      --no-prompt          Never block on an interactive prompt
      --plain              Print unstyled, copy-safe text (commands with human output)
      --quiet              Suppress non-essential output
      --site string        Saved site to use (default: the current site)
      --site-url string    Address of the WordPress site, such as https://example.com
      --template string    Render stable JSON output through a Go text/template (commands with machine output)
```

## Usage

```
sitechorus auth token
```

## Examples

```
sitechorus auth token create --name deploy
sitechorus auth token list
sitechorus auth token revoke <id> --dry-run
```

## Related commands

- sitechorus auth token create
- sitechorus auth token list
- sitechorus auth token revoke
