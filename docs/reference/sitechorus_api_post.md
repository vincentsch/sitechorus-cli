# sitechorus api post

Send a POST request to the SiteChorus API

Send a POST request to the SiteChorus API.

Each --field key=value sets a text field in the JSON body; use key:=value for JSON values such as numbers, true or objects. --body gives the whole JSON body (text, @file, or - for standard input); fields are added to it.

With --dry-run the site reports what would happen and changes nothing. Every change carries an idempotency key, so a retried request is only applied once.

## Flags

```text
      --body string              The JSON body: JSON text, @file, or - to read standard input
  -f, --field stringArray        A field as key=value, or key:=JSON for a typed body value (repeatable)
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
sitechorus api post <path>
```

## Examples

```
sitechorus api post /editions --field id=fr --field language=fr --field locale=fr_FR --field name=French --dry-run
sitechorus api post /editions --body @edition.json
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

- sitechorus api get
- sitechorus api patch
