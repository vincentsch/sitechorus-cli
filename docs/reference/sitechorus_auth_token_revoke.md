# sitechorus auth token revoke

Revoke a personal access token

Revoke one of your personal access tokens by its ID from `sitechorus auth token list`. The token stops working at once, for every script and CI job that uses it.

Check first with --dry-run, which shows what the site would do. Like logout, it asks no question: the dry run and the idempotency key are enough. The ID must be a personal access token; a connected tool or a login is refused with exit 1 (cli_not_a_token). To end this computer's own login, run `sitechorus logout`. An ID that is not one of your connections exits 5 (cli_token_not_found).

## Flags

```text
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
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
sitechorus auth token revoke <id>
```

## Examples

```
sitechorus auth token revoke 01JC0NNECT10N0000000000012 --dry-run
sitechorus auth token revoke 01JC0NNECT10N0000000000012 --json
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

## Metadata

This command can attach request metadata. In advanced-output apps, add `--include-meta` to a supported machine output mode to wrap the result as `{data, meta}`.

## Related commands

- sitechorus auth token list
- sitechorus logout
