# sitechorus coverage

Show how much of the site is translated

Show how many originals are up to date, outdated, missing, drafts, not checked yet and waiting for a decision in each language, and how many words are left to translate. Pages and posts are counted apart from categories and tags: each language has a row for each kind (KIND), and --by type has one row per post type and taxonomy instead. Under the table, the site says in a sentence what the rows count: published originals of the types it names, without site parts such as templates and menus. Adding a language's rows together loses the split. A language that shows market pages, the pages of its fallback language at its own addresses, gets a MARKET PAGES column with their number; they add nothing to the words to translate. Below, a second table counts the images per language besides the main one: those with a text in the main language (alt text, caption, title or description), and those of them whose texts have no counterpart in the language yet. `sitechorus translate --kind media --edition <id> --status missing` fills them.

--json passes the site's answer through: {by, items, counted, media}, one item per language and kind (kind is post or term), counted with the post_types, the taxonomies and the sentence, and media with one {edition, images, missing} per language besides the main one (absent when the site's SiteChorus does not count images). --edition keeps only that language's rows and images; the JSON keeps the site's shape with only those.

## Flags

```text
      --by string        One row per edition, or per edition and content type (type) (default "edition")
      --edition string   Only this language's rows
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
sitechorus coverage [--by type] [--edition <edition>]
```

## Examples

```
sitechorus coverage
sitechorus coverage --by type --edition de
sitechorus coverage --json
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

- sitechorus status
- sitechorus content list
