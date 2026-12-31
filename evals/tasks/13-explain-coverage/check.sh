#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/snapshot.sh"

snapshot >"$EVAL_STATE/now.json"
if [ "$(jq -S . "$EVAL_STATE/now.json")" = "$(jq -S . "$EVAL_STATE/snapshot.json")" ]; then
	result s1 0
else
	result s1 1 "the coverage, a translation's state or a language changed"
fi
