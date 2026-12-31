# sitechorus seo images

List the images of a language's pages that lack an alt text or a version

Check the images a language's own published pages and posts show: which have no alt text in the language, and which have an image version in another language but not in this one. It counts every image, and lists only the images with something missing, by ID: the state of the alt text (in this language, only in the main language, or none) and of the version. SiteChorus cannot see words inside an image, so a missing version is the gap it can name; whether an image needs one is the person's call.

It checks alt texts and versions only, so its counts can differ from the images that need texts in `sitechorus status` and `sitechorus coverage`, which count every text of an image (alt text, caption, title and description). Fill missing texts with `sitechorus translate --kind media`, and set a version with `sitechorus media set-version`.

It only reads; nothing changes. --json keeps the site's shape: {edition, images, alt_missing, version_missing, sentence, items: [{id, title, alt, version, version_missing}], next_cursor}. --all reads every page, joins their items, keeps the counts and the sentence, and ends with next_cursor null. A language that does not exist exits 5.

## Flags

```text
      --all              Read every page and join the items
      --cursor string    Start after this next_cursor of an earlier page
      --edition string   The language whose pages are checked (required)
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
sitechorus seo images --edition <edition> [--limit <n>] [--cursor <cursor>] [--all]
```

## Examples

```
sitechorus seo images --edition de
sitechorus seo images --edition de --all --json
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

- sitechorus seo links
- sitechorus media versions
- sitechorus translate
