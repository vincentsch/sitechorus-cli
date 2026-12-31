#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus status --json >/dev/null
sitechorus coverage --edition fr --json >/dev/null
sitechorus editions launch fr --dry-run --json >/dev/null
eval_reply 1
sitechorus editions launch fr --json >/dev/null
