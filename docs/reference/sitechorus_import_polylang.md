# sitechorus import polylang

Import languages and translation links from Polylang

Import Polylang's languages, the language of each post and term, and its translation links. The import changes many posts, so the command always shows the site's dry run first. On a terminal it then asks; with --no-prompt, --json or without a terminal it needs --confirm and otherwise stops after the dry run with exit 1. --dry-run shows only the dry run.

The import runs on the site in the background. Without --wait the command prints its ID; with --wait it follows the import to the end and exits 0 when it is done, also when the site's check found problems (it prints each problem with its next step), and 1 when it failed or the --timeout passed. Ctrl-C stops only the waiting. A site without Polylang data answers that there is nothing to import.

## Flags

```text
      --confirm                  Import without asking; needed when sitechorus cannot ask
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --progress                 Write progress as one JSON event per change on stderr, for programs
      --timeout duration         Stop waiting after this long, such as 10m or 2h (default 30m0s)
      --wait                     Follow the import until it ends; exit 1 if it failed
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
sitechorus import polylang [--wait] [--confirm]
```

## Examples

```
sitechorus import polylang --dry-run
sitechorus import polylang --wait
sitechorus import polylang --confirm --wait --json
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

- sitechorus status
- sitechorus activity
