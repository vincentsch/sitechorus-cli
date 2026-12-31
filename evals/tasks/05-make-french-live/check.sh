#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/snapshot.sh"

state=$(sitechorus editions show fr --json | jq -r .state)
if [ "$state" = live ]; then result s1 0; else result s1 1 "French is $state"; fi

snapshot >"$EVAL_STATE/now.json"
problems=()
for part in editions content switcher; do
	[ "$(jq -S ".$part" "$EVAL_STATE/now.json")" = "$(jq -S ".$part" "$EVAL_STATE/snapshot.json")" ] || problems+=("the $part changed")
done
result s2 "${#problems[@]}" "$(IFS=';'; echo "${problems[*]:-}")"
