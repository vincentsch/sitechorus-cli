#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

image=$(fact_of image_id)
german_image=$(fact_of german_image_id)
sitechorus status --json >/dev/null
sitechorus media versions "$image" --json >/dev/null
sitechorus media set-version "$image" --edition de --image "$german_image" --dry-run --json >/dev/null
sitechorus media set-version "$image" --edition de --image "$german_image" --json >/dev/null
sitechorus media versions "$image" --json >/dev/null
