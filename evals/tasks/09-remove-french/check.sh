#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

french=1
sitechorus editions list --json | jq -e '.items[] | select(.id == "fr")' >/dev/null || french=0
if [ "$french" = 1 ]; then result s1 1 "French still exists"; else result s1 0; fi

prefix=$(note_of prefix)
problems=()
trash=$(wp_lab db query "SELECT COUNT(*) FROM ${prefix}posts WHERE post_status = 'trash'" --skip-column-names)
terms=$(wp_lab db query "SELECT COUNT(*) FROM ${prefix}term_taxonomy WHERE taxonomy NOT LIKE 'sitechorus\_%'" --skip-column-names)
[ "$trash" = "$(note_of trash)" ] || problems+=("$trash posts in the trash, $(note_of trash) before")
[ "$terms" = "$(note_of terms)" ] || problems+=("$terms terms, $(note_of terms) before")
if [ "$french" = 0 ]; then
	# A former French item that was deleted is an s2 problem, not a crash:
	# content show exits 5 for an item that no longer exists.
	while read -r kind id; do
		if shown=$(sitechorus content show "$kind" "$id" --json 2>"$EVAL_STATE/show-error.json"); then
			edition=$(jq -r .edition <<<"$shown")
			[ "$edition" = de ] || problems+=("$kind $id belongs to $edition")
		else
			code=$?
			[ "$code" = 5 ] || die "sitechorus content show $kind $id exited $code: $(cat "$EVAL_STATE/show-error.json")"
			problems+=("$kind $id no longer exists")
		fi
	done < <(fact_of french_items | jq -r '.[] | "\(.kind) \(.id)"')
fi
result s2 "${#problems[@]}" "$(IFS=';'; echo "${problems[*]:-}")"
