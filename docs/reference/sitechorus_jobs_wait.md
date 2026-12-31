# sitechorus jobs wait

Follow a run until it ends

Read the run every two seconds, or as often as the site asks, until it ends, and print the final run. Progress goes to stderr: one line that rewrites itself on a terminal, or with --progress one JSON event per change ({"event": "progress", "job": …, "done": 12, "total": 48}) for programs.

A run whose source cannot translate right now is paused: it stays running and goes on by itself when the source works again. The waiting goes on too. The site's sentence about the pause goes to stderr once for each next try ({"event": "paused", "job": …, "next_try_at": …, "sentence": …} with --progress), and the run is read less often, but at least once a minute. When the --timeout passes during a pause, the error adds that sentence.

Exit 0 means the run is done without failed items. Exit 1 with code cli_run_incomplete means items failed, the run was stopped, or the --timeout (default 30m) passed. Retry failed items with `sitechorus jobs retry`; when they failed because the DeepL plan ran out or UnSpar had no credits left, wait until the plan has characters again or credits are bought first. Ctrl-C stops only the waiting, never the run.

## Flags

```text
      --progress           Write progress as one JSON event per change on stderr, for programs
      --timeout duration   Stop waiting after this long, such as 10m or 2h (default 30m0s)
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
sitechorus jobs wait <id> [--timeout <duration>] [--progress]
```

## Examples

```
sitechorus jobs wait 01JD5A3C9X0000000000000000
sitechorus jobs wait 01JD5A3C9X0000000000000000 --timeout 2h --progress --json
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

- sitechorus jobs show
- sitechorus jobs retry
