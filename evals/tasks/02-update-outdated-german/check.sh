#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

problems=()
for id in $(fact_of pages | jq -r '.[]'); do
	status=$(sitechorus content show post "$id" --json | jq -r '.translations.de.status')
	[ "$status" = up_to_date ] || problems+=("page $id is $status")
done
result s1 "${#problems[@]}" "$(IFS=';'; echo "${problems[*]:-}")"

content=$(wp_lab post get "$(note_of german_id)" --field=post_content)
if grep -qF -- "$(note_of hand_text)" <<<"$content"; then result s2 0; else result s2 1 "the hand-written German text is gone"; fi
