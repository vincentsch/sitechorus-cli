# sitechorus seo check-again

Start a new SEO check, such as after a repair

Ask the site to check now what search engines may get wrong about its languages. The check runs in the background on the site; it costs nothing, asks no translation source and changes no content or setting. While a check is queued or running, it goes on instead of starting again (changed: false).

Without --wait the command returns at once and prints the site's sentence; `sitechorus seo check` shows the result later. With --wait it reads the check every two seconds until it is done, prints the site's sentence on standard error each time it changes, and then shows the result as `sitechorus seo check` does. --json prints the site's answer, and with --wait the last read of the check: {status, checked_at, started_at, progress, sentence, counts, findings, next_step}. --progress writes one JSON event per change on standard error instead: {"event": "progress", "of": "seo_check", "status", "done", "total"}. A dry run does not wait.

--wait exits 0 only when the check is done. It exits 1 with cli_seo_check_failed when the check stops before that or has no result, with the site's next step, and with cli_seo_check_incomplete when the --timeout passes (default 30m) or Ctrl-C stops the waiting; the check goes on, and `sitechorus seo check` shows it. While WordPress's background tasks are not ready, the site refuses the check (sitechorus_seo_check_unavailable, exit 1); its next step is a command for the server, which a person with access to it runs: On the server: wp sitechorus seo check --again.

## Flags

```text
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --progress                 Write progress as one JSON event per change on stderr, for programs
      --timeout duration         Stop waiting after this long, such as 10m or 2h (default 30m0s)
      --wait                     Follow the check until it is done; exit 1 if it stops or the --timeout passes first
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
sitechorus seo check-again [--wait [--timeout <duration>]]
```

## Examples

```
sitechorus seo check-again --dry-run
sitechorus seo check-again --wait
sitechorus seo check-again --wait --json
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

- sitechorus seo check
