#!/usr/bin/env bash
# The bilingual seed on Twenty Twenty-Five, before the first scan of its
# texts. Setup scans once (inline, with WP-CLI) to find the theme's button
# texts, then resets the strings with the plugin's lab step.
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/strings.sh"

scenario="$(dirname "$EVAL_LAB_SH")/lab/strings-scenario.php"
[ "$(scan_status)" = never ] || die "the theme's texts were scanned already"
wp_lab sitechorus strings scan >/dev/null
[ "$(wait_for_scan)" = done ] || die "the scan did not finish"
buttons=$(button_texts de)
words=$(jq --slurpfile names "$EVAL_TASK_DIR/names.json" '[.[] | select(.text as $t | $names[0] | index($t) | not)] | length' <<<"$buttons")
[ "$(jq length <<<"$buttons")" -ge 3 ] && [ "$words" -ge 1 ] || die "the theme has too few button texts: $buttons"
[ "$(jq '[.[] | select(.translation != null)] | length' <<<"$buttons")" = 0 ] || die "some button texts are translated already: $buttons"
fact button_texts "$(jq -c '[.[] | {text, context, placeholders}]' <<<"$buttons")"
fact names "$(jq -c . "$EVAL_TASK_DIR/names.json")"
fact_str edition de
fact theme "$(jq -c '.[0].source | {name, slug}' <<<"$buttons")"

wp_lab eval-file "$scenario" reset >/dev/null
[ "$(scan_status)" = never ] || die "the strings were not reset"
[ "$(sitechorus strings list --edition de --json | jq '.counts.all')" = 0 ] || die "texts are left after the reset"
snapshot >"$EVAL_STATE/snapshot.json"
