# sitechorus

`sitechorus` is the command-line tool for SiteChorus, the free WordPress
plugin for multilingual sites. It controls your sites through the plugin's
own API, from the terminal or through an AI coding agent such as Claude Code
or Codex.

sitechorus is young: 0.1.0 is its first version, and until 1.0 a release may
still change commands and fields. The [changelog](CHANGELOG.md) names every
such change.

[Website](https://www.sitechorus.com) · [Quickstart](docs/quickstart.md) · [Command reference](docs/reference/index.md) · [Agents](docs/agents.md) · [Skill file](.agents/skills/sitechorus/SKILL.md) · [AGENTS.md](AGENTS.md)

## A short session

Log in once through your browser, then add a language, see what still needs
translating and link a post with its translation. Adding a language needs
the `manage` permission, which a login asks for only when you name it:

```console
$ sitechorus login example.com --scope read,write,translate,manage
Approve this login in your browser:
  https://example.com/wp-admin/admin.php?page=sitechorus-connect&user_code=WDJB-MJHT
  Code: WDJB-MJHT
The code works until 10:42, about 10 minutes.
Logged in to Example Site (https://example.com) as Vincent. Scopes: read, write, translate, manage.
$ sitechorus editions create de --language de --locale de_DE --name German
Created German (de). It is hidden until you launch it.
$ sitechorus editions launch de
German (de) is now live.
$ sitechorus content list --edition de --status missing --kind post
ID  KIND  TYPE  TITLE                          EDITION  STATUS
4   post  post  Rye bread with a slow starter  en       missing
5   post  post  Plum cake for a rainy Sunday   en       missing
$ sitechorus translations link post 4 13:de
Linked 2 posts: 4 (en, original), 13 (de).
Moved post 13 from en to de.
```

[docs/quickstart.md](docs/quickstart.md) walks through this session step by
step.

Every command prints readable output for people and stable JSON with
`--json`. Every change can be previewed with `--dry-run`, and deleting a
language or unlinking a translation asks first. Exit codes say what went
wrong: 1 for a bad request, 2 for a problem on the site or the network, 3
when you need to log in, 4 when you lack permission, 5 when something does
not exist, and 6 when the site asks you to slow down.

Log in to as many sites as you like and switch with `--site` or
`sitechorus sites use`. For CI and scripts, use a personal access token in
`SITECHORUS_TOKEN` with `SITECHORUS_SITE_URL`. [docs/auth.md](docs/auth.md)
explains logins, sites, tokens and `sitechorus doctor`.

## Install

On Linux and macOS (13 or later):

```sh
curl -fsSL https://www.sitechorus.com/cli/install.sh | sh
```

The script downloads the program for your computer from the
[GitHub releases](https://github.com/vincentsch/sitechorus-cli/releases),
compares its checksum and puts it into `~/.local/bin`;
`SITECHORUS_INSTALL_DIR` names another folder. When something fails, the
sitechorus you had stays as it was.

On Windows, download the `.zip` for your computer from the
[GitHub releases](https://github.com/vincentsch/sitechorus-cli/releases),
compare what `Get-FileHash <file>` prints with the line in `SHA256SUMS`
there, and put `sitechorus.exe` into a folder on your `PATH`.

Releases are built for x86-64 (`amd64`) and ARM (`arm64`) computers. Every
archive also holds the skill file for coding agents and the licenses of the
software inside the program.

### Update or go back

`sitechorus update --check` says whether a newer version exists and prints
the command that installs it. It never replaces sitechorus, and sitechorus
never looks for updates on its own.

To go back to an older version, name it:

```sh
curl -fsSL https://www.sitechorus.com/cli/install.sh | INSTALL_VERSION=0.1.0 sh
```

### Remove it

```sh
sitechorus logout              # ends the login on the site; add --site <name> for each other site
rm ~/.local/bin/sitechorus
```

Your saved sites and logins are in `~/.config/sitechorus` on Linux,
`~/Library/Application Support/sitechorus` on macOS and
`%AppData%\sitechorus` on Windows. Delete that folder too when you do not
need them any more.

### Build it from source

While the releases page lists no version yet, or when you prefer it, build
sitechorus yourself. You need Go (the version in [go.mod](go.mod); with
`GOTOOLCHAIN=auto` Go downloads it for you):

```sh
git clone https://github.com/vincentsch/sitechorus-cli
cd sitechorus-cli
make build
./bin/sitechorus version
```

## Use it with a coding agent

Give the agent the skill file
[`.agents/skills/sitechorus/SKILL.md`](.agents/skills/sitechorus/SKILL.md),
or add sitechorus as MCP tools:

```sh
claude mcp add sitechorus -- sitechorus mcp serve
codex mcp add sitechorus -- sitechorus mcp serve
```

[docs/agents.md](docs/agents.md) shows the setup and what the agent does.

## More

- [Quickstart](docs/quickstart.md): install, log in, add a language, link translations, the SEO check and the export
- [Command reference](docs/reference/index.md)
- [Logging in](docs/auth.md): sites, scopes, CI tokens and `doctor`
- [docs/agents.md](docs/agents.md): set up a coding agent, with the skill file or the MCP server
- [AGENTS.md](AGENTS.md): how a coding agent sets up and uses sitechorus
- [CONTRIBUTING.md](CONTRIBUTING.md): checks, the fake site and the conformance check
- [SECURITY.md](SECURITY.md): where credentials live and how to report a problem

MIT License, see [LICENSE](LICENSE). The licenses of the software inside the
program are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
