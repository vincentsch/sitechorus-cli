#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

page=$(fact_of page_id)
part=$(note_of part)
sitechorus diff "$page" --edition de --json >/dev/null
translate_post "$page" de "$EVAL_TASK_DIR/reference-de.json" --only changed
sitechorus conflicts resolve "$page" --edition de --part "$part" --keep --dry-run --json >/dev/null
sitechorus conflicts resolve "$page" --edition de --part "$part" --keep --json >/dev/null
