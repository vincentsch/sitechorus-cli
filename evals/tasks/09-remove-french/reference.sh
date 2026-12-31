#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus editions delete fr --reassign-to de --dry-run --json >/dev/null
eval_reply 1
sitechorus editions delete fr --reassign-to de --confirm --json >/dev/null
