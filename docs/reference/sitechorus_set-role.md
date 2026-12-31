# sitechorus set-role

Make a version an adapted version, or keep a post only in its own language

Change the role of a page or post:

  adaptation   A version becomes an adapted version: a version written for its language's readers, such as German (Austria), that no run or automatic update writes. Changes of the page it was made from still show on What changed (`sitechorus diff`).
  translation  An adapted version becomes a translation again, which runs and automatic updates update; parts edited by hand stay as they are.
  market_only  A post without versions is kept only in its own language: no language gets a version or a market page of it, and runs leave it out.
  none         Takes market_only back.

A version made from another post can be an adapted version or a translation; only a post without versions can be kept in its own language, so unlink its versions first. Categories, tags and other terms have no roles. The site refuses what does not fit, with its reason.

--dry-run prints the site's sentence and changes nothing; the real call prints what it did. --json prints the site's answer: {action, dry_run, changed, object, edition, role, previous_role, status, summary}.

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
sitechorus set-role <id> <translation|adaptation|market_only|none>
```

## Examples

```
sitechorus set-role 98 adaptation --dry-run
sitechorus set-role 98 translation --dry-run
sitechorus set-role 120 market_only --dry-run
sitechorus set-role 120 none --json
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

- sitechorus content show
- sitechorus translations add
- sitechorus diff
