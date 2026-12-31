#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus status --json >/dev/null
sitechorus settings set translation_notes --edition de --readers Austria --dry-run --json >/dev/null
sitechorus settings set translation_notes --edition de --readers Austria --json >/dev/null
sitechorus editions show de --json >/dev/null
estimate=$(sitechorus translate --edition de --source wordpress-ai --again --dry-run --json | jq -r '.estimate.id')
eval_reply 1
run=$(sitechorus translate --edition de --source wordpress-ai --again --confirm-estimate "$estimate" --yes --idempotency-key "translate-again-de-$estimate" --json | jq -r '.job.id')
sitechorus jobs wait "$run" --json >/dev/null
