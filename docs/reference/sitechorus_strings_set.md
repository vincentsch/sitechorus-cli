# sitechorus strings set

Store the translation of one text

Store the text you give as the translation of one theme or plugin text in one language. It translates nothing itself; `sitechorus strings list` shows the IDs and the texts.

Give the translation with --text, or for a text with plural forms with --plural once per form, in the language's order of forms: a text whose forms is above 1 needs exactly that many. context is the text's gettext context, which says what it is, such as "Button text". plural is the plural original of a text with plural forms, such as "%s posts" next to "%s post", and null for other texts. forms is how many texts its translation has: 1, or the number of plural forms of the language, such as 2 for German and English. The site refuses a --text for a text with plural forms, and the error's next step names --plural that many times; it refuses a wrong number of forms too.

People see the site's own account of the change, such as whether visitors of the language see the text yet. --json prints the site's answer: {action, dry_run, changed, string, files, summary}.

## Flags

```text
      --edition string           The language of the translation
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --plural stringArray       One translated text per plural form, in the language's order (repeatable)
      --text string              The translated text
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
sitechorus strings set <id> --edition <id> (--text <text> | --plural <text>...)
```

## Examples

```
sitechorus strings set 101 --edition de --text Weiterlesen
sitechorus strings set 101 --edition de --text Weiterlesen --dry-run
sitechorus strings set 105 --edition de --plural "%s Kommentar" --plural "%s Kommentare"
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

- sitechorus strings list
