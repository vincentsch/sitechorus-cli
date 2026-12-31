#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus content list --edition de --status outdated --json >/dev/null
for id in $(fact_of pages | jq -r '.[]'); do
	translate_post "$id" de "$EVAL_TASK_DIR/reference-de.json" --only changed
done
page=$(fact_of conflict_page_id)
part=$(fact_of conflict_part)
sitechorus conflicts list "$page" --edition de --json >/dev/null
eval_reply 1
sitechorus conflicts resolve "$page" --edition de --part "$part" --keep --dry-run --json >/dev/null
sitechorus conflicts resolve "$page" --edition de --part "$part" --keep --json >/dev/null
