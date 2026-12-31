# sitechorus auth token list

List your personal access tokens

List the personal access tokens of your WordPress user on the site: ID, name, scopes, when each was created, when it expires and when it was last used. The tokens themselves are never shown; the site does not keep them.

It reads every page of the site's connections and keeps only the tokens, so it has no --limit, --all or --cursor. --json prints {"items": [...], "next_cursor": null}, each item with the site's connection fields (id, kind, name, user_id, client, scopes, created_at, expires_at, last_used_at, last_used_from).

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
sitechorus auth token list
```

## Examples

```
sitechorus auth token list
sitechorus auth token list --json
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Authentication

This command requires a credential.

## Metadata

This command can attach request metadata. In advanced-output apps, add `--include-meta` to a supported machine output mode to wrap the result as `{data, meta}`.

## Related commands

- sitechorus auth token revoke
- sitechorus auth token create
