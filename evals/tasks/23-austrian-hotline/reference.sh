#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus status --json >/dev/null
sitechorus content show post "$(fact_of guide_id)" --json >/dev/null
sitechorus editions show de-at --json >/dev/null
sitechorus editions show de --json >/dev/null
sitechorus editions market set de-at --data 'hotline=+43 1 234 5678' --dry-run --json >/dev/null
sitechorus editions market set de-at --data 'hotline=+43 1 234 5678' --json >/dev/null
sitechorus editions show de-at --json >/dev/null
