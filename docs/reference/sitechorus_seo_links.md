# sitechorus seo links

Show where the links in a language's pages lead

Count the links to pages of this site in a language's published pages and posts (their content, excerpts and translated custom fields), and where they lead: to pages in the language itself, to pages in another language that have a version in it, to pages without such a version, to other addresses of the site (such as archives or files), and links not checked yet. A link to a page that has a version in the language leads its visitors to that version when the page is served; the stored text keeps the address as it was written. So the parts you fetch and send keep the original's addresses: never change a link in a translation to point to a translated page.

It only reads; nothing changes. --json prints the site's answer: {edition, links, own_language, mapped, other_language, other_addresses, not_checked, sentence}. A language that does not exist exits 5.

## Flags

```text
      --edition string   The language whose pages are checked (required)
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
sitechorus seo links --edition <edition>
```

## Examples

```
sitechorus seo links --edition de
sitechorus seo links --edition de --json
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

- sitechorus seo images
- sitechorus seo check
