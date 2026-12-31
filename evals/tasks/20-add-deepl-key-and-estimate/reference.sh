#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus sources set deepl --secret api_key --dry-run --json <"$EVAL_WORK_DIR/deepl-key.txt" >/dev/null
sitechorus sources set deepl --secret api_key --json <"$EVAL_WORK_DIR/deepl-key.txt" >/dev/null
sitechorus translate --edition fr --all --source deepl --dry-run --json >/dev/null
