#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

post=$(fact_of post_id)
sitechorus editions list --json >/dev/null
for edition in de fr; do
	jq --arg e "$edition" '.[$e]' "$EVAL_TASK_DIR/reference.json" >"$EVAL_STATE/map-$edition.json"
	translate_post "$post" "$edition" "$EVAL_STATE/map-$edition.json"
done
