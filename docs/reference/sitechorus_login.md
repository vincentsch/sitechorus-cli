# sitechorus login

Log in to a site through your browser

Log in to a WordPress site with SiteChorus. sitechorus shows an address and a code; open the address, check the code and approve the login in wp-admin. sitechorus waits for the approval and saves the login, so later commands work without another login.

Each login is saved as a site named after its address (example.com becomes example-com); --name picks another name. The first login becomes the current site; --use makes a later one current. Without an address, sitechorus logs in again to the current site.

The address carries the code, so it opens the approval with the code filled in; the code is printed on its own line too, for the person to compare, followed by the time until which the code works (about 10 minutes on most sites). They go to standard error, also with --json, so a coding agent can pass them on to its person while the command waits. Without --no-browser and --no-prompt the browser opens by itself.

A login asks for read, write and translate. Managing languages and their market details, translation sources, settings, imports and tokens needs manage as well, and so does the export: add --scope read,write,translate,manage.

## Flags

```text
      --force          Replace an existing login without asking
      --name string    Name for the saved site (default: from the address, such as example-com)
      --no-browser     Do not open the browser; only show the address and code
      --scope string   Scopes to ask for, as a comma list of read, write, translate and manage; manage covers languages and their market details, translation sources, settings, imports, the export and tokens (default "read,write,translate")
      --use            Make this site the current site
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
sitechorus login [url]
```

## Examples

```
sitechorus login example.com
sitechorus login example.com --scope read,write,translate,manage
sitechorus login https://example.com --scope read,write --name shop
sitechorus login example.com --no-browser --json
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Preview changes

This command makes changes. Use `--dry-run` to see what would change without changing anything.

## Related commands

- sitechorus whoami
- sitechorus sites list
- sitechorus logout
