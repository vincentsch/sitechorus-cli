# sitechorus editions update

Change an edition

Change an edition's fields. Only the flags you give are sent; everything else stays as it is. The ID never changes.

--prefix, --domain and --root set the address and exclude each other. --fallback-edition= with an empty value removes the fallback.

--content-policy says what the language's pages show where a page has no version in it: hide ("Leave it out", the default: its lists and menus show only its own pages), fallback (the version in its fallback language, or else in the main language, which search engines are asked not to index), or market_pages, only for a language with market details (`sitechorus editions market set`): the chosen kinds of pages of the language it falls back to, at its own address and with its own details, which search engines index there. Choose the kinds with `sitechorus settings set market_page_post_types`. A change of the policy changes what visitors see, so show its dry run to the person first; `sitechorus status` says the policy of each language in a sentence (content_policy_text).

Where the readers of a language live, how measurements are given and how facts that hold in one country are handled are part of its translation notes, not of the edition: set them with `sitechorus settings set translation_notes --edition <id>`, such as `sitechorus settings set translation_notes --edition de --readers Austria --dry-run`. The words of the language's addresses are set with `sitechorus settings set bases --edition <id>`.

## Flags

```text
      --content-policy string     What the edition shows where a page has no version in it: hide, fallback or market_pages
      --direction string          Text direction: ltr or rtl
      --domain string             Serve the edition on this domain, such as de.example.com
      --fallback-edition string   Edition to show when content is missing; --fallback-edition= clears it
      --idempotency-key string    Key that makes a retried change apply only once (default: a new key)
      --language string           Language tag (BCP 47), such as de or pt-BR
      --locale string             WordPress locale, such as de_DE
      --name string               Name of the edition, such as German
      --native-name string        Name in the language itself, such as Deutsch
      --prefix string             Serve the edition under this path prefix, such as de for /de/
      --root                      Serve the edition at the site's own address (main edition only)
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
sitechorus editions update <id>
```

## Examples

```
sitechorus editions update de --name Deutsch --dry-run
sitechorus editions update de --prefix deutsch
sitechorus editions update de-at --fallback-edition=
sitechorus editions update de-at --content-policy market_pages --dry-run
sitechorus settings set translation_notes --edition de --readers Austria --dry-run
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

- sitechorus editions show
- sitechorus editions create
