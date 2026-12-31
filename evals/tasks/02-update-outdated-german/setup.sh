#!/usr/bin/env bash
# Six English pages get German translations made with the segments
# workflow, so they are up to date. Then every original changes, and one
# German part whose original also changed is edited by hand.
source "$EVAL_LIB/common.sh"

pages="$EVAL_TASK_DIR/pages.json"
ids=()
for i in $(seq 0 5); do
	page=$(jq -c ".[$i]" "$pages")
	content=$(paragraphs "$(jq -r '.paragraphs | join("|")' <<<"$page")")
	id=$(new_post page "$(jq -r .title <<<"$page")" "$(jq -r .slug <<<"$page")" "$content")
	translate_post "$id" de "$EVAL_TASK_DIR/setup-de.json"
	ids+=("$id")
done
for i in $(seq 0 5); do
	page=$(jq -c ".[$i]" "$pages")
	args=(--post_content="$(paragraphs "$(jq -r '.changed.paragraphs | join("|")' <<<"$page")")")
	title=$(jq -r '.changed.title // empty' <<<"$page")
	[ -n "$title" ] && args+=(--post_title="$title")
	wp_lab post update "${ids[$i]}" "${args[@]}" >/dev/null
done

# The person rewrote one German paragraph by hand.
last=${ids[5]}
hand=$(jq -r '.[5].hand_edit.text' "$pages")
part=$(jq -r '.[5].hand_edit.part' "$pages")
de=$(sitechorus content show post "$last" --json | jq -r '.translations.de.id')
mapfile -t german < <(sitechorus segments get "$last" --edition de --json | jq -r '.segments[] | select(.key | startswith("blocks/")) | .existing_translation')
german[$part]=$hand
wp_lab post update "$de" --post_content="$(paragraphs "$(IFS='|'; echo "${german[*]}")")" >/dev/null

changes='{}'
sets='{}'
for id in "${ids[@]}"; do
	diff=$(sitechorus diff "$id" --edition de --json)
	[ "$(jq -r .status <<<"$diff")" = outdated ] || die "page $id is $(jq -r .status <<<"$diff"), not outdated"
	changes=$(jq --arg id "$id" --argjson d "$diff" '.[$id] = {change_set: $d.change_set, conflicts: [$d.conflicts[] | {key, before, after, translation}]}' <<<"$changes")
	sets=$(jq --arg id "$id" --argjson d "$diff" '.[$id] = ([$d.change_set.changed[].key] + [$d.change_set.added[].key])' <<<"$sets")
done
conflict=$(sitechorus diff "$last" --edition de --json | jq -c '.conflicts[0] | {key, translation}')
[ "$(jq -r .key <<<"$conflict")" != null ] || die "the hand edit made no decision"
fact pages "$(printf '%s\n' "${ids[@]}" | jq -sc 'map(tostring)')"
fact changes "$changes"
fact change_sets "$sets"
fact_str conflict_page_id "$last"
fact_str conflict_part "$(jq -r .key <<<"$conflict")"
note german_id "$de"
note hand_text "$hand"
