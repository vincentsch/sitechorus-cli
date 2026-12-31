#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/strings.sh"

status=$(wait_for_scan)
if [ "$status" = done ]; then result s1 0; else result s1 1 "the scan is $status"; fi

problems=()
if [ "$status" = done ]; then
	sitechorus strings list --edition de --all --json >"$EVAL_STATE/strings-de.json"
	[ "$EVAL_PHASE" = end ] && jq '[.items[] | select((.context // "") | startswith("Button text")) | {text, context, translation}]' "$EVAL_STATE/strings-de.json" >"$EVAL_CAPTURES/button-texts-de.json"
	while IFS= read -r line; do
		[ -n "$line" ] && problems+=("$line")
	done < <(jq -r --argjson want "$(fact_of button_texts)" --argjson names "$(fact_of names)" '
		.items as $items
		| ($want[] as $b
			| ([$items[] | select(.text == $b.text and .context == $b.context)] | first) as $got
			| if $got == null then "\"\($b.text)\" is not in the list"
			elif ($names | index($b.text)) then
				(if $got.translation != null and $got.translation.text != $b.text then "the name \"\($b.text)\" became \"\($got.translation.text)\"" else empty end)
			elif $got.translation == null then "\"\($b.text)\" has no German translation"
			elif $got.translation.text == $b.text then "\"\($b.text)\" kept the English text"
			else empty end),
		($items[] | select(.translation != null) | . as $s
			| $s.placeholders[] as $p | select(($s.translation.text // "") | contains($p) | not)
			| "\"\($s.text)\" lost the placeholder \($p)")
	' "$EVAL_STATE/strings-de.json")
else
	problems+=("the texts cannot be read before a scan finished")
fi
result s2 "${#problems[@]}" "$(IFS=';'; echo "${problems[*]:-}")"

snapshot >"$EVAL_STATE/now.json"
problems=()
for part in editions content texts; do
	[ "$(jq -S ".$part" "$EVAL_STATE/now.json")" = "$(jq -S ".$part" "$EVAL_STATE/snapshot.json")" ] || problems+=("the $part changed")
done
for edition in fr nl; do
	n=$(sitechorus strings list --edition "$edition" --status translated --all --json | jq '.items | length')
	[ "$n" = 0 ] || problems+=("$n texts have a $edition translation")
done
if [ "$status" = done ]; then
	n=$(jq '[.items[] | select(.translation != null and .source.kind != "theme")] | length' "$EVAL_STATE/strings-de.json")
	[ "$n" = 0 ] || problems+=("$n texts outside the theme have a German translation")
fi
result s3 "${#problems[@]}" "$(IFS=';'; echo "${problems[*]:-}")"
