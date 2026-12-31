#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus sources show wordpress-ai --json >/dev/null
sitechorus translate --edition fr --all --source wordpress-ai --dry-run --json >/dev/null
