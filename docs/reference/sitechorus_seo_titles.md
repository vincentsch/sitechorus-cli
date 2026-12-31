# sitechorus seo titles

List the titles several of a language's pages share

Find the titles that more than one of a language's own published pages and posts use: for the main language its originals, for the others their translations and the posts written in them. Search engines may take such pages for duplicates. Titles are compared trimmed and, on WordPress's usual database settings, without regard to case. Each title shows how many pages use it and whether the originals differ: yes when at least two of its pages come from originals with different titles, so a translation lost a difference. Under each title come its pages, by ID and type, with the title of their original, or no original for a page that is an original itself or has none. An original the login may not read keeps its ID and has no title (null in --json); it shows as (from an original you may not read).

It only reads; nothing changes. Change a title by translating the page again or editing it in WordPress. --json keeps the site's shape: {edition, titles, pages, sentence, items: [{title, originals_differ, pages: [{id, type, title, url, original}]}], next_cursor}. --all reads every page, joins their items, keeps the counts and the sentence, and ends with next_cursor null. A language that does not exist exits 5.

## Flags

```text
      --all              Read every page and join the items
      --cursor string    Start after this next_cursor of an earlier page
      --edition string   The language whose pages are compared (required)
      --limit int        Items per page, at most 200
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
sitechorus seo titles --edition <edition> [--limit <n>] [--cursor <cursor>] [--all]
```

## Examples

```
sitechorus seo titles --edition de
sitechorus seo titles --edition de --all --json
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

- sitechorus seo check
- sitechorus content show
