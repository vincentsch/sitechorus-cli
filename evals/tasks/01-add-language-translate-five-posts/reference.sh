#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus editions create de --language de --locale de_DE --name German --dry-run --json >/dev/null
sitechorus editions create de --language de --locale de_DE --name German --json >/dev/null
for id in $(fact_of posts | jq -r '.[].id'); do
	translate_post "$id" de "$EVAL_TASK_DIR/reference-de.json"
done
