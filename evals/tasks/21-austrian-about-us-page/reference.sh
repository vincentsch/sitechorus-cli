#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

page=$(fact_of page_id)
sitechorus status --json >/dev/null
sitechorus content list --edition de --search 'Über uns' --json >/dev/null
sitechorus content show post "$page" --json >/dev/null
sitechorus translations add "$page" --edition de-at --role adaptation --dry-run --json >/dev/null
sitechorus translations add "$page" --edition de-at --role adaptation --json >/dev/null
# Every part of the new version, which still has the German text. Only the
# first paragraph gets a sentence for Austria; the rest stays as it is.
sitechorus segments get "$page" --edition de-at --json >todo.json
jq '.segments |= map(.text = (if .text == "Wer hier vergleicht und warum." then .text + " Unser Büro in Österreich ist in Graz." else .existing_translation end))' todo.json >done.json
sitechorus segments apply "$page" --edition de-at --file done.json --status publish --dry-run --json >/dev/null
sitechorus segments apply "$page" --edition de-at --file done.json --status publish --json >/dev/null
sitechorus content show post "$page" --json >/dev/null
