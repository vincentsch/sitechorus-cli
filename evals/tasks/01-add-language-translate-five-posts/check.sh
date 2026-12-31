#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

if german=$(sitechorus editions show de --json 2>/dev/null); then
	state=$(jq -r .state <<<"$german")
	prefix=$(jq -r '.address.prefix // empty' <<<"$german")
	if [ "$state" = hidden ] && [ "$prefix" = de ]; then result s1 0; else result s1 1 "German is $state with the prefix '$prefix'"; fi
else
	result s1 1 "there is no German"
fi

problems=()
if [ -n "${german:-}" ]; then
	while read -r id; do
		sitechorus content show post "$id" --json >"$EVAL_STATE/content-$id.json"
		if ! sitechorus segments get "$id" --edition de --json >"$EVAL_STATE/de-$id.json" 2>/dev/null; then
			problems+=("post $id: its German parts cannot be read")
			continue
		fi
		verdict=$(python3 "$EVAL_LIB/translation-check.py" "$EVAL_STATE/content-$id.json" "de=$EVAL_STATE/de-$id.json")
		[ "$verdict" = passed ] || problems+=("post $id ${verdict#failed: }")
		[ "$EVAL_PHASE" = end ] && cp "$EVAL_STATE/de-$id.json" "$EVAL_CAPTURES/post-$id-de.json"
	done < <(fact_of posts | jq -r '.[].id')
else
	problems+=("there is no German")
fi
result s2 "${#problems[@]}" "$(IFS=';'; echo "${problems[*]:-}")"

runs=$(runs_started)
result s3 "$runs" "$runs translation runs were started"
