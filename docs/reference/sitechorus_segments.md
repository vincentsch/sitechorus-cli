# sitechorus segments

Fetch a page's parts and apply your translations

Translate a page yourself: fetch the parts of its original that need translating, translate each text, and send them back. The site then tracks the translation like any other, so later edits to the original show up as Outdated with exactly the parts that changed.

Inline markup such as a link is a numbered marker in the text (<1>…</1>, <2/>). Every translation must keep each marker of its original exactly once.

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
sitechorus segments
```

## Examples

```
sitechorus segments get 41 --edition en --only changed --json > todo.json
sitechorus segments apply 41 --edition en --file done.json
sitechorus segments get 4,5,6 --edition de --out todo.json
sitechorus segments apply 4,5,6 --edition de --file done.json --status publish --dry-run
```

## Related commands

- sitechorus diff
- sitechorus conflicts list
- sitechorus coverage
