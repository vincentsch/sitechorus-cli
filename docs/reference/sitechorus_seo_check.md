# sitechorus seo check

Show what search engines may get wrong

Show the site's last SEO check: what search engines may get wrong about its languages, from what SiteChorus, WordPress and the active SEO plugin store. It prints the site's sentence first, such as "Checked today at 09:14: 2 problems, 3 to look at.", then each finding with its next step. Before the first check it prints only "SiteChorus has not checked this site yet.", which does not mean that nothing is wrong. While a check is queued or running, and after one stopped before it was done, it shows the findings of the check before.

Each finding has a kind, in the words of the site's screen: a problem (search engines get something wrong now), worth a look (they likely do, or a part of the site is left out) or good to know (often on purpose, such as a language that is still hidden). It names its language, or the whole site, says what was found, lists the pages, terms or images it is about (at most 20), and gives one next step: a sitechorus command, a command for the server's command line (On the server: wp …) or a page in wp-admin (In wp-admin: <address>).

It only reads; nothing changes, and no check starts. The site checks once a day by itself; `sitechorus seo check-again` starts a check now, such as after a repair, and --wait follows it. --json prints the site's answer: {status, checked_at, started_at, progress, sentence, counts, findings, next_step}; findings is null before the first check.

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
sitechorus seo check
```

## Examples

```
sitechorus seo check
sitechorus seo check --json
sitechorus seo check-again --wait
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

- sitechorus seo check-again
- sitechorus status
