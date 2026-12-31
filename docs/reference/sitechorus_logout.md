# sitechorus logout

Log out of a site

End the login to the selected site on the site itself, then remove its tokens from this computer. The saved site stays, so `sitechorus login` logs in to it again.

If the site cannot be reached, nothing is removed. --local removes the login from this computer without asking the site, for sites that are gone. A token in SITECHORUS_TOKEN is not stored, so there is nothing to log out from; unset the variable instead.

## Flags

```text
      --local   Only remove the login from this computer; do not contact the site
```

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
sitechorus logout
```

## Examples

```
sitechorus logout
sitechorus logout --site shop
sitechorus logout --local --dry-run
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Authentication

This command requires a credential.

## Preview changes

This command makes changes. Use `--dry-run` to see what would change without changing anything.

## Related commands

- sitechorus login
- sitechorus sites remove
