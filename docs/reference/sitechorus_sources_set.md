# sitechorus sources set

Change a source's monthly cap, settings or key

Change a source's monthly cap, in the source's unit (words for WordPress AI, which runs with the site's own AI provider and reports no price; characters for DeepL, which counts them against the site's DeepL plan; credits for UnSpar), or `none` for no cap. A run that would pass the cap does not start.

--set field=value changes a setting (field:=JSON for numbers and other JSON values), such as UnSpar's quality=economy|standard, or auto_update:=true to let the source update its translations by itself.

--secret api_key reads a key from standard input without showing it: DeepL's API key, Free (ending in :fx) or paid, or UnSpar's team API key. The key never appears in the output, an error or the activity log. With --dry-run the site checks only the key's form and contacts nobody; without it, DeepL checks the key first, and the site saves it only when DeepL accepts it. A key never goes on the command line: --set api_key=… is refused before anything is sent. --remove-key, used on its own, removes DeepL's key from the site; the glossaries SiteChorus made in your DeepL account and the translations already in the site stay. UnSpar is disconnected in the site instead.

People see the site's sentences, one per setting that changed or on a dry run would change, such as "Would save the DeepL key ending in 3f9a." or "Set the monthly cap of DeepL to 100,000 characters."; --json prints the site's answer, whose fields names those settings.

## Flags

```text
      --cap string               Monthly cap in the source's unit, or none
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --remove-key               Remove DeepL's key from the site
      --secret string            Read this secret setting, such as api_key, from standard input
      --set stringArray          A setting as field=value, or field:=JSON (repeatable)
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
sitechorus sources set <id> [--cap <n>|none] [--set <field>=<value>]... [--secret <field>] [--remove-key]
```

## Examples

```
sitechorus sources set wordpress-ai --cap 50000
sitechorus sources set wordpress-ai --cap none --dry-run
sitechorus sources set deepl --secret api_key --dry-run < deepl-key.txt
sitechorus sources set deepl --secret api_key < deepl-key.txt
sitechorus sources set deepl --cap 100000
sitechorus sources set deepl --remove-key --dry-run
sitechorus sources set unspar --set quality=standard
sitechorus sources set unspar --secret api_key < unspar-key.txt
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

- sitechorus sources show
- sitechorus sources test
