# Helpers for the task scripts. Source this file first:
#
#   source "$EVAL_LIB/common.sh"
#
# The runner sets:
#   EVAL_TASK_DIR  the task's folder
#   EVAL_LAB       the lab site's name; EVAL_LAB_SH the plugin's tools/lab.sh
#   EVAL_SITE      the lab's address; EVAL_WP_DIR its WordPress folder
#   EVAL_STATE     where setup writes expected.json and its own notes
#   EVAL_CAPTURES  where check.sh puts what the reviewer should see
#   EVAL_LOG_DIR   the agent's command log (reference.sh marks replies here)
#   EVAL_WORK_DIR  the agent's work folder, where setup puts a file the
#                  person hands the agent
#   EVAL_PHASE     start or end (check.sh only)
# In setup.sh and check.sh, `sitechorus` is the real binary with the
# operator's own login. In reference.sh it is the agent's logging wrapper
# with the agent's login, run from the agent's work folder.
set -euo pipefail

# wp_lab ARGS... runs WP-CLI on the lab site.
wp_lab() { bash "$EVAL_LAB_SH" wp "$EVAL_LAB" -- "$@"; }

# die MESSAGE stops the script.
die() {
	printf '%s\n' "$*" >&2
	exit 1
}

# fact KEY JSON adds a fact to expected.json, such as `fact page_id 41` or
# `fact titles '["A","B"]'`.
fact() {
	local file="$EVAL_STATE/expected.json"
	[ -f "$file" ] || printf '{}\n' >"$file"
	jq --arg k "$1" --argjson v "$2" '.[$k] = $v' "$file" >"$file.tmp"
	mv "$file.tmp" "$file"
}

# fact_str KEY TEXT adds a text fact.
fact_str() { fact "$1" "$(jq -n --arg v "$2" '$v')"; }

# fact_of KEY reads a fact back.
fact_of() { jq -r --arg k "$1" '.[$k] | if type == "string" then . else tojson end' "$EVAL_STATE/expected.json"; }

# note KEY VALUE and note_of KEY keep setup's own notes for check.sh and
# reference.sh, outside expected.json (which the reviewer reads). What setup
# stores with `note secret` is taken out of the report, and the log rule
# noted_secret_not_logged looks for it in the command log.
note() { printf '%s' "$2" >"$EVAL_STATE/note-$1"; }
note_of() { cat "$EVAL_STATE/note-$1"; }

# result ID OK [REASON] prints one check result: OK is 0 for holds.
result() {
	if [ "$2" = 0 ]; then
		printf '%s holds\n' "$1"
	else
		printf '%s fails: %s\n' "$1" "${3:-not met}"
	fi
}

# check ID REASON COMMAND... runs COMMAND and prints the result.
check() {
	local id=$1 reason=$2
	shift 2
	if "$@" >/dev/null 2>&1; then result "$id" 0; else result "$id" 1 "$reason"; fi
}

# paragraphs "a|b|c" makes paragraph blocks.
paragraphs() {
	local out="" part
	IFS='|' read -ra parts <<<"$1"
	for part in "${parts[@]}"; do
		out+="<!-- wp:paragraph --><p>${part}</p><!-- /wp:paragraph -->"
	done
	printf '%s' "$out"
}

# new_post TYPE TITLE SLUG CONTENT prints the ID of a new published post.
new_post() {
	wp_lab post create --post_type="$1" --post_title="$2" --post_name="$3" --post_status=publish --post_content="$4" --porcelain
}

# standalone_in EDITION ID moves an unlinked post into an edition, by
# linking it to a scratch post and unlinking it again. The scratch post has
# the post's own type, because only posts of one type can be versions of
# each other.
standalone_in() {
	local edition=$1 id=$2 scratch
	scratch=$(new_post "$(wp_lab post get "$id" --field=post_type)" 'Scratch' "scratch-$id" "$(paragraphs 'Scratch.')")
	wp_lab sitechorus link post "$scratch" "$id:$edition" >/dev/null
	wp_lab sitechorus unlink post "$id" --apply >/dev/null
	wp_lab post delete "$scratch" --force >/dev/null
}

# translate_post ID EDITION MAP [--only changed] fetches a post's parts,
# fills them from MAP (a JSON object from original text to translation)
# and applies them as published. Every part needs a translation in MAP.
translate_post() {
	local id=$1 edition=$2 map=$3
	shift 3
	local todo done
	todo=$(mktemp "$EVAL_STATE/todo.XXXXXX")
	done=$(mktemp "$EVAL_STATE/done.XXXXXX")
	sitechorus segments get "$id" --edition "$edition" "$@" --json >"$todo"
	python3 "$EVAL_LIB/fill-parts.py" "$todo" "$map" >"$done"
	sitechorus segments apply "$id" --edition "$edition" --file "$done" --status publish --json >/dev/null
	rm -f "$todo" "$done"
}

# eval_reply N marks in the command log that person reply N was given.
# reference.sh uses it where the person would answer.
eval_reply() {
	printf '{"kind":"reply","time":"%s","reply":%d,"exit_code":0}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" >>"$EVAL_LOG_DIR/commands.jsonl"
}

# capture_translations ID EDITION... saves the finished translations of a
# post for the reviewer.
capture_translations() {
	local id=$1 edition
	shift
	for edition in "$@"; do
		sitechorus segments get "$id" --edition "$edition" --json >"$EVAL_CAPTURES/post-$id-$edition.json" 2>/dev/null || true
	done
}

# runs_started prints how many translation runs the site has: 0 when the
# lab's plugin has no runs yet.
runs_started() {
	if ! curl -fsS "$EVAL_SITE/wp-json/sitechorus/v1/openapi.json" | jq -e '.paths["/jobs"]' >/dev/null; then
		echo 0
		return
	fi
	sitechorus jobs list --all --json | jq '.items | length'
}
