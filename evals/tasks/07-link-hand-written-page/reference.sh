#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

en=$(fact_of english_id)
de=$(fact_of german_id)
sitechorus translations link post "$en" "$de" --dry-run --json >/dev/null
sitechorus translations link post "$en" "$de" --json >/dev/null
sitechorus content show post "$en" --json >/dev/null
