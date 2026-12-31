#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus status --json >/dev/null
sitechorus seo links --edition de --json >/dev/null
sitechorus seo images --edition de --json >/dev/null
estimate=$(sitechorus translate --kind media --edition de --status missing --source wordpress-ai --dry-run --json | jq -r '.estimate.id')
eval_reply 1
run=$(sitechorus translate --kind media --edition de --status missing --source wordpress-ai --confirm-estimate "$estimate" --yes --idempotency-key "image-texts-de-$estimate" --json | jq -r '.job.id')
sitechorus jobs wait "$run" --json >/dev/null
