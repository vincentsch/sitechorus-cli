# sitechorus strings scan

Collect the texts of the theme and plugins

Ask the site to read its active theme and plugins, and the texts the site added, and collect the texts they show, so `sitechorus strings list` lists them. The scan runs in the background on the site, and it needs the manage scope. A scan that is already running keeps going instead of starting again (changed: false).

Without --wait the command returns at once; --json prints the site's answer, {action, dry_run, changed, scan}, where scan is the scan's status. With --wait it follows the scan until it is done and prints the site's sentence, such as "Found 252 texts."; --json then prints the final status of the scan: {status, sentence, progress, found, from_packs, started_at, finished_at}. --wait exits 0 only when the scan is done, and 1 with cli_scan_failed when it ends without a result. It also exits 1 when the --timeout passes (default 30m) or Ctrl-C stops the waiting; the scan goes on, and `sitechorus strings list` says while it still runs. A dry run does not wait.

## Flags

```text
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --timeout duration         Stop waiting after this long, such as 10m (default 30m0s)
      --wait                     Follow the scan until it is done; exit 1 if the --timeout passes first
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
sitechorus strings scan [--wait [--timeout <duration>]]
```

## Examples

```
sitechorus strings scan --wait
sitechorus strings scan --wait --json
sitechorus strings scan --dry-run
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

- sitechorus strings list
