# Changelog

## 0.1.0 - 2026-12-31

The first public release. `sitechorus` is the command-line tool for
SiteChorus, the free WordPress plugin for multilingual sites.

### What it does

- Manages languages, translations, menus, theme and plugin texts, images,
  markets and settings of your sites, through the plugin's own API and with
  the permissions of your WordPress user.
- Fetches the parts of a page that need translating and sends your
  translation back, or starts runs with the site's translation sources.
- Checks what search engines may get wrong, imports from Polylang, and
  exports what SiteChorus knows about a site.
- Works with coding agents: `--json` on every command, a skill file, and an
  MCP server with 21 tools.
- Shows what a change would do with `--dry-run`. A run that costs money
  starts only from an estimate you saw.

### What it needs

- A WordPress site with SiteChorus 0.1.0.
- Linux, macOS 13 or later, or Windows, on an x86-64 or ARM computer.

### Your logins and data

- You approve a login in your browser; sitechorus never sees your password.
  Its tokens stay in a file only you can read, and `sitechorus logout` ends
  the login on the site too.
- sitechorus talks only to your sites, and to sitechorus.com when you run
  `sitechorus update --check`. It collects nothing about you.

### Limits

- It was checked against WordPress sites on Linux only. On macOS and
  Windows, only its automated tests run, and the programs are not signed.
- The MCP server has no tools for markets, the SEO check or the export.
- Until 1.0, a release may change commands and fields.
