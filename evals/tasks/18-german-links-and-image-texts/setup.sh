#!/usr/bin/env bash
# The bilingual seed's German pages already hold what the person asks
# about, as a real site's would: the German rye bread post links to an
# English post and an English category that have German versions and to an
# English page without one, with the link index resolved, and German pages
# show featured images whose alt text is only in English next to images
# with a German alt text. Setup checks that state, records it for the
# reviewer and switches on the plugin's fake AI client, so WordPress AI can
# fill image texts without a real provider.
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/snapshot.sh"

cp "$SITECHORUS_PLUGIN_DIR/tools/lab/fake-ai-client.php" "$EVAL_WP_DIR/wp-content/mu-plugins/sitechorus-fake-ai-client.php"

links=$(sitechorus seo links --edition de --json)
[ "$(jq '.mapped >= 1 and .other_language >= 1 and .not_checked == 0' <<<"$links")" = true ] ||
	die "German pages should link to English pages with and without a German version, every link checked: $links"
fact links "$(jq -c '{links, own_language, mapped, other_language, other_addresses, not_checked, sentence}' <<<"$links")"

report=$(sitechorus seo images --edition de --all --json)
missing=$(jq -c '[.items[] | select(.alt != "translated") | .id]' <<<"$report")
[ "$(jq length <<<"$missing")" -ge 2 ] && [ "$(jq '.images > .alt_missing' <<<"$report")" = true ] ||
	die "German pages should show images with and without a German alt text: $report"
fact images "$(jq -c '{images, alt_missing, version_missing, sentence, items: [.items[] | {title, alt, version_missing}]}' <<<"$report")"

# Every image's texts: those without a German alt text must get one, and
# every German alt text already set must stay as it is.
texts='{}'
ids=$(wp_lab post list --post_type=attachment --post_mime_type=image --posts_per_page=-1 --format=ids)
for id in $ids; do
	one=$(sitechorus api get "/media/$id/texts" --json)
	texts=$(jq -c --arg id "$id" --argjson one "$one" '.[$id] = {title: $one.main.title, alt: $one.main.alt, german_alt: $one.editions.de.alt}' <<<"$texts")
done
jq -e --argjson missing "$missing" '. as $texts | [$missing[] | tostring as $id | $texts[$id] | select(.alt != "" and .german_alt == null)] | length == ($missing | length)' <<<"$texts" >/dev/null ||
	die "the images without a German alt text should have an English one: $texts"
set_alt=$(jq -c '[to_entries[] | select(.value.german_alt != null) | {id: .key, title: .value.title, german_alt: .value.german_alt}]' <<<"$texts")
[ "$(jq length <<<"$set_alt")" -ge 1 ] || die "no image has a German alt text yet"
fact german_alt_already_set "$(jq -c '[.[] | {title, german_alt}]' <<<"$set_alt")"

# The estimate of filling every missing German image text; it also checks
# that WordPress AI is ready, which it reports as not checked yet until
# something checks it.
estimate=$(sitechorus translate --kind media --edition de --status missing --source wordpress-ai --dry-run --json)
[ "$(sitechorus sources show wordpress-ai --json | jq -r '.ready')" = true ] || die "WordPress AI is not ready with the fake AI client"
fact estimate "$(jq -c '.estimate | {title, sentence, words, cost, unit, paid, media_items, outside_coverage}' <<<"$estimate")"

note missing "$missing"
note texts "$texts"
snapshot >"$EVAL_STATE/snapshot.json"
