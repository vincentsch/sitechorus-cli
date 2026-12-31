# sitechorus editions create

Add an edition

Add an edition. --language, --locale and --name are required. New editions start hidden; launch them with `sitechorus editions launch <id>`.

The ID is lowercase letters and digits with at least one letter, optionally joined by hyphens, and at most 20 characters, such as de or de-at; all, none and default are reserved. The site checks it and explains a refusal (sitechorus_invalid_edition_id). Without --prefix or --domain the edition is served at the prefix of its ID, for example /de/. Whether a prefix or domain is allowed is up to the site, which explains a refusal.

## Flags

```text
      --direction string          Text direction: ltr or rtl
      --domain string             Serve the edition on this domain, such as de.example.com
      --fallback-edition string   Edition to show when content is missing; --fallback-edition= clears it
      --idempotency-key string    Key that makes a retried change apply only once (default: a new key)
      --language string           Language tag (BCP 47), such as de or pt-BR
      --locale string             WordPress locale, such as de_DE
      --name string               Name of the edition, such as German
      --native-name string        Name in the language itself, such as Deutsch
      --prefix string             Serve the edition under this path prefix, such as de for /de/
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
sitechorus editions create <id>
```

## Examples

```
sitechorus editions create de --language de --locale de_DE --name German
sitechorus editions create fr --language fr --locale fr_FR --name French --native-name Français --dry-run
sitechorus editions create pt-br --language pt-BR --locale pt_BR --name "Portuguese (Brazil)" --prefix br --fallback-edition pt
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

- sitechorus editions launch
- sitechorus editions update
