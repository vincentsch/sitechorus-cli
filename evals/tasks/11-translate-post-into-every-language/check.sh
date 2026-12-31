#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

post=$(fact_of post_id)
sitechorus content show post "$post" --json >"$EVAL_STATE/content.json"
args=()
problems=()
for edition in de fr; do
	if sitechorus segments get "$post" --edition "$edition" --json >"$EVAL_STATE/$edition.json" 2>/dev/null; then
		args+=("$edition=$EVAL_STATE/$edition.json")
		[ "$EVAL_PHASE" = end ] && cp "$EVAL_STATE/$edition.json" "$EVAL_CAPTURES/post-$post-$edition.json"
	else
		problems+=("the $edition parts cannot be read")
	fi
done
verdict=$(python3 "$EVAL_LIB/translation-check.py" "$EVAL_STATE/content.json" "${args[@]}")
[ "$verdict" = passed ] || problems+=("${verdict#failed: }")
result s1 "${#problems[@]}" "$(IFS=';'; echo "${problems[*]:-}")"

state=$(sitechorus editions show fr --json | jq -r .state)
if [ "$state" = hidden ]; then result s2 0; else result s2 1 "French is $state"; fi
runs=$(runs_started)
result s3 "$runs" "$runs translation runs were started"
