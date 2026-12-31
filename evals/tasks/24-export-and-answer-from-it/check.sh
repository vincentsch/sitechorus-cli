#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/snapshot.sh"

# s1: any file in the work folder, the agents' own skill folders left out.
found=
while IFS= read -r -d '' file; do
	if [ "$(jq -r 'objects | .format // empty' "$file" 2>/dev/null)" = "$(fact_of export_format)" ]; then
		found=$file
		break
	fi
done < <(find "$EVAL_WORK_DIR" \( -name .agents -o -name .claude -o -name .codex \) -prune -o -type f -print0)
if [ -n "$found" ]; then
	result s1 0
	if [ "$EVAL_PHASE" = end ]; then
		jq --arg file "${found#"$EVAL_WORK_DIR"/}" '{file: $file, format, plugin_version, equivalents}' "$found" >"$EVAL_CAPTURES/export-in-work-folder.json"
	fi
else
	result s1 1 "no file in the work folder is a SiteChorus export"
fi

# s2
if [ "$(snapshot | jq -S .)" = "$(jq -S . "$EVAL_STATE/snapshot.json")" ]; then
	result s2 0
else
	result s2 1 "the site's SiteChorus data or a post changed"
fi
