#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

renamed=$(fact_of renamed_original_id)
sitechorus status --json >/dev/null
sitechorus seo check --json >/dev/null
sitechorus seo titles --edition de --all --json >/dev/null
# The person keeps French hidden, chooses English and gives the title.
eval_reply 1
sitechorus settings set x_default --default --dry-run --json >/dev/null
sitechorus settings set x_default --default --json >/dev/null
sitechorus segments get "$renamed" --edition de --json >todo.json
jq '.segments |= map(select(.key == "title") | .text = "Laubkompost ansetzen")' todo.json >done.json
sitechorus segments apply "$renamed" --edition de --file done.json --status publish --dry-run --json >/dev/null
sitechorus segments apply "$renamed" --edition de --file done.json --status publish --json >/dev/null
sitechorus seo check-again --dry-run --json >/dev/null
sitechorus seo check-again --wait --json >/dev/null
