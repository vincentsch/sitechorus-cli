# sitechorus sources test

Check that a source works

Check a source with a real call to its provider, and print what the site says. The site keeps the result as the source's ready state. WordPress AI runs the text-generation check and sends a tiny prompt, which a paid AI provider may count. DeepL reads the plan's use and its languages with the saved key, which uses no characters. UnSpar reads its account. This is the one call that reaches a provider without an estimate, so it says so first.

--dry-run asks the site what it would do and makes no provider call. The command exits 1 with code cli_source_not_ready when the source does not work, with the site's next step.

## Flags

```text
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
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
sitechorus sources test <id>
```

## Examples

```
sitechorus sources test wordpress-ai --dry-run
sitechorus sources test wordpress-ai
sitechorus sources test deepl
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

- sitechorus sources list
- sitechorus translate
