# sitechorus jobs retry

Start a new run for the failed items of a run

Start a new run for exactly the failed items of a run, with the same source and status for new translations unless --source, --draft or --publish change them. Items that succeeded are never repeated, and the old run stays as it was. A run without failed items needs no retry.

A source may cost money: WordPress AI spends the site's own AI key, DeepL counts characters against the site's DeepL plan, and others charge credits. Every run first gets an estimate (pages, words, parts, the characters for DeepL, and the cost when the source names one), and the run starts only after a confirmation:

- A free source starts at once, and so does every source for an update none of whose texts changed, which costs nothing.
- A paid source asks on a terminal, or needs --yes. Under --no-prompt, --json or without a terminal it stops with exit 1 and starts nothing.
- --dry-run shows the estimate and the command that starts the run. When the site kept the estimate (for one hour: every estimate of `translate` and `jobs retry`, and a paid source's dry run of one page), that command carries --confirm-estimate <id> --yes and starts exactly that run. A dry run queues no work and changes no content.
- --confirm-estimate <id> starts exactly that estimate and never makes a new one. It still needs --yes or a yes at the question. Repeating it with the same --idempotency-key reports the run already started, so a retry after a network error is safe.
- When there is nothing to translate, because nothing matches the selection, the page needs no update, or everything a confirmed estimate covered was done since, no run starts. The command says so, asks nothing and exits 0, also with --wait.

The command returns at once with the run's ID. --wait follows the run to its end, also while it is paused because its source cannot translate right now, and exits 1 when items failed, the run was stopped or the --timeout passed (default 30m).

## Flags

```text
      --confirm-estimate string   Start exactly the run of this estimate ID, which a dry run printed
      --draft                     Create new translations as drafts
      --idempotency-key string    Key that makes a retried change apply only once (default: a new key)
      --progress                  Write progress as one JSON event per change on stderr, for programs
      --publish                   Publish new translations (the site's default for sources that translate)
      --source string             Use this source instead of the run's
      --timeout duration          Stop waiting after this long, such as 10m or 2h (default 30m0s)
      --wait                      Follow the run until it ends; exit 1 if items failed
      --yes                       Confirm the estimate without asking; needed for paid sources when sitechorus cannot ask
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
sitechorus jobs retry <id> [--source <source>] [--draft|--publish]
```

## Examples

```
sitechorus jobs retry 01JD5A3C9X0000000000000000 --dry-run
sitechorus jobs retry 01JD5A3C9X0000000000000000 --yes --wait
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

- sitechorus jobs show
- sitechorus translate
