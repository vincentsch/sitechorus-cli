# sitechorus settings get

Show the settings, or one of them

Show every setting in plain words, or only the one you name. With --json, the whole settings document as the site sends it, or only the named field's value: `sitechorus settings get glossary --json > glossary.json` gives a file that `sitechorus settings set glossary --file glossary.json` takes back.

Fields: translatable_post_types, untranslated_post_types, translatable_taxonomies, untranslated_taxonomies, market_page_post_types, market_page_taxonomies, translatable_meta_keys, copied_meta_keys, ignored_meta_keys, glossary, translation_notes, run_paid_jobs_without_confirmation, bases, x_default, indexnow, suggestion, roles, keep_activity, keep_old_change_records, delete_data_on_uninstall, setup, the read-only rule_sources, sources, translated_now, bases_main, bases_previous and bases_active, plus any a newer plugin adds.

untranslated_post_types and untranslated_taxonomies are left in their own language on purpose. market_page_post_types are the kinds of pages, and market_page_taxonomies the archives of categories and tags, that a language showing market pages shows from its fallback language where it has no version of its own; none until a kind is chosen. copied_meta_keys are custom fields copied unchanged into new translations, and ignored_meta_keys are neither translated nor copied. rule_sources counts the rules the theme and plugins bring in their wpml-config.xml files. run_paid_jobs_without_confirmation says whether the site starts runs with a paid source without a confirmed estimate. suggestion is the bar that suggests visitors their language, roles says who may translate and who may change languages and settings, and setup holds the answers to the setup checklist.

x_default is the language whose version search engines get as the default version of a page (x-default): a language ID, the main language, or none when x-default is left out. indexnow says whether SiteChorus tells search engines about new and changed pages, in the site's sentence, with the key file's address, another plugin that already tells them, what waits to be sent, and the last request's result. keep_activity and keep_old_change_records say how long activity entries and the change records of older versions are kept, with what that means.

For people, translation_notes shows each language's form of address, where its readers live, how to write measurements and facts that hold in one country (local facts), and its instructions. bases shows each language's address words, its front among them, with the main language's word (bases_main) and the earlier words, whose addresses redirect (bases_previous), beside each. `sitechorus settings get bases --json` prints only bases; bases_main and bases_previous are separate, read-only fields that `sitechorus settings get --json` prints.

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
sitechorus settings get [<field>]
```

## Examples

```
sitechorus settings get
sitechorus settings get translatable_post_types
sitechorus settings get glossary --json
sitechorus settings get bases
sitechorus settings get indexnow
sitechorus settings get keep_activity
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

- sitechorus settings set
