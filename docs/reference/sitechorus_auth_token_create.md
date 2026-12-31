# sitechorus auth token create

Create a personal access token for CI and scripts

Create a personal access token on the site for CI and scripts, which cannot keep a login that renews itself. Use it with SITECHORUS_SITE_URL and SITECHORUS_TOKEN.

The token is shown once, in this command's output only, and the site never shows it again, so store it right away. This is the only command that prints a token. Creating one needs the manage scope.

A coding agent gives the new token to the person in its reply, with the advice to store it as a secret such as a CI secret, and never writes it to a file or a log. To show that it works, use it only through SITECHORUS_TOKEN. This command takes no --idempotency-key: a repeat makes a second token. List the tokens with `sitechorus auth token list` and revoke one with `sitechorus auth token revoke <id>`.

What each scope allows:

- read reads everything SiteChorus shows (languages, content and its translation state, parts and what changed, coverage and status, runs and estimates, sources with this month's spending, theme and plugin texts and the scan's state, menus, site texts, media texts, the language switcher's placement, what a page tells search engines, the SEO check's findings, settings without secrets, imports, activity and your own connections) and changes nothing.
- write changes translations without a translation source: sends parts, copies a page, links and unlinks, moves an unlinked page or term to another language, leaves an original untranslated, marks as up to date, settles a decision with keep or text, applies or discards a waiting update, translates menus, site texts, media texts and theme and plugin texts, and ends your own connections. It never starts a run and never spends money.
- translate starts, estimates, cancels and retries runs with any source, including paid ones, still bound by an estimate the person approved and by the monthly cap, and reads the UnSpar team's balance. Translating one page with a source, updating it with a source and settling a decision with take are runs too. Also starts the SEO check, which is free and changes nothing on the site.
- manage covers languages (add, change, launch, hide, reorder and delete) and their market details, settings, translation sources (change, test, add, replace or remove the DeepL key, and connect and disconnect UnSpar), the strings scan, the switcher's placement, imports, the export of what SiteChorus knows about your content, personal access tokens and every connected tool.

A token never does more than the WordPress role of the person who creates it allows.

## Flags

```text
      --expires-in-days int   Days until the token expires, 1 to 365 (default 90)
      --name string           A name to recognise the token by, such as "Deploy script" (required)
      --scopes string         Scopes of the token, as a comma list of read, write, translate and manage (default "read")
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
sitechorus auth token create
```

## Examples

```
sitechorus auth token create --name deploy
sitechorus auth token create --name ci --scopes read,write --expires-in-days 30 --json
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

## Related commands

- sitechorus auth token list
- sitechorus auth status
