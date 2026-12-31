# sitechorus editions delete

Delete an edition

Delete an edition. If it still has content, choose what happens to it: --reassign-to <id> moves its posts and terms to another edition, and --delete-content moves its posts to the trash and deletes its terms. The main edition, and an edition another one falls back to, cannot be deleted.

sitechorus first asks the site what would happen, shows that, and asks before it deletes. Without a terminal, with --json or with --no-prompt it needs --confirm. --dry-run only shows what would happen.

## Flags

```text
      --confirm                  Delete without asking
      --delete-content           Move the edition's posts to the trash and delete its terms
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --reassign-to string       Move the edition's posts and terms to this edition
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
sitechorus editions delete <id>
```

## Examples

```
sitechorus editions delete fr --reassign-to en --dry-run
sitechorus editions delete fr --reassign-to en
sitechorus editions delete fr --delete-content --confirm --json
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

## Destructive

This command performs a destructive action and asks for confirmation before acting. Preview it first with `--dry-run`; outside a dry run it proceeds only after explicit confirmation, and in non-interactive mode (`--json`, `--no-prompt`, or no terminal) it requires a confirmation flag instead of blocking.

## Metadata

This command can attach request metadata. In advanced-output apps, add `--include-meta` to a supported machine output mode to wrap the result as `{data, meta}`.

## Related commands

- sitechorus editions hide
- sitechorus content list
