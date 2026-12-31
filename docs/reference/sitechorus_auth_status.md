# sitechorus auth status

Show the login sitechorus would use, without asking the site

Show the selected site, where the login comes from and what this computer knows about it. It reads only local files: it sends nothing to the site and never renews a login.

For a saved login it shows the scopes, when the access token expires (it renews by itself) and about when the login runs out if it is not used: 30 days after its last renewal, and at most 90 days after the login. For a token in SITECHORUS_TOKEN, scopes and expiry are not known here; `sitechorus whoami` asks the site. It exits 3 when there is no login.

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
sitechorus auth status
```

## Examples

```
sitechorus auth status
sitechorus auth status --site shop --json
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Authentication

This command requires a credential.

## Related commands

- sitechorus whoami
- sitechorus sites list
