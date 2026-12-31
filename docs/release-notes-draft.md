This is a draft of the release notes for the first public version of sitechorus. It is not published.

# sitechorus, the first version

sitechorus is the command-line tool for SiteChorus, the free WordPress
plugin for multilingual sites. It works through the plugin's own API, so
everything you do with it is what the plugin's screens would do, with the
same rules and the same permissions.

It is for two kinds of users:

- people who like to work in a terminal, on one site or many;
- coding agents, such as Claude Code or Codex, that manage a site for a
  person. Every command answers in JSON with `--json`, every change can be
  checked first with `--dry-run`, and the skill file and the MCP server
  teach an agent the rules.

## Install

On Linux and macOS (13 or later):

```sh
curl -fsSL https://www.sitechorus.com/cli/install.sh | sh
```

The script checks the download against the release's checksum before it
installs anything, and leaves an older sitechorus in place when something
fails. For Windows, download the `.zip` from the GitHub release. All
programs come for x86-64 and ARM computers. The README says how to update,
go back to an older version, remove sitechorus and build it from source.

## What it needs

- A WordPress site with SiteChorus 0.1.0.
- A login. `sitechorus login example.com` opens the site in your browser,
  where you approve the login with your WordPress user; no password goes
  through sitechorus. For CI and scripts, a personal access token in
  `SITECHORUS_TOKEN`, with the site's address in `SITECHORUS_SITE_URL`.

A login can never do more than your WordPress user may do. It asks for
`read`, `write` and `translate`; add `manage` when you change languages or
their market details, settings, translation sources or tokens, or export
what SiteChorus knows about the site.

## What it can do

- **Logging in and several sites.** Log in to as many sites as you like,
  name them, and switch with `--site` or `sitechorus sites use`.
  `sitechorus status` says where a site stands, and `sitechorus doctor`
  explains login and site problems.
- **Languages.** Add a language, keep it hidden while you translate,
  launch it, hide it again, reorder or delete it. Its update rule and its
  content policy say how updates are written and what visitors see where
  a page has no version in the language.
- **Translating yourself.** Fetch the parts of a page that a language
  needs, translate them, and send them back. sitechorus checks the file
  before the site writes anything. Copy a page into a language as a
  draft, link pages you translated by hand, see what changed since a
  translation, and decide what happens with parts someone edited by hand.
- **Runs and sources.** Translate many pages at once with one of the
  site's sources: WordPress AI (the AI provider set up in WordPress, which
  bills by words), DeepL (your own DeepL key, which counts characters
  against your plan) or UnSpar (credits). Every run starts from an
  estimate you saw, follows its progress, and retries only what failed.
- **Theme, plugin, menu and site texts.** Scan the texts of your theme and
  plugins, translate them one by one, also with plural forms, and give
  each language its own menu texts, site title and tagline.
- **Markets.** A language for readers in one country, such as German for
  Austria, gets market details (country, currency, units and extra
  details your theme reads). It can show market pages, pages of the
  language it falls back to at its own address, and you choose which pages
  it leaves out. Adapted versions are written for the market's readers and
  no run changes them; equivalents name a page that stands for another one
  in a language.
- **Search engines.** The SEO check says what search engines may get
  wrong about your languages, each finding with its next step, and checks
  again after a repair. Reports list where a language's links lead, its
  images without alt text or version, and titles several pages share.
  Turn on IndexNow, and choose the default version for search engines
  (x-default).
- **Image versions.** Show another image in a language in place of one
  with words in it, such as a logo or an infographic.
- **Import from Polylang.** Bring the languages and translations of a site
  that used Polylang into SiteChorus, after a preview.
- **The export.** Write what SiteChorus knows about a site's content to one
  JSON file, without keys, tokens or anything about people.
- **Activity.** See who changed what, and choose how long the site keeps
  it.
- **The MCP server and the skill file.** `sitechorus mcp serve` gives
  coding agents the most used commands as 21 tools. The skill file tells
  an agent the workflows and the rules, such as showing you every estimate
  and asking before a launch or a delete.

## Promises

- With `--json`, a successful command writes exactly one JSON value to
  standard output. Notes and errors go to standard error, and an error is
  one JSON object with its code and, when there is one, the next step.
- `--dry-run` changes nothing. The site itself says what the change would
  do.
- A run that costs money never starts without an estimate you approved.
- Exit codes: 0 done, 1 a problem with the command or a refusal, 2 a
  problem on the site or the network, 3 log in first, 4 not allowed, 5 not
  found, 6 slow down.
- Tokens and keys are never printed, except a new token, which is shown
  once.

## Known limits

- sitechorus was checked against WordPress sites on Linux only. On macOS
  and Windows, only its automated tests run.
- The programs for macOS and Windows are not signed. Windows may warn before
  the first start, and so does macOS when you download an archive with a
  browser instead of the install script.
- Until 1.0, a release may change commands and fields. The changelog names
  every such change.
- The MCP server has no tools for markets, the SEO check or the export.
  Use the commands for them.
- What one page tells search engines (whether it may be indexed, its
  canonical address and its language links) can be read only through
  `sitechorus api get /seo/alternates --field url=<address>`.
- sitechorus hides DeepL keys, UnSpar keys and its own tokens in errors.
  Keys of other providers, such as the key of WordPress's AI provider, are
  not hidden when an error passes them on.
