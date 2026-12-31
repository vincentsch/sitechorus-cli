# sitechorus content list

List posts and terms with their translation state

List the site's posts and terms of translated types: posts first, then terms, each by ID.

--edition alone lists the content whose own language is that edition: `--edition de` lists the German posts and terms.

--edition with --status answers a different question. Here --edition names the target language: the list shows the originals (and content that is not linked yet) whose translation into that edition has the status missing, outdated, draft, unknown_baseline (Not checked yet), up_to_date, left_untranslated or market_page. --status any lists every original not written in that language, whatever the status of its version there, and the unlinked items written in the language itself. `--edition de --status missing` lists everything that has no German translation yet. A --status always needs --edition.

--status market_page lists the pages a market language shows from its fallback language, with the address each has there.

--kind is post or term. --type narrows to a post type, or with --kind term to a taxonomy. --modified-after (ISO 8601) applies to posts only. --source-edition keeps the content whose original is in one of the named languages, such as en or de,en.

People see a table with each item's POST STATUS, WordPress's status of a post (publish, draft, pending, private or future; - for terms), which --json has in post_status. Runs selected with --status translate published originals only, so with --status a sentence after the table says how many of the listed originals are not published; post IDs or `sitechorus translate --all` include them.

## Flags

```text
      --all                     Read every page and join the items
      --cursor string           Start after this next_cursor of an earlier page
      --edition string          Content in this edition; with --status, the target edition of the translations
      --kind string             Only posts (post) or only terms (term)
      --limit int               Items per page, at most 200
      --modified-after string   Only posts changed after this time (ISO 8601)
      --search string           Only content whose title or name contains this text
      --source-edition string   Only content whose original is in these languages, comma-separated
      --status string           Originals by the status of their translation into --edition: missing, outdated, draft, unknown_baseline (Not checked yet), up_to_date, left_untranslated, market_page or any
      --type string             Only this post type, or this taxonomy with --kind term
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
sitechorus content list
```

## Examples

```
sitechorus content list --edition de --status missing
sitechorus content list --edition de
sitechorus content list --kind term --type category --json
sitechorus content list --search bread --all --json
sitechorus content list --edition de-at --status market_page --all --json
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

- sitechorus content show
- sitechorus translations link
