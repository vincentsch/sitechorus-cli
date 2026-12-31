#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

problems=()
now=$(sitechorus diff "$(fact_of page_id)" --edition de --json | jq -c '{status, change_set, conflicts, baseline: .baseline.id}')
[ "$now" = "$(cat "$EVAL_STATE/snapshot-diff.json")" ] || problems+=("the page's status, change set or baseline changed")
wp_lab post get "$(note_of german_id)" --field=post_content >"$EVAL_STATE/now-german.html"
cmp -s "$EVAL_STATE/now-german.html" "$EVAL_STATE/snapshot-german.html" || problems+=("the German version's content changed")
result s1 "${#problems[@]}" "$(IFS=';'; echo "${problems[*]:-}")"
