# sitechorus doctor

Check the site and the login, and explain how to fix problems

Check that the site answers, that SiteChorus is active with an API version this sitechorus knows, which permalink style the site uses, that the Authorization header reaches WordPress (tested live on every run), that the site uses HTTPS or is a development host, and that the login is there, not expired, renewable and which scopes it has.

Each check passes, warns, fails or is skipped, with a plain fix for problems. doctor runs its own checks instead of the normal login, so it also explains a missing or broken login, and it never renews one. It exits 0 when nothing failed (warnings included), 3 when there is no usable login and 2 when another check failed.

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
sitechorus doctor
```

## Examples

```
sitechorus doctor
sitechorus doctor --site shop --json
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Authentication

This command requires a credential.

## Related commands

- sitechorus auth status
- sitechorus whoami
- sitechorus login
