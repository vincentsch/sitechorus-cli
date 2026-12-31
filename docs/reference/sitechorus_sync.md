# sitechorus sync

Update a translation now, or apply or drop a pending update

--update translates what changed in the original into the translation now, as a run of one page with a source. Without --source the site uses the source that last updated the translation, and asks for one when that was a person or an agent.

It also carries over what the original removed, moved or changed outside its texts, such as a link's address, an image or the layout. When nothing else changed (`sitechorus diff` says so), nothing has to be translated, so the update costs nothing and needs neither a source nor a confirmation.

A source may cost money: WordPress AI spends the site's own AI key, DeepL counts characters against the site's DeepL plan, and others charge credits. Every run first gets an estimate (pages, words, parts, the characters for DeepL, and the cost when the source names one), and the run starts only after a confirmation:

- A free source starts at once, and so does every source for an update none of whose texts changed, which costs nothing.
- A paid source asks on a terminal, or needs --yes. Under --no-prompt, --json or without a terminal it stops with exit 1 and starts nothing.
- --dry-run shows the estimate and the command that starts the run. When the site kept the estimate (for one hour: every estimate of `translate` and `jobs retry`, and a paid source's dry run of one page), that command carries --confirm-estimate <id> --yes and starts exactly that run. A dry run queues no work and changes no content.
- --confirm-estimate <id> starts exactly that estimate and never makes a new one. It still needs --yes or a yes at the question. Repeating it with the same --idempotency-key reports the run already started, so a retry after a network error is safe.
- When there is nothing to translate, because nothing matches the selection, the page needs no update, or everything a confirmed estimate covered was done since, no run starts. The command says so, asks nothing and exits 0, also with --wait.

The command returns at once with the run's ID. --wait follows the run to its end, also while it is paused because its source cannot translate right now, and exits 1 when items failed, the run was stopped or the --timeout passed (default 30m).

A translation run may also prepare an update without applying it, when the language's update rule keeps published translations unchanged. Apply that pending update with --apply-pending, or drop it with --discard-pending. `sitechorus diff` shows when one is waiting.

## Flags

```text
      --apply-pending             Apply the pending update
      --confirm-estimate string   Start exactly the run of this estimate ID, which a dry run printed
      --discard-pending           Drop the pending update
      --edition string            The language of the translation (required)
      --idempotency-key string    Key that makes a retried change apply only once (default: a new key)
      --progress                  Write progress as one JSON event per change on stderr, for programs
      --source string             With --update: the source to use (default: the one that last updated the translation)
      --timeout duration          Stop waiting after this long, such as 10m or 2h (default 30m0s)
      --update                    Translate what changed in the original now, with a source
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
sitechorus sync <id> --edition <edition> --update|--apply-pending|--discard-pending
```

## Examples

```
sitechorus sync 44 --edition de --update --dry-run
sitechorus sync 44 --edition de --update --source wordpress-ai --yes --wait
sitechorus sync 44 --edition de --apply-pending
sitechorus sync 44 --edition de --discard-pending --dry-run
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

- sitechorus diff
- sitechorus mark-up-to-date
- sitechorus jobs wait
