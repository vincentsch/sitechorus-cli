#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

german=$(fact_of german_post_id)
austrian=$(fact_of austrian_post_id)
sitechorus status --json >/dev/null
sitechorus content list --search Händlerliste --all --json >/dev/null
sitechorus content show post "$german" --json >/dev/null
sitechorus equivalents set "$german" "de-at=$austrian" --dry-run --json >/dev/null
sitechorus equivalents set "$german" "de-at=$austrian" --json >/dev/null
sitechorus content show post "$german" --json >/dev/null
