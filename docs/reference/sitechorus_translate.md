# sitechorus translate

Translate many pages in the background with a source

Start a translation run: the site translates the selected pages into each --edition with the --source, in the background.

Select the pages with post IDs, with --status missing, outdated or draft (and exactly one --edition, the target language; --type, --search, --modified-after and --source-edition narrow the list as in `sitechorus content list`), or with --all. --status takes published originals only; post IDs and --all take unpublished ones too. --draft or --publish sets the status of new translations; without them the site's default applies.

Images: a run that translates pages and posts with a source that can fill image texts (IMAGE TEXTS in `sitechorus sources list`) also fills the empty alt text, caption, title and description of the images those pages show, as items of their own in the same estimate. It never changes a text that is already stored. To fill the texts of images on their own, add --kind media with image IDs, or with --status missing and one --edition for the images whose texts are empty in that language; --all, --type, --search, --modified-after, --source-edition and --again do not go with it. A source that cannot fill image texts is refused (sitechorus_media_unsupported). The estimate's sentences name the images and their words, and its outside_coverage the words that coverage does not count.

Translating again: --again translates translations that exist again, every part anew with today's translation notes and glossary, as an update. Parts edited by hand stay as they are unless --include-edited is given (they are then translated again and lose their lock). A part removed by hand never comes back, an address never changes, and the language's update rule decides how the new texts are written. With post IDs it translates those pages and posts again; without IDs it takes every page and post that has a version in the one --edition (--status any), and --status up_to_date, outdated or draft, --type, --search, --modified-after and --source-edition narrow it. The offer to translate a language again in Needs attention selects the same way: `--edition de --again --source-edition en` translates again the German versions of English originals. Translations not checked yet, categories and tags, and pages without a version are skipped with a note. By hand (manual) cannot translate again (sitechorus_again_unsupported).

The run starts only when the site's estimate says that it translates again (operation "again"): a site whose SiteChorus cannot translate again yet ends with cli_feature_unavailable (exit 5), and an estimate made without --again cannot be confirmed with it (exit 1). A run takes at most 500 pairs of a page and a language. For more, list the candidates with `sitechorus content list --edition de --status any --kind post --all --json`, take the IDs whose translations.de.status is up_to_date, outdated or draft, and start runs of at most 500 IDs, each with its own estimate and confirmation.

A source may cost money: WordPress AI spends the site's own AI key, DeepL counts characters against the site's DeepL plan, and others charge credits. Every run first gets an estimate (pages, words, parts, the characters for DeepL, and the cost when the source names one), and the run starts only after a confirmation:

- A free source starts at once, and so does every source for an update none of whose texts changed, which costs nothing.
- A paid source asks on a terminal, or needs --yes. Under --no-prompt, --json or without a terminal it stops with exit 1 and starts nothing.
- --dry-run shows the estimate and the command that starts the run. When the site kept the estimate (for one hour: every estimate of `translate` and `jobs retry`, and a paid source's dry run of one page), that command carries --confirm-estimate <id> --yes and starts exactly that run. A dry run queues no work and changes no content.
- --confirm-estimate <id> starts exactly that estimate and never makes a new one. It still needs --yes or a yes at the question. Repeating it with the same --idempotency-key reports the run already started, so a retry after a network error is safe.
- When there is nothing to translate, because nothing matches the selection, the page needs no update, or everything a confirmed estimate covered was done since, no run starts. The command says so, asks nothing and exits 0, also with --wait.

The command returns at once with the run's ID. --wait follows the run to its end, also while it is paused because its source cannot translate right now, and exits 1 when items failed, the run was stopped or the --timeout passed (default 30m).

A large run stays one run: one estimate, one confirmation, one cost and one progress in `sitechorus jobs wait`, however many requests it sends to UnSpar. Its estimate can take a few minutes; sitechorus waits up to 5 minutes for it and sends it only once. A page too large for UnSpar is left out, with a note in the estimate's left_out. A request UnSpar refuses while the run works fails its items and charges nothing; `sitechorus jobs retry` estimates them again.

One run takes at most 500 pairs of a page and a language. The site refuses a larger selection before anything is priced (sitechorus_selection_too_large): narrow it with --type, --search, --modified-after or post IDs, or split it into several runs, each with its own estimate.

## Flags

```text
      --again                     Translate translations that exist again, keeping the parts edited by hand
      --all                       Every page, post, category and tag, also site parts and unpublished originals, which coverage leaves out
      --confirm-estimate string   Start exactly the run of this estimate ID, which a dry run printed
      --draft                     Create new translations as drafts
      --edition string            The languages to translate into, comma-separated (required)
      --idempotency-key string    Key that makes a retried change apply only once (default: a new key)
      --include-edited            With --again: translate the parts edited by hand again too
      --kind string               media: fill the empty texts of images, selected by image IDs or --status missing
      --modified-after string     With --status: only pages changed after this time (ISO 8601)
      --progress                  Write progress as one JSON event per change on stderr, for programs
      --publish                   Publish new translations (the site's default for sources that translate)
      --search string             With --status: only pages whose title contains this text
      --source string             The translation source, such as wordpress-ai (required)
      --source-edition string     With --status: only pages whose original is in these languages, comma-separated
      --status string             Pages whose translation into --edition is missing, outdated or draft; with --again also any or up_to_date. Takes published originals only, and leaves out site parts, such as templates and menus, unless --type names one
      --timeout duration          Stop waiting after this long, such as 10m or 2h (default 30m0s)
      --type string               With --status: only this post type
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
sitechorus translate [<id>...] --edition <edition>[,<edition>] --source <source> [--status <status>|--all] [--kind media] [--again [--include-edited]]
```

## Examples

```
sitechorus translate --edition fr --status missing --source wordpress-ai --dry-run
sitechorus translate --edition fr --status missing --source wordpress-ai --confirm-estimate 01JD5A3C9X0000000000000000 --yes --idempotency-key translate-fr-missing
sitechorus translate 41 42 --edition fr --source manual --wait
sitechorus translate --all --edition fr,en --source wordpress-ai --yes --wait --json
sitechorus translate --kind media --edition de --status missing --source wordpress-ai --dry-run
sitechorus translate 41 42 --edition de --source wordpress-ai --again --dry-run --json
sitechorus translate --edition de --status outdated --source unspar --again --include-edited --dry-run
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

- sitechorus jobs wait
- sitechorus sources list
- sitechorus segments get
