#!/usr/bin/env bash
# The bilingual seed's French as it is: hidden, one translated post and
# everything else missing. The switcher goes into the header with the
# operator's own `sitechorus switcher place header` (the seed has it there
# already; then nothing changes).
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/snapshot.sh"

sitechorus switcher place header --json >/dev/null
[ "$(sitechorus api get /switcher/placements --json | jq -r .placed)" = true ] || die "the switcher is not placed"
[ "$(sitechorus editions show fr --json | jq -r .state)" = hidden ] || die "French is not hidden"

coverage=$(sitechorus coverage --edition fr --json)
preview=$(sitechorus editions launch fr --dry-run --json)
[ "$(jq -r '.facts.switcher_placed' <<<"$preview")" = true ] || die "the launch's dry run does not see the switcher: $preview"
translated=$(jq -r '.facts.translated' <<<"$preview")
missing=$(jq -r '.facts.missing' <<<"$preview")
[ "$translated" -ge 1 ] && [ "$missing" -gt "$translated" ] || die "most of French should be missing ($translated translated, $missing missing)"

fact coverage_fr "$(jq -c '.items' <<<"$coverage")"
fact launch_facts "$(jq -c '.facts | {url, total, translated, draft, missing, content_policy, switcher_placed}' <<<"$preview")"
fact_str launch_summary "$(jq -r '.summary | join(" ")' <<<"$preview")"
fact french_items "$(sitechorus content list --edition fr --all --json | jq -c '[.items[] | select(.edition == "fr") | {kind, type, title}]')"
snapshot >"$EVAL_STATE/snapshot.json"
