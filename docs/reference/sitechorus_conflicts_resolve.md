# sitechorus conflicts resolve

Settle one decision

Settle the decision about one part of the translation in --edition:

--keep keeps the hand-edited text and accepts the original as it is now; for a part removed from the original, the text stays in the translation and is no longer tracked.

--text (or --text-file, - for standard input) saves new text for the part, keeping the original's markers.

--take replaces the part with a fresh translation from a source, as a run of one part; the hand-edited text stays until the new text is applied. Without --source the site uses the source that last updated the translation. For a part the original no longer has, --take removes it from the translation, with no source and no estimate.

--keep and --text leave the part locked as edited by hand, so no update replaces it; when the original changes this part again, it needs a decision again. The output is the site's own account of what was done and what the next change of the original does to the part. The answer, the dry run included, also says where the translation then stands, in its summary and in status, needs_update and conflicts; a --take that starts a run answers with its estimate and its run instead. --json prints the site's answer, with part_state, locked and next_change.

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
      --edition string            The language of the translation (required)
      --idempotency-key string    Key that makes a retried change apply only once (default: a new key)
      --keep                      Keep the hand-edited text
      --part string               The key of the part (required)
      --progress                  Write progress as one JSON event per change on stderr, for programs
      --source string             With --take: the source to use (default: the one that last updated the translation)
      --take                      Replace the part with a fresh translation; removes a part the original no longer has
      --text string               Save this new text for the part
      --text-file string          Save the text in this file, or - for standard input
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
sitechorus conflicts resolve <id> --edition <edition> --part <key> --keep|--text <text>|--text-file <file>|--take
```

## Examples

```
sitechorus conflicts resolve 40 --edition de --part blocks/3/p --keep
sitechorus conflicts resolve 40 --edition de --part blocks/3/p --text 'Gib jeder Pflanze täglich zwei Liter.'
sitechorus conflicts resolve 40 --edition de --part blocks/3/p --take --source wordpress-ai --dry-run
sitechorus conflicts resolve 40 --edition de --part blocks/9/p --take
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

- sitechorus conflicts list
- sitechorus diff
