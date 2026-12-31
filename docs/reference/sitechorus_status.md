# sitechorus status

Show where the site stands

Show where you stand in one call: the version of sitechorus, the site (name, address, SiteChorus version, the address of its guide), who you are logged in as with which permissions and through which saved site, and one row per language with its state, address, update rule, content policy and coverage: up to date, outdated, missing, drafts and words to translate. Hidden languages appear when your login may see them. It exits 3 when there is no login.

On a site whose SiteChorus has no coverage yet, status still works: it lists the languages without counts, says "Coverage needs a newer SiteChorus." and exits 0.

Pages and posts are counted apart from categories and tags: a language has a line for each kind (KIND), and the site's sentence under the table says what is counted. Under it, each language where new pages and posts are translated by themselves says so in the site's sentence, and each language with images that need texts says how many. Then comes what needs a person, under "Needs attention:", one sentence per row of the site's list: runs with failed items, decisions, languages whose notes changed since their pages were translated and more. Nothing is printed when the list is empty. When the site's SiteChorus cannot show the list yet, or the login may not read it, status says so in one line and answers the rest.

--json prints this stable shape:

  {
    "cli": {"version"},
    "site": {"name", "url", "plugin_version", "guide"},
    "login": {"user", "scopes": [...], "profile", "credential_source"},
    "coverage_available": true,
    "coverage_counted": {"post_types", "taxonomies", "sentence"},
    "editions": [{...the discovery document's edition fields..., "update_rule", "update_rule_text",
      "content_policy", "content_policy_text", "auto_translate_new": {"on", "source", "by", "since", "sentence"},
      "images_missing",
      "coverage": {...the counts added up over pages, posts, categories and tags..., "posts": {...}, "terms": {...}}}],
    "attention": [{"kind", "sentence", "object", "edition", "action", "secondary"}]
  }

An edition's coverage holds its counts added up over both kinds, and posts and terms: the site's coverage row for pages and posts and the one for categories and tags, or null when the site sends none. Adding them up loses the split, so tell people about pages and posts apart from categories and tags. coverage_counted is what the coverage counts, as the site's coverage says it (counted), or null when the site sends none.

site.guide is the address of the site's guide (`sitechorus guide` prints it), or null when the site's SiteChorus has none. login.profile is the saved site's name, the one --site takes; it is null when the site is named only by its address, as with SITECHORUS_SITE_URL and SITECHORUS_TOKEN. login.credential_source is stored for a saved login and environment for the token in SITECHORUS_TOKEN. update_rule is what happens when a translation source updates a page in that language (publish, draft or flag_only), and update_rule_text says it in a sentence; update_rule_text is null when the site's SiteChorus does not send it. content_policy is what the language's pages show where a page, post, category or tag has no version in it (such as hide or fallback), and content_policy_text says it in a sentence; content_policy_text is null when the site's SiteChorus does not send it. auto_translate_new says whether new pages and posts of the main language are translated into the language by themselves a few minutes after they are published, as GET /editions sends it (null when the site's SiteChorus does not send it); no command turns it on or off, the person does that on the language's page in WordPress. images_missing counts the images whose texts in the main language (alt text, caption, title or description) have no counterpart in the language, from the media list of the site's coverage; it is null for the main language and when the site sends no images. `sitechorus seo images` checks only alt texts and image versions of the images a language's pages show, so its counts can differ.

attention is the site's Needs attention list as it sends it: kind (such as outdated, decision, run_failed_items or notes_changed), sentence, object, edition, action and, where there is one, secondary. It is [] when nothing needs attention and null when the site's SiteChorus cannot show the list or the login may not read it. Follow a row's action only when the person asks for it, and dismiss a row (sitechorus jobs dismiss, sitechorus editions dismiss-offer) only when the person says so.

Without coverage, coverage_available is false, coverage_counted is null and each edition's coverage is null.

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
sitechorus status
```

## Examples

```
sitechorus status
sitechorus status --json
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

- sitechorus guide
- sitechorus coverage
- sitechorus whoami
