# sitechorus editions show

Show one edition

Show an edition's language, locale, names, text direction, address, state, fallback and position. An ID that does not exist exits 5.

Where new pages and posts of the main language are translated into the edition by themselves, it says so in the site's sentence (auto_translate_new); the person turns that on or off on the language's page in WordPress. It also prints the translator lines: the exact English lines every translation source gets for the edition, made from its translation notes (form of address, where the readers live, measurements, facts that hold in one country, instructions). Follow them when you translate the edition's parts yourself. Change the reader choices with `sitechorus settings set translation_notes --edition <id>`. --json passes the site's answer through, with auto_translate_new and translator_lines.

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
sitechorus editions show <id>
```

## Examples

```
sitechorus editions show de
sitechorus editions show de --json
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

- sitechorus editions list
- sitechorus editions update
