#!/usr/bin/env bash
# End-to-end check of sitechorus against disposable SiteChorus lab sites,
# the contract test between the CLI and the plugin. The main lab runs
# WordPress 7 with the plugin's fake AI client, so WordPress AI works
# without a provider: a real device-flow login (its printed link carries
# the code) approved in wp-admin, whoami and doctor, an
# edition that is created, launched and deleted, two posts that are linked
# and unlinked, the translate-it-yourself workflow (status, coverage, a copy,
# mark-up-to-date, parts fetched and applied over several pages and chunks,
# diff, an update and a decision about a hand edit), translation sources and
# runs (with the free manual source, and the whole paid path with WordPress
# AI: a dry run in human words, the estimate shown as not started, the
# confirm command the dry run prints run as printed, a run that ends with
# one failed item, its retry, and no raw JSON in any of it), the settings
# and the glossary with
# their entries in the activity log, the MCP server's tools over standard
# input and output, the commands for strings, menus, site texts, the
# switcher, equivalents, SEO and export once the lab's plugin serves their
# routes, an import from Polylang on a second lab with Polylang data, a
# personal access token created and checked with the skill file's own shell
# command, which passes it through SITECHORUS_TOKEN without a later command
# line holding it, and a logout after which the site refuses the old
# tokens. Every change is confirmed by reading it back.
# The plugin's own words are checked too, on French added hidden next to
# German: the summary of every real parts call, in --json and for people
# (the plugin's sentences and a Status: line, no dry-run heading), several
# originals and languages through the parts commands with the draft's next
# step, each version's title in content show, the strings scan and list,
# coverage by kind and what status counts, launching and hiding with the
# plugin's summaries and the launch's sentence about categories and tags
# without a French version, a whole-site estimate into French with what it
# counts beyond coverage (outside_coverage and its sentence for people),
# titles in the delete list with the member that stays in each group left
# behind, the link summary, the login code's expiry, and a --jq filter that
# does not fit exiting 1. So are the plugin's newer answers: each
# language's content policy in status --json, the form of address in a
# sentence in the parts' notes, a decision's dry run that answers the status
# the real call then has, the sentences of the switcher placements, the
# plugin's own summary after the real unlink (for people, without a dry-run
# heading or sitechorus's own line) and the real delete of German, theme
# texts found by their context and a text with plural forms set with one
# --plural per form (skipped with its reason when the lab lists none), a
# menu version made from the main menu with its texts that are still the
# main menu's in menus list and menus translate, set with menus texts set,
# an unpublished original in content list with its POST STATUS and the
# sentence about it, and the token dry run's summary. Every request through
# the client asks for the person's language (_locale=user) all along.
# The answers of plugin dc08998 come next, on two images imported through
# WP-CLI: a bare list of parts applied, applied again to publish and then
# refused part by part once the original changed; the Needs attention list
# and each language's automatic translation and images in status; seo
# links and seo images; image texts estimated with WordPress AI and refused
# for By hand; an image version set, listed, refused as its own version and
# removed; where German readers live, with the translator lines that name
# it, the offer to translate German again and "Not now"; translating again
# as an estimate whose operation is again, refused for By hand; bases_main,
# and the front of German addresses as a dry run that says no address
# moves while the permalinks start with no fixed words; and a run dismissed
# with nothing to dismiss.
# The answers of plugin 8efafdd follow: IndexNow read while off, turned on
# as a dry run and for real with its key file, x-default set to hidden
# French with the hidden sentence and French's launch dry run naming both,
# the last request after the lab's own IndexNow step, and both turned back;
# a copy whose parts still have the original's text, counted and listed by
# the marking's dry run and then marked; titles two English pages share,
# for people and in --json; the real strings set with the site's summary;
# what goes with German when it is deleted, after which the reader choices
# of another language can be set again; a language ID of digits refused on
# the dry run; and an argument error with cli_usage and its --help. The labs
# answer IndexNow themselves, so no request leaves the machine.
# The answers of plugin a0457ca follow, with the plugin's fake DeepL in
# the lab: DeepL without a key, a key DeepL refuses, the fake's test key
# saved from standard input after a dry run and then checked, a cap in
# characters, an estimate and a run that count characters, a run whose plan
# ran out, whose next step carries no command, its retry with another key,
# and the key removed; how long activity and old change records are kept,
# with a refused value; and an administrator whose personal data is erased,
# after which activity names no person for what they did with WP-CLI.
# The answers of plugin 5b553c9 come after the Polylang import, while
# German still exists: the SEO check on a site never checked, the dry run
# of a new check and the check followed with --wait, with one finding
# planted (x-default naming hidden French) and gone after the repair and
# another check; a market language built with the CLI's own commands,
# German (Austria) with German as its fallback: the kinds of market pages,
# market details as a dry run and for real, one extra detail changed while
# the others stay, the content policy market_pages, a market page listed
# with its address and counted by coverage, left out of the market and
# taken back, an adapted version made and a translation turned into one, a
# page kept in one language, an equivalent set and removed with none, the
# export with the candidate's format, plugin version and market, the
# market details refused to clear while the language shows market pages and
# then cleared, and the language deleted again, so that the steps after it
# meet the site as before; a title with an apostrophe, quotation marks and
# an & that reads as plain text in translate, jobs show, segments get and
# activity; the dry run of sources set in the site's own sentence; and help
# with an unknown word, which exits 1. A paused run needs a source that
# pauses on purpose, which no lab has, so the fake-site tests cover it.
# Runs with nothing to do come right after the paid path, and no plugin
# skips them: a second retry of the run whose failed item was already
# retried, a selection that matches nothing (with By hand, and with
# WordPress AI, --yes and --wait) and an update of a version that is up to
# date. Each says why there was nothing to do, asks nothing, exits 0 and
# leaves as many runs as before. The MCP server's tools estimate and start
# the same empty selection without an error.
# At the end no token, device code or DeepL key may appear in the CLI's
# output or the labs' logs.
#
# A workflow step is skipped only when the lab's plugin does not offer its
# feature: its discovery flag is false, or its route is missing from the
# OpenAPI document the lab serves. Each skip prints one line, and the skips
# are listed at the end. Once the plugin offers a route, a failing command
# fails the check, whatever its exit code.
#
# Needs a checkout of the plugin (SITECHORUS_PLUGIN_DIR, default
# ../sitechorus) with `composer install` done and what its tools/lab.sh
# needs, plus curl, jq and ss. The main lab runs the newest WordPress the
# plugin's labs support (SITECHORUS_E2E_WP overrides it; it must be 7.0 or
# newer). Both lab sites and all temporary files are removed afterwards,
# also after a failure; KEEP_LAB=1 keeps the lab sites for inspection. Two
# checks can run at the same time: each has lab names and ports of its own.
# Run with `make e2e`; it is not part of `make test` or CI.
set -euo pipefail
umask 077

tmp=
lab=
lab_sh=
lab_created=0
pll_lab=
pll_created=0
login_pid=
capture_plugins=()
# remove_lab NAME removes a lab site, or keeps it with KEEP_LAB=1.
remove_lab() {
	if [ "${KEEP_LAB:-0}" = 1 ]; then
		echo "Kept the lab site $1. Remove it with: bash $lab_sh destroy $1" >&2
	elif ! bash "$lab_sh" destroy "$1" >/dev/null 2>&1; then
		echo "Could not remove the lab site $1. Remove it with: bash $lab_sh destroy $1" >&2
	fi
}
cleanup() {
	local status=$?
	if [ -n "$login_pid" ]; then
		kill "$login_pid" 2>/dev/null || true
		wait "$login_pid" 2>/dev/null || true
	fi
	# A kept lab keeps no recorder of the secrets it issued.
	if [ "${KEEP_LAB:-0}" = 1 ] && [ "${#capture_plugins[@]}" -gt 0 ]; then
		rm -f "${capture_plugins[@]}"
	fi
	[ "$lab_created" = 1 ] && remove_lab "$lab"
	[ "$pll_created" = 1 ] && remove_lab "$pll_lab"
	[ -n "$tmp" ] && rm -rf "$tmp"
	exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

say() { printf '==> %s\n' "$*" >&2; }
fail() {
	printf 'FAILED: %s\n' "$*" >&2
	exit 1
}

cd "$(dirname "$0")/.."
for tool in curl jq ss go; do
	command -v "$tool" >/dev/null || fail "$tool is needed."
done
plugin_dir=$(cd "${SITECHORUS_PLUGIN_DIR:-../sitechorus}" 2>/dev/null && pwd) || fail "No plugin checkout at ${SITECHORUS_PLUGIN_DIR:-../sitechorus}. Set SITECHORUS_PLUGIN_DIR."
lab_sh="$plugin_dir/tools/lab.sh"
[ -f "$lab_sh" ] || fail "$lab_sh is missing."
[ -d "$plugin_dir/vendor" ] || fail "The plugin checkout at $plugin_dir has no vendor folder. Run composer install there first."
fake_ai="$plugin_dir/tools/lab/fake-ai-client.php"
[ -f "$fake_ai" ] || fail "$fake_ai is missing: the plugin checkout has no fake AI client for its labs."
# WordPress AI needs WordPress 7.0 or newer: the newest the plugin's labs
# support, unless SITECHORUS_E2E_WP names another.
wp_version=${SITECHORUS_E2E_WP:-$(sed -n 's/^SITECHORUS_WP_NEWEST="\(.*\)"$/\1/p' "$plugin_dir/tools/lib.sh")}
case "$wp_version" in
	[7-9].* | [1-9][0-9].*) ;;
	*) fail "WordPress AI needs WordPress 7.0 or newer, but the lab would run '${wp_version:-nothing}'. Set SITECHORUS_E2E_WP." ;;
esac
# A lab's name is also its database's name, and every plugin checkout uses
# the same database server. The process ID keeps the names of two checks
# apart that start in the same second.
lab="cli-e2e-$(date +%H%M%S)-$$"
pll_lab="$lab-pll"
tmp=$(mktemp -d "${TMPDIR:-/tmp}/sitechorus-e2e.XXXXXXXX")
out="$tmp/out"
mkdir -p "$out" "$tmp/config" "$tmp/bin"
bin="$tmp/bin/sitechorus"

# The person's own logins are never touched.
export SITECHORUS_CONFIG="$tmp/config/config.yaml"
export SITECHORUS_AUTH_FILE="$tmp/config/credentials.json"
unset SITECHORUS_TOKEN SITECHORUS_SITE_URL SITECHORUS_SITE SITECHORUS_AUTH_HEADER

# sc NAME ARGS... runs sitechorus with stdout and stderr kept in $out/NAME.out
# and $out/NAME.err, and returns its exit code.
sc() {
	local name=$1 code=0
	shift
	printf '  sitechorus %s\n' "$*" >&2
	"$bin" "$@" >"$out/$name.out" 2>"$out/$name.err" || code=$?
	return "$code"
}

# must NAME ARGS... runs sitechorus and fails unless it exits 0.
must() {
	local name=$1 code=0
	sc "$@" || code=$?
	[ "$code" = 0 ] || fail "sitechorus ${*:2} exited $code: $(head -c 600 "$out/$name.err")"
}

# exits CODE NAME ARGS... runs sitechorus and fails unless it exits CODE.
exits() {
	local want=$1 code=0
	shift
	sc "$@" || code=$?
	[ "$code" = "$want" ] || fail "sitechorus ${*:2} exited $code, want $want: $(head -c 600 "$out/$1.err")"
}

# check WHAT GOT WANT
check() {
	[ "$2" = "$3" ] || fail "$1: got '$2', want '$3'"
}

# field NAME FILTER reads a value from a JSON capture.
field() { jq -r "$2" "$out/$1.out"; }

# free_port prints a random port from 20000 to 29999 on which nothing
# listens. The check passes it to tools/lab.sh itself, because it also runs
# against older plugin checkouts, whose lab.sh takes the first free port
# from 8461 on, some time before the lab's server starts, so that two
# checks with two checkouts could get the same one. Newer checkouts pick a
# random free port from the same range themselves.
free_port() {
	local port listening
	while :; do
		port=$((20000 + RANDOM % 10000))
		listening=$(ss -ltnH "( sport = :$port )") || return 1
		[ -n "$listening" ] || break
	done
	printf '%s' "$port"
}

# wp_lab ARGS... runs WP-CLI on the lab site.
wp_lab() { bash "$lab_sh" wp "$lab" -- "$@"; }

# printed_command NAME is the command a dry run's capture prints on its
# last line to start exactly that run, without the leading "sitechorus".
printed_command() {
	local line
	line=$(tail -n 1 "$out/$1.out")
	[[ "$line" == "  sitechorus "* ]] || fail "The dry run printed no command to start the run: $(cat "$out/$1.out")"
	printf '%s' "${line#  sitechorus }"
}

# run_printed NAME COMMAND [ARGS...] runs a command line as sitechorus
# printed it, quoting included, with ARGS after it, and fails unless it
# exits 0.
run_printed() {
	local name=$1 line=$2
	shift 2
	local args
	eval "args=($line)"
	must "$name" "${args[@]}" "$@"
}

# no_raw_json NAME... fails when a capture for people holds raw JSON: a
# line that opens an object or a list, or a quoted key.
no_raw_json() {
	local name f
	for name in "$@"; do
		for f in "$out/$name.out" "$out/$name.err"; do
			[ -s "$f" ] || continue
			if grep -Eq '^[[:space:]]*[{[]|"[a-z_]+": ' "$f"; then
				fail "$(basename "$f") shows raw JSON to people: $(grep -Em 3 '^[[:space:]]*[{[]|"[a-z_]+": ' "$f")"
			fi
		done
	done
}

# offers FLAG METHOD PATH succeeds when the lab's plugin offers a route: the
# discovery flag FLAG (if given) is not false and the served OpenAPI
# document lists the route. Otherwise $why says what is missing.
why=
offers() {
	local flag=$1 method=$2 path=$3
	if [ -n "$flag" ] && [ "$(jq -r --arg f "$flag" '.features[$f] | tostring' "$tmp/discovery.json")" = false ]; then
		why="the lab's discovery flag features.$flag is false"
		return 1
	fi
	if ! jq -e --arg p "$path" --arg m "$method" '.paths[$p][$m] != null' "$tmp/openapi.json" >/dev/null; then
		why="the lab's OpenAPI document has no $(printf '%s' "$method" | tr '[:lower:]' '[:upper:]') $path"
		return 1
	fi
}

# skip STEP REASON records a skipped step with its reason.
skips=()
skip() {
	printf 'SKIP %s: %s\n' "$1" "$2" >&2
	skips+=("$1: $2")
}

say "Building sitechorus"
go build -o "$bin" ./cmd/sitechorus

port=$(free_port) || fail "ss could not say which ports are free."
say "Creating the lab site $lab on port $port (plain seed, WordPress $wp_version)"
# The plugin's fake DeepL, when the checkout has one: the lab.sh of an older
# plugin stops on a flag it does not know.
lab_flags=()
if [ -f "$plugin_dir/tools/lab/fake-deepl.php" ]; then
	lab_flags+=(--fake-deepl)
fi
lab_created=1
bash "$lab_sh" create "$lab" --port "$port" --seed plain --wp "$wp_version" "${lab_flags[@]}" >"$tmp/lab-create.log" 2>&1 || {
	tail -20 "$tmp/lab-create.log" >&2
	fail "tools/lab.sh create did not finish."
}
labs_dir="${SITECHORUS_LAB_DIR:-$plugin_dir/.lab}/sites"
lab_dir="$labs_dir/$lab"
# shellcheck disable=SC1091
source "$lab_dir/lab.env"
site="http://127.0.0.1:$LAB_PORT"
wp_dir="$lab_dir/wordpress"
api="$site/wp-json/sitechorus/v1"
# The plugin's fake AI client backs WordPress AI without a provider, as
# eval task 16 installs it, and answers from the lab option
# sitechorus_lab_fake_ai_queue, so a run item can fail on purpose.
cp "$fake_ai" "$wp_dir/wp-content/mu-plugins/sitechorus-fake-ai-client.php"

# The labs record every device code and token they issue, so the leak check
# below knows exactly what to look for. The file stays in $tmp.
issued="$tmp/issued"
: >"$issued"
# record_issued WP_DIR installs the recorder on a lab.
record_issued() {
	local plugin="$1/wp-content/mu-plugins/sitechorus-cli-e2e-issued.php"
	capture_plugins+=("$plugin")
	cat >"$plugin" <<PHP
<?php
// Lab only: records the device codes and tokens SiteChorus issues for the
// sitechorus end-to-end check. Removed with the lab site.
add_filter(
	'rest_post_dispatch',
	static function ( \$response, \$server, \$request ) {
		if ( \$response instanceof WP_REST_Response && in_array( \$request->get_route(), array( '/sitechorus/v1/oauth/device', '/sitechorus/v1/oauth/token' ), true ) ) {
			\$data = \$response->get_data();
			foreach ( array( 'device_code', 'access_token', 'refresh_token' ) as \$key ) {
				if ( is_array( \$data ) && ! empty( \$data[ \$key ] ) && is_file( '$issued' ) ) {
					file_put_contents( '$issued', \$key . "\t" . \$data[ \$key ] . "\n", FILE_APPEND | LOCK_EX );
				}
			}
		}
		return \$response;
	},
	10,
	3
);
PHP
}
record_issued "$wp_dir"

# The default login leaves manage out; this check manages languages,
# settings and imports, so it asks for all four scopes.
scopes=read,write,translate,manage

# device_login NAME SITE PROFILE logs in to SITE as the saved site PROFILE
# through the device flow: it checks that the printed link carries the
# code, and approves the code with the four scopes as the lab admin, the
# way a person does in the browser.
device_login() {
	local name=$1 login_site=$2 profile=$3 code= link= status= nonce= approved= scope
	local jar="$tmp/cookies-$name"
	printf '  sitechorus login %s --no-browser --scope %s --name %s\n' "$login_site" "$scopes" "$profile" >&2
	"$bin" login "$login_site" --no-browser --scope "$scopes" --name "$profile" >"$out/$name.out" 2>"$out/$name.err" &
	login_pid=$!
	for _ in $(seq 1 60); do
		code=$(sed -n 's/^  Code: //p' "$out/$name.err")
		[ -n "$code" ] && break
		kill -0 "$login_pid" 2>/dev/null || break
		sleep 0.5
	done
	[ -n "$code" ] || fail "sitechorus login printed no code: $(cat "$out/$name.err")"
	# The line after the code says until when it works, and is not read as
	# a code.
	for _ in $(seq 1 20); do
		grep -q '^The code works until ' "$out/$name.err" && break
		sleep 0.25
	done
	grep -Eq '^The code works until [0-9]{2}:[0-9]{2}, about [0-9]+ minutes?\.$' "$out/$name.err" ||
		fail "sitechorus login does not say until when the code works: $(cat "$out/$name.err")"
	link=$(sed -n '2s/^  //p' "$out/$name.err")
	check "the login link with its code" "$link" "$login_site/wp-admin/admin.php?page=sitechorus-connect&user_code=$code"

	curl -sS -o /dev/null -c "$jar" "$login_site/wp-login.php"
	status=$(curl -sS -o /dev/null -w '%{http_code}' -b "$jar" -c "$jar" \
		--data-urlencode log=admin --data-urlencode pwd=password --data-urlencode testcookie=1 \
		--data-urlencode "redirect_to=$login_site/wp-admin/" "$login_site/wp-login.php")
	check "wp-admin login" "$status" 302
	# The link sitechorus printed opens the approval screen with the code.
	curl -sS -o "$tmp/connect-$name.html" -b "$jar" -c "$jar" "$link"
	grep -q "$code" "$tmp/connect-$name.html" || fail "The approval screen does not show the code."
	nonce=$(sed -n 's/.*name="sitechorus_connect_nonce" value="\([^"]*\)".*/\1/p' "$tmp/connect-$name.html" | head -1)
	[ -n "$nonce" ] || fail "The approval screen has no nonce."
	local approve=(--data-urlencode "sitechorus_connect_nonce=$nonce" --data-urlencode "user_code=$code" --data-urlencode sitechorus_decision=approve)
	for scope in ${scopes//,/ }; do
		approve+=(--data-urlencode "sitechorus_scopes[]=$scope")
	done
	approved=$(curl -sS -o /dev/null -w '%{http_code} %{redirect_url}' -b "$jar" -c "$jar" "${approve[@]}" "$link")
	case "$approved" in
		"302 "*result=approved*) ;;
		*) fail "The approval was not accepted: $approved" ;;
	esac

	for _ in $(seq 1 120); do
		kill -0 "$login_pid" 2>/dev/null || break
		sleep 1
	done
	kill -0 "$login_pid" 2>/dev/null && fail "sitechorus login did not finish within two minutes of the approval."
	local login_status=0
	wait "$login_pid" || login_status=$?
	login_pid=
	check "sitechorus login exit code" "$login_status" 0
}

say "Logging in to $site through the device flow"
device_login login "$site" e2e-main
no_raw_json login

say "Checking the login with whoami and doctor"
must whoami whoami --json
check "whoami credential source" "$(field whoami .credential_source)" stored
check "whoami scopes" "$(field whoami '.authentication.scopes | join(",")')" read,write,translate,manage
check "whoami client" "$(field whoami .authentication.client.id)" sitechorus-cli
must doctor doctor --json
check "doctor ok" "$(field doctor .ok)" true

say "Adding and launching German"
must editions-list editions list --json
main=$(field editions-list '.items[] | select(.main) | .id')
check "main edition" "$main" en
must editions-create editions create de --language de --locale de_DE --name German
must editions-launch editions launch de
must editions-show editions show de --json
check "German state" "$(field editions-show .state)" live
# French stays hidden next to German, for the checks of several languages
# and of launching and hiding with the plugin's words.
must editions-create-fr editions create fr --language fr --locale fr_FR --name French
must editions-show-fr editions show fr --json
check "French state" "$(field editions-show-fr .state)" hidden

say "Listing what is missing in German"
must content-missing content list --edition de --status missing --all --json
seeded=$(field content-missing '.items[] | select(.kind == "post" and .title == "Rye bread with a slow starter") | .id')
[ -n "$seeded" ] || fail "The seeded post is not listed as missing in German."
posts=$(field content-missing '[.items[] | select(.kind == "post")] | length')
[ "$posts" -ge 7 ] || fail "Only $posts seeded posts and pages are missing in German, want 7."

say "Linking a new German post to a seeded post"
new=$(bash "$lab_sh" wp "$lab" -- post create --post_title='Roggenbrot mit langsamem Sauerteig' --post_status=publish --porcelain)
[[ "$new" =~ ^[0-9]+$ ]] || fail "WP-CLI did not create the post: $new"
must link translations link post "$seeded" "$new:de"
# The real call prints the plugin's summary, which names the members by
# title.
grep -qF '"Rye bread with a slow starter" (English)' "$out/link.out" &&
	grep -qF '"Roggenbrot mit langsamem Sauerteig" (German)' "$out/link.out" &&
	grep -qF 'as translations of each other.' "$out/link.out" ||
	fail "translations link does not print the plugin's summary with titles: $(cat "$out/link.out")"
no_raw_json link
must show-new content show post "$new" --json
must show-seeded content show post "$seeded" --json
check "new post edition" "$(field show-new .edition)" de
# content show names every language's version by its title, null for a
# missing version.
check "every member has a title" "$(field show-seeded '[.members[] | has("title")] | all')" true
check "the title of every existing version" "$(field show-seeded '[.members[] | select(.id != null) | .title != null] | all')" true
check "the German version by its title" "$(field show-seeded .members.de.title)" "Roggenbrot mit langsamem Sauerteig"
group=$(field show-seeded .group)
[ "$group" != null ] || fail "The seeded post has no group after linking."
check "new post group" "$(field show-new .group)" "$group"
check "seeded post role" "$(field show-seeded .role)" original

say "Unlinking them again"
must unlink translations unlink post "$new" --confirm
# The real unlink prints the plugin's own summary of what it did: no
# dry-run heading, and not the line sitechorus prints for a plugin that
# sends none.
if [ ! -s "$out/unlink.out" ] || grep -q '^Dry run\.' "$out/unlink.out" ||
	grep -Eq '^Unlinked .+ from its translations\.$' "$out/unlink.out"; then
	fail "The real unlink does not print the plugin's own summary: $(cat "$out/unlink.out")"
fi
no_raw_json unlink
must show-unlinked content show post "$new" --json
check "new post group after unlinking" "$(field show-unlinked .group)" null

say "Checking where the site stands"
curl -sS -o "$tmp/openapi.json" "$api/openapi.json"
curl -sS -o "$tmp/discovery.json" "$api/"
jq -e .paths "$tmp/openapi.json" >/dev/null || fail "The lab serves no OpenAPI document."
must status-before status --json
check "status lists German" "$(field status-before '[.editions[] | select(.id == "de")] | length')" 1
# Every language carries its content policy, as a value and in the site's
# sentence, next to its update rule.
check "status gives every language its content policy" "$(field status-before '[.editions[] | (.content_policy | type) == "string" and (.content_policy_text | type) == "string" and (.content_policy_text | length) > 0] | all')" true
coverage_on=0
if offers "" get /coverage; then
	coverage_on=1
	check "status coverage" "$(field status-before .coverage_available)" true
	must coverage-before coverage --edition de --json
	up_before=$(field coverage-before '[.items[].up_to_date] | add // 0')
	# For people, coverage labels each row with its kind and prints the
	# site's counting sentence; status keeps the kinds apart too.
	must coverage-human coverage
	grep -Eq '^LANGUAGE +KIND +UP TO DATE' "$out/coverage-human.out" &&
		grep -Eq '^de +pages and posts ' "$out/coverage-human.out" &&
		grep -q '^Counts published ' "$out/coverage-human.out" ||
		fail "coverage shows no kind column or counting sentence: $(cat "$out/coverage-human.out")"
	must status-human status
	grep -Eq '^ +categories and tags ' "$out/status-human.out" && grep -q '^Counts published ' "$out/status-human.out" ||
		fail "status does not show categories and tags apart: $(cat "$out/status-human.out")"
	no_raw_json coverage-human status-human
	# In status --json each language's posts and terms add up to its
	# totals, and coverage_counted names what is counted.
	[ "$(field status-before '.coverage_counted.sentence | type')" = string ] || fail "status --json has no coverage_counted."
	split=$(field status-before '[.editions[] | select(.coverage != null) | .coverage as $c | ["total", "up_to_date", "outdated", "missing", "draft", "unknown_baseline", "words_to_translate"] | map(($c.posts[.] // 0) + ($c.terms[.] // 0) == $c[.]) | all] | all')
	check "status posts and terms add up to the totals" "$split" true
	check "status pages and posts of German" "$(field status-before '.editions[] | select(.id == "de") | .coverage.posts.kind')" post
else
	skip "coverage, and the counts in status" "$why"
	check "status without coverage" "$(field status-before .coverage_available)" false
fi

say "Listing an unpublished original"
# Runs with --status take published originals only, so the list for people
# shows each item's POST STATUS and says how many of the listed originals
# are not published.
unpublished=$(wp_lab post create --post_title='An unpublished original' --post_status=draft --porcelain)
[[ "$unpublished" =~ ^[0-9]+$ ]] || fail "WP-CLI did not create the draft post: $unpublished"
must unpublished content list --edition de --status missing --all
grep -Eq '^ID +KIND +TYPE +TITLE +EDITION +POST STATUS +STATUS$' "$out/unpublished.out" ||
	fail "content list --status missing has no POST STATUS column: $(head -3 "$out/unpublished.out")"
grep -Eq "^$unpublished +post +post +An unpublished original +[a-z-]+ +draft +missing$" "$out/unpublished.out" ||
	fail "content list does not show the draft original as a draft: $(cat "$out/unpublished.out")"
grep -Eq '^([0-9,]+ of these [0-9,]+ originals (is|are)|This original is) not published\. Runs with --status leave (it|them) out; ' "$out/unpublished.out" ||
	fail "content list does not say how many of the listed originals are not published: $(tail -3 "$out/unpublished.out")"
must unpublished-json content list --edition de --status missing --all --json
check "the draft original's post_status" "$(field unpublished-json "[.items[] | select(.kind == \"post\" and .id == $unpublished) | .post_status][0]")" draft
no_raw_json unpublished

say "A --jq filter that does not fit exits 1"
exits 1 jq-read editions list --jq '[.[] | {id, state}]'
check "jq on a read" "$(jq -r .code "$out/jq-read.err")" cli_jq_failed
jq -r .next_step.text "$out/jq-read.err" | grep -qF 'with --json instead of --jq' ||
	fail "The --jq error on a read does not point to --json: $(cat "$out/jq-read.err")"
[ ! -s "$out/jq-read.out" ] || fail "A --jq filter that does not fit wrote to stdout: $(cat "$out/jq-read.out")"

say "Copying a short post with a link into German"
short=$(wp_lab post create --post_title='A short note with a link' --post_status=publish \
	--post_content='<!-- wp:paragraph --><p>Read <a href="https://example.org/guide/">the guide</a> before you start.</p><!-- /wp:paragraph -->' --porcelain)
[[ "$short" =~ ^[0-9]+$ ]] || fail "WP-CLI did not create the short post: $short"
if offers "" post '/content/{kind}/{id}/translations'; then
	must copy translations add "$short" --edition de --json
	copied=$(field copy .post_id)
	must show-copy content show post "$copied" --json
	check "copy edition" "$(field show-copy .edition)" de
	check "copy post status" "$(field show-copy .post_status)" draft
else
	skip "translations add" "$why"
fi

say "Marking a translation linked by hand as up to date"
summer_en=$(wp_lab post create --post_title='Watering in summer' --post_status=publish \
	--post_content='<!-- wp:paragraph --><p>Water early in the morning.</p><!-- /wp:paragraph -->' --porcelain)
summer_de=$(wp_lab post create --post_title='Gießen im Sommer' --post_status=publish \
	--post_content='<!-- wp:paragraph --><p>Gieße früh am Morgen.</p><!-- /wp:paragraph -->' --porcelain)
must link-summer translations link post "$summer_en" "$summer_de:de"
must show-unchecked content show post "$summer_de" --json
check "a translation linked by hand" "$(field show-unchecked .status)" unknown_baseline
if offers segments post '/content/{kind}/{id}/mark-up-to-date'; then
	must mark mark-up-to-date "$summer_en" --edition de --json
	must show-marked content show post "$summer_de" --json
	check "status after mark-up-to-date" "$(field show-marked .status)" up_to_date
else
	skip "mark-up-to-date" "$why"
fi

say "Translating a long post part by part"
long_content=$(for i in $(seq 1 210); do printf '<!-- wp:paragraph --><p>Paragraph %d of the long guide.</p><!-- /wp:paragraph -->\n\n' "$i"; done)
long=$(wp_lab post create --post_title='The long guide' --post_status=publish --post_content="$long_content" --porcelain)
[[ "$long" =~ ^[0-9]+$ ]] || fail "WP-CLI did not create the long post: $long"
# translate NAME FILE turns the parts in a capture into a translation that
# keeps every marker: a prefix on every text.
translate() { jq '.segments |= map(if (.text | type) == "string" then .text = "DE: " + .text else . end)' "$out/$1.out" >"$2"; }
if offers segments get '/content/{kind}/{id}/segments' && offers segments put '/content/{kind}/{id}/translations/{edition}/segments'; then
	must parts segments get "$long" --edition de --json
	parts=$(field parts '.segments | length')
	[ "$parts" -gt 200 ] || fail "segments get returned $parts parts of the long post, want more than 200."
	# The notes say the language's form of address in a sentence.
	check "the parts' form of address in a sentence" "$(field parts '(.notes.form_of_address_text | type) == "string" and (.notes.form_of_address_text | length) > 0')" true
	translate parts "$tmp/parts-de.json"
	must apply segments apply "$long" --edition de --file "$tmp/parts-de.json" --status publish --json
	check "chunks sent" "$(field apply .chunks)" 2
	# The real call answers what it did in summary, and the joined answer of
	# a page sent in chunks keeps each chunk's sentences.
	check "the real apply's summary of each chunk" "$(field apply '[.summary[]? | select(startswith("Applied "))] | length')" 2
	must show-long content show post "$long" --json
	check "long post in German" "$(field show-long .members.de.status)" up_to_date
	long_de=$(field show-long .members.de.id)

	must short-parts segments get "$short" --edition de --json
	field short-parts '[.segments[] | select((.text // "") | test("<1>"))] | length' | grep -qv '^0$' ||
		fail "The link in the short post is not a placeholder."
	translate short-parts "$tmp/short-de.json"
	must short-apply segments apply "$short" --edition de --file "$tmp/short-de.json" --status publish --json
	check "the real apply's summary" "$(field short-apply '.summary | type == "array" and length > 0')" true
	must show-short content show post "$short" --json
	check "short post in German" "$(field show-short .members.de.status)" up_to_date

	if offers segments get '/content/{kind}/{id}/sync'; then
		say "Changing the original and bringing the translation up to date"
		long_content=${long_content/Paragraph 5 of the long guide./Paragraph 5 of the long guide, revised.}
		wp_lab post update "$long" --post_content="$long_content" >/dev/null
		must diff diff "$long" --edition de --json
		check "status after the change" "$(field diff .status)" outdated
		[ "$(field diff '.change_set.changed | length')" -ge 1 ] || fail "diff shows no changed part."
		must changed segments get "$long" --edition de --only changed --json
		translate changed "$tmp/changed-de.json"
		must update segments apply "$long" --edition de --file "$tmp/changed-de.json" --json
		check "the real update's summary" "$(field update '.summary | type == "array" and length > 0')" true
		must show-updated content show post "$long" --json
		check "status after the update" "$(field show-updated .members.de.status)" up_to_date

		# A separator is no text: diff names it, and one command carries it
		# over without a source, a price or a yes.
		long_content+='<!-- wp:separator --><hr class="wp-block-separator has-alpha-channel-opacity"/><!-- /wp:separator -->'
		wp_lab post update "$long" --post_content="$long_content" >/dev/null
		must diff-outside diff "$long" --edition de
		grep -q ' new: separator$' "$out/diff-outside.out" || fail "diff does not name the new separator."
		grep -qF "Carry it out with: sitechorus sync $long --edition de --update" "$out/diff-outside.out" || fail "diff does not name the command that carries it over."
		must update-no-text sync "$long" --edition de --update --wait --json
		check "the source of an update without texts" "$(field update-no-text .source)" manual
		check "the update without texts" "$(field update-no-text .status)" "done"
		wp_lab post get "$long_de" --field=post_content | grep -q 'wp:separator' || fail "The separator did not reach the translation."
		must nothing-left sync "$long" --edition de --update --json
		check "an update of an up-to-date translation" "$(field nothing-left .job)" null
	else
		skip "diff, and segments get --only changed" "$why"
	fi

	if offers segments get '/content/{kind}/{id}/sync' && offers segments post '/content/{kind}/{id}/conflicts'; then
		say "Settling a decision about a hand edit"
		translated=$(wp_lab post get "$long_de" --field=post_content)
		wp_lab post update "$long_de" --post_content="${translated/DE: Paragraph 7 of the long guide./Absatz 7, von Hand übersetzt.}" >/dev/null
		long_content=${long_content/Paragraph 7 of the long guide./Paragraph 7 of the long guide, revised.}
		wp_lab post update "$long" --post_content="$long_content" >/dev/null
		must conflicts conflicts list "$long" --edition de --json
		key=$(field conflicts '.segments[0].key')
		[ -n "$key" ] && [ "$key" != null ] || fail "conflicts list shows no decision after a hand edit."
		must resolve-dry-run conflicts resolve "$long" --edition de --part "$key" --keep --dry-run --json
		check "the decision's dry run" "$(field resolve-dry-run .dry_run)" true
		must resolve conflicts resolve "$long" --edition de --part "$key" --keep --json
		# The dry run answers where the translation then stands, as the
		# real call then answers it.
		check "the decision's dry run answers the status afterwards" "$(field resolve-dry-run .status)" "$(field resolve .status)"
		must conflicts-after conflicts list "$long" --edition de --json
		check "decisions left" "$(field conflicts-after '.segments | length')" 0
		wp_lab post get "$long_de" --field=post_content | grep -q 'von Hand' || fail "The hand edit was not kept."
	else
		skip "conflicts list, conflicts resolve --keep" "$why"
	fi
else
	skip "segments get, segments apply, diff, conflicts" "$why"
fi
skip "sync --discard-pending" "the lab drops no pending update on purpose; the fake-site tests cover it"

say "Two originals in German and French at once, as drafts first, then published"
if offers segments get '/content/{kind}/{id}/segments' && offers segments put '/content/{kind}/{id}/translations/{edition}/segments'; then
	pair_one=$(wp_lab post create --post_title='Sowing radishes' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Sow radishes in rows a hand apart.</p><!-- /wp:paragraph -->' --porcelain)
	pair_two=$(wp_lab post create --post_title='Thinning carrots' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Thin the carrots when they are a finger long.</p><!-- /wp:paragraph -->' --porcelain)
	pair="$pair_one,$pair_two"
	must pair-get segments get "$pair" --edition de,fr --out "$tmp/pair-todo.json" --json
	check "documents of two originals in two languages" "$(field pair-get '[.documents[] | "\(.source_id):\(.target_edition)"] | join(" ")')" "$pair_one:de $pair_one:fr $pair_two:de $pair_two:fr"
	jq '.documents |= map(.segments |= map(if (.text | type) == "string" then .text = (.text + " (" + "translated" + ")") else . end))' "$tmp/pair-todo.json" >"$tmp/pair-done.json"
	must pair-dry-run segments apply "$pair" --edition de,fr --file "$tmp/pair-done.json" --dry-run
	grep -q '^Dry run. The site would:$' "$out/pair-dry-run.out" && grep -q '^Next: Visitors do not see drafts.' "$out/pair-dry-run.out" ||
		fail "The dry run of several originals does not show the plugin's summary and next step: $(cat "$out/pair-dry-run.out")"
	# Without --status the new translations are drafts, and the human output
	# ends with the plugin's next step.
	must pair-apply segments apply "$pair" --edition de,fr --file "$tmp/pair-done.json" --idempotency-key "e2e-pair-$lab"
	tail -n 1 "$out/pair-apply.out" | grep -q '^Next: Visitors do not see drafts.' ||
		fail "The draft's human output does not end with the plugin's next step: $(cat "$out/pair-apply.out")"
	[ "$(grep -c '^Next: ' "$out/pair-apply.out")" = 4 ] || fail "Not every new draft has its next step: $(cat "$out/pair-apply.out")"
	# For people each original and language prints the plugin's summary of
	# the real call and then its status, without the dry run's heading and
	# without the CLI's own line for plugins that send no summary.
	[ "$(grep -Ec '^Created a (German|French) draft of ".*" and linked it as its translation\.$' "$out/pair-apply.out")" = 4 ] &&
		[ "$(grep -Ec '^Applied [0-9,]+ parts?\.$' "$out/pair-apply.out")" = 4 ] &&
		[ "$(grep -c '^Status: draft\.$' "$out/pair-apply.out")" = 4 ] ||
		fail "The real apply does not print the plugin's summary and a status line for each draft: $(cat "$out/pair-apply.out")"
	if grep -Eq '^(Dry run\.|Updated ")' "$out/pair-apply.out"; then
		fail "The real apply prints a dry run's heading or the CLI's own line: $(cat "$out/pair-apply.out")"
	fi
	must pair-draft content show post "$pair_one" --json
	check "a new translation from parts" "$(field pair-draft .members.fr.status)" draft
	# The same parts with --status publish publish the drafts.
	must pair-publish segments apply "$pair" --edition de,fr --file "$tmp/pair-done.json" --status publish --json
	check "results of two originals in two languages" "$(field pair-publish '[.results[] | "\(.source_id):\(.edition)"] | join(" ")')" "$pair_one:de $pair_one:fr $pair_two:de $pair_two:fr"
	check "the real apply's summary of each result" "$(field pair-publish '[.results[] | .summary | type == "array" and length > 0] | all')" true
	for edition in de fr; do
		must "pair-diff-$edition" diff "$pair_two" --edition "$edition" --json
		check "$edition translation after --status publish" "$(field "pair-diff-$edition" .status)" up_to_date
	done
	no_raw_json pair-dry-run pair-apply
else
	skip "segments get and apply with several originals" "$why"
fi

say "Launching and hiding French with the plugin's words"
must fr-launch-dry-run editions launch fr --dry-run --json
terms_missing=$(field fr-launch-dry-run '.facts.terms.missing')
[[ "$terms_missing" =~ ^[0-9]+$ ]] || fail "The launch's dry run counts no categories and tags in facts.terms: $(head -c 600 "$out/fr-launch-dry-run.out")"
must fr-launch editions launch fr
grep -q '^French is live at ' "$out/fr-launch.out" || fail "The launch does not print the plugin's summary: $(cat "$out/fr-launch.out")"
# The launch says what visitors see of categories and tags without a
# version, in the plugin's singular or plural wording.
if [ "$terms_missing" -gt 0 ]; then
	grep -Eq 'categor(y or tag has|ies and tags have) no French version yet' "$out/fr-launch.out" ||
		fail "The launch does not say that $terms_missing categories and tags have no French version: $(cat "$out/fr-launch.out")"
else
	skip "the launch's sentence about categories and tags" "every category and tag has a French version, so the launch has nothing to say about them"
fi
must fr-hide-dry-run editions hide fr --dry-run
grep -q '^Visitors get a 404 on French pages until you make French live again\. ' "$out/fr-hide-dry-run.out" &&
	grep -q 'public in French now\.$' "$out/fr-hide-dry-run.out" ||
	fail "The dry run of the hide does not print its facts: $(cat "$out/fr-hide-dry-run.out")"
must fr-hide editions hide fr
grep -q '^French is hidden\. Visitors get a 404 on French pages' "$out/fr-hide.out" || fail "The hide does not print the plugin's summary: $(cat "$out/fr-hide.out")"
must fr-hidden editions show fr --json
check "French after the hide" "$(field fr-hidden .state)" hidden
no_raw_json fr-launch fr-hide-dry-run fr-hide

say "Translation sources and runs"
if offers jobs get /sources; then
	must sources sources list --json
	check "the manual source" "$(field sources '.items[] | select(.id == "manual") | .id')" manual
	field sources '.items[] | "    \(.id): ready \(.ready), reason \(.reason)"' >&2
	must source-manual sources show manual --json
	check "sources show" "$(field source-manual .id)" manual
	ai_listed=$(field sources '[.items[] | select(.id == "wordpress-ai")] | length')
	ai_ready=$(field sources '.items[] | select(.id == "wordpress-ai") | .ready | tostring')
	if [ "$ai_listed" = 1 ] && offers jobs patch '/sources/{id}'; then
		must source-cap sources set wordpress-ai --cap 12345 --json
		must source-ai sources show wordpress-ai --json
		check "WordPress AI cap" "$(field source-ai .usage.cap)" 12345
		must source-ai-human sources show wordpress-ai
		grep -q "^Monthly cap: *12,345 words$" "$out/source-ai-human.out" || fail "sources show does not show the cap: $(cat "$out/source-ai-human.out")"
		grep -q "^Automatic updates: *off$" "$out/source-ai-human.out" || fail "sources show does not say whether the source updates by itself: $(cat "$out/source-ai-human.out")"
		must source-uncap sources set wordpress-ai --cap none --json
	else
		skip "sources set" "${why:-the lab lists no WordPress AI source}"
	fi
	if [ "$ai_listed" = 1 ] && offers jobs post '/sources/{id}/test'; then
		# The dry run asks the site what the check would do; it makes no
		# provider call.
		must source-test sources test wordpress-ai --dry-run --json
		check "sources test dry run" "$(field source-test .dry_run)" true
	else
		skip "sources test --dry-run" "${why:-the lab lists no WordPress AI source}"
	fi
else
	skip "sources list, sources show, sources set, sources test" "$why"
	ai_ready=
fi

if offers jobs post /jobs && offers jobs post /jobs/estimate && offers jobs get '/jobs/{id}'; then
	run_one=$(wp_lab post create --post_title='Run page one' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>The first page of the run.</p><!-- /wp:paragraph -->' --porcelain)
	run_two=$(wp_lab post create --post_title='Run page two' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>The second page of the run.</p><!-- /wp:paragraph -->' --porcelain)
	if [ "$coverage_on" = 1 ]; then
		must coverage-run-before coverage --edition de --json
		drafts_before=$(field coverage-run-before '[.items[].draft] | add // 0')
	fi
	must run-manual translate "$run_one" "$run_two" --edition de --source manual --wait --json
	check "manual run" "$(field run-manual .status)" done
	manual_run=$(field run-manual .id)
	must run-one content show post "$run_one" --json
	[ "$(field run-one .members.de.id)" != null ] || fail "The manual run made no German copy of post $run_one."
	if [ "$coverage_on" = 1 ]; then
		must coverage-run-after coverage --edition de --json
		drafts_after=$(field coverage-run-after '[.items[].draft] | add // 0')
		[ "$drafts_after" -ge $((drafts_before + 2)) ] || fail "coverage counts $drafts_after German drafts after the manual run, want at least $((drafts_before + 2))."
	fi
	must jobs-list jobs list --json
	check "jobs list" "$(jq -r --arg id "$manual_run" '[.items[] | select(.id == $id)] | length' "$out/jobs-list.out")" 1
	must jobs-show jobs show "$manual_run" --json
	check "jobs show items" "$(field jobs-show '.items | length')" 2
	if offers jobs post '/jobs/{id}/cancel'; then
		# The run has ended, so the site refuses to stop it.
		exits 1 jobs-cancel jobs cancel "$manual_run" --dry-run --json
		check "jobs cancel of a finished run" "$(jq -r .code "$out/jobs-cancel.err")" sitechorus_job_finished
	else
		skip "jobs cancel --dry-run" "$why"
	fi

	# The lab runs WordPress 7 with the fake AI client, so WordPress AI must
	# work: the paid block runs, and never skips. A source not checked yet
	# is checked once; the check reaches only the fake AI client.
	if [ "$ai_ready" = null ]; then
		must source-ai-check sources test wordpress-ai --json
		must sources-checked sources list --json
		ai_ready=$(field sources-checked '.items[] | select(.id == "wordpress-ai") | .ready | tostring')
	fi
	[ "$ai_ready" = true ] || fail "WordPress AI is not ready on the WordPress $wp_version lab with the fake AI client: $(field sources '.items[] | select(.id == "wordpress-ai") | .reason')"

	say "The paid path with WordPress AI: dry run, estimate, the printed command, a failed item and its retry"
	paid_one=$(wp_lab post create --post_title='Sowing beans in May' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Sow the beans when the soil is warm.</p><!-- /wp:paragraph -->' --porcelain)
	paid_two=$(wp_lab post create --post_title='Harvesting beans in July' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Pick the beans while they are young.</p><!-- /wp:paragraph -->' --porcelain)
	# 1. The dry run, for people: the plugin's words and the command that
	# starts exactly this run.
	must paid-dry-run translate "$paid_one" "$paid_two" --edition de --source wordpress-ai --dry-run
	grep -q 'into German with WordPress AI: ' "$out/paid-dry-run.out" || fail "The dry run does not name the run in words: $(cat "$out/paid-dry-run.out")"
	confirm=$(printed_command paid-dry-run)
	estimate=$(sed -n 's/.* --confirm-estimate \([0-9A-Za-z]*\) --yes.*/\1/p' <<<"$confirm")
	[ -n "$estimate" ] || fail "The dry run printed no command with --confirm-estimate: $(cat "$out/paid-dry-run.out")"
	# 2. The estimate, for people: not started, with its expiry.
	must paid-show-estimate jobs show "$estimate"
	grep -q "^$estimate is an estimate that was not started.$" "$out/paid-show-estimate.out" &&
		grep -q "^Estimate $estimate is valid until " "$out/paid-show-estimate.out" &&
		grep -qF "Start it with the command that made the estimate, adding --confirm-estimate $estimate --yes." "$out/paid-show-estimate.out" ||
		fail "jobs show does not show the estimate as not started: $(cat "$out/paid-show-estimate.out")"
	# 3. One failure for the fake AI client, queued after the dry run and
	# before the confirmation, as the plugin's browser tests do it; then
	# the printed command, run as printed.
	wp_lab option update sitechorus_lab_fake_ai_queue '["http_error"]' --format=json >/dev/null
	run_printed paid-confirm "$confirm"
	grep -q "^Started run $estimate: " "$out/paid-confirm.out" || fail "The printed command did not start the run: $(cat "$out/paid-confirm.out")"
	# 4. The run ends done with one failed item: exit 1, the plugin's
	# summary, the failed page by its title, and the retry named.
	exits 1 paid-wait jobs wait "$estimate"
	grep -qxF "Run: sitechorus jobs retry $estimate" "$out/paid-wait.err" || fail "jobs wait does not name the retry: $(cat "$out/paid-wait.err")"
	exits 1 paid-wait-json jobs wait "$estimate" --json
	check "jobs wait code" "$(jq -r .code "$out/paid-wait-json.err")" cli_run_incomplete
	check "the run with a failed item" "$(field paid-wait-json '.status + " " + (.progress.failed | tostring)')" "done 1"
	failed_title=$(field paid-wait-json '.items[] | select(.status == "failed") | .title')
	[ -n "$failed_title" ] || fail "The run lists no failed item with a title."
	grep -qF "post \"$failed_title\"" "$out/paid-wait.out" || fail "jobs wait does not name the failed page by its title: $(cat "$out/paid-wait.out")"
	grep -qF "1 failed." "$out/paid-wait.out" || fail "jobs wait does not print the run's summary: $(cat "$out/paid-wait.out")"
	must paid-show-run jobs show "$estimate"
	grep -qF "post \"$failed_title\"" "$out/paid-show-run.out" &&
		grep -qF "Retry the failed items with: sitechorus jobs retry $estimate" "$out/paid-show-run.out" ||
		fail "jobs show does not name the failed page and the retry: $(cat "$out/paid-show-run.out")"
	must paid-failed-list jobs list --status failed --json
	check "jobs list --status failed" "$(jq -r --arg id "$estimate" '[.items[] | select(.id == $id)] | length' "$out/paid-failed-list.out")" 1
	# 5. The retry: its own estimate, the printed command, and the wait.
	must paid-retry-dry-run jobs retry "$estimate" --dry-run
	retry=$(printed_command paid-retry-dry-run)
	run_printed paid-retry "$retry" --wait
	grep -qF ": 1 of 1 done." "$out/paid-retry.out" || fail "The retry did not finish its item: $(cat "$out/paid-retry.out")"
	# 6. No raw JSON in anything people read along the way.
	no_raw_json paid-dry-run paid-show-estimate paid-confirm paid-wait paid-show-run paid-retry-dry-run paid-retry

	say "Runs with nothing to do: a second retry, a selection that matches nothing, a version that is up to date"
	# nothing_to_do NAME REASON OUTCOME fails unless the capture for people
	# holds a line that ends with REASON, then OUTCOME, and nothing else: no
	# estimate, no command to start it and no question.
	nothing_to_do() {
		[ "$(wc -l <"$out/$1.out")" = 2 ] && [ ! -s "$out/$1.err" ] && [[ "$(cat "$out/$1.out")" == *"$2"$'\n'"$3" ]] ||
			fail "$1 does not say '$2' and '$3' and nothing else: $(cat "$out/$1.out" "$out/$1.err")"
	}
	# An answer with nothing to do has no run, changed nothing and says why.
	nothing_answer='[.job, .changed, (.note | type)] | map(tostring) | join(" ")'
	must nothing-runs-before jobs list --all --json
	# The failed item was retried above, so the same run has none left.
	nothing_failed="Nothing to retry: the failed items of run $estimate need nothing more."
	must nothing-retry-dry-run jobs retry "$estimate" --dry-run
	nothing_to_do nothing-retry-dry-run "$nothing_failed" "Nothing was changed."
	must nothing-retry jobs retry "$estimate"
	nothing_to_do nothing-retry "$nothing_failed" "No run was started."
	# No title matches the search, with a free and with a paid source.
	nothing_search='No title on this site says this'
	nothing_matches="Nothing to translate: nothing matches the selection."
	must nothing-translate-dry-run translate --edition de --status missing --search "$nothing_search" --source manual --dry-run
	nothing_to_do nothing-translate-dry-run "$nothing_matches" "Nothing was changed."
	must nothing-translate-json translate --edition de --status missing --search "$nothing_search" --source manual --json
	check "a free run of a selection that matches nothing" "$(field nothing-translate-json "$nothing_answer")" "null false string"
	must nothing-translate-wait translate --edition de --status missing --search "$nothing_search" --source wordpress-ai --yes --wait
	nothing_to_do nothing-translate-wait "$nothing_matches" "No run was started."
	# The paid path has just translated this page.
	must nothing-sync-dry-run sync "$paid_one" --edition de --update --source manual --dry-run
	nothing_to_do nothing-sync-dry-run "Already up to date." "Nothing was changed."
	must nothing-sync sync "$paid_one" --edition de --update --source manual
	nothing_to_do nothing-sync "Already up to date." "No run was started."
	must nothing-runs-after jobs list --all --json
	check "runs after the commands with nothing to do" "$(field nothing-runs-after '.items | length')" "$(field nothing-runs-before '.items | length')"

	say "A whole-site estimate into French, and what it counts beyond coverage"
	# A dry run with the fake AI client: nothing starts and nothing costs
	# money. --all also takes site parts and unpublished originals, which
	# coverage leaves out, and the estimate says how many of its words they
	# hold; people read that sentence under the estimate.
	must estimate-all-json translate --all --edition fr --source wordpress-ai --dry-run --json
	check "the whole-site estimate has outside_coverage" "$(field estimate-all-json '.estimate | has("outside_coverage")')" true
	must estimate-all translate --all --edition fr --source wordpress-ai --dry-run
	outside=$(field estimate-all-json '.estimate.outside_coverage.sentence // empty')
	if [ -n "$outside" ]; then
		grep -qxF "$outside" "$out/estimate-all.out" ||
			fail "The whole-site estimate does not print what it counts beyond coverage ($outside): $(cat "$out/estimate-all.out")"
		[ "$(grep -cxF "$outside" "$out/estimate-all.out")" = 1 ] || fail "The whole-site estimate prints its outside_coverage sentence more than once: $(cat "$out/estimate-all.out")"
	else
		skip "the whole-site estimate's outside_coverage sentence" "the estimate counts no site part and no unpublished original"
	fi
	no_raw_json estimate-all

	# The paid commands of single pages and parts, with WordPress AI.
	{
		say "Running WordPress AI with the lab's fake AI client"
		ai_one=$(wp_lab post create --post_title='An AI page' --post_status=publish \
			--post_content='<!-- wp:paragraph --><p>A page for the paid run.</p><!-- /wp:paragraph -->' --porcelain)
		must ai-estimate translate "$ai_one" --edition de --source wordpress-ai --dry-run --json
		estimate=$(field ai-estimate .estimate.id)
		[ -n "$estimate" ] && [ "$estimate" != null ] || fail "The dry run returned no estimate."
		must ai-start translate "$ai_one" --edition de --source wordpress-ai --confirm-estimate "$estimate" --yes --idempotency-key "e2e-ai-$lab" --json
		ai_run=$(field ai-start .job.id)
		must ai-again translate "$ai_one" --edition de --source wordpress-ai --confirm-estimate "$estimate" --yes --idempotency-key "e2e-ai-$lab" --json --include-meta
		check "repeated start" "$(field ai-again .data.job.id)" "$ai_run"
		check "repeated start replayed" "$(field ai-again .meta.idempotency.replayed)" true
		must ai-wait jobs wait "$ai_run" --json
		check "AI run" "$(field ai-wait .status)" done

		ai_two=$(wp_lab post create --post_title='Another AI page' --post_status=publish \
			--post_content='<!-- wp:paragraph --><p>The first paragraph.</p><!-- /wp:paragraph --><!-- wp:paragraph --><p>The second paragraph.</p><!-- /wp:paragraph -->' --porcelain)
		must add-estimate translations add "$ai_two" --edition de --source wordpress-ai --dry-run --json
		must add-run translations add "$ai_two" --edition de --source wordpress-ai --confirm-estimate "$(field add-estimate .estimate.id)" --yes --wait --json
		must show-ai-two content show post "$ai_two" --json
		ai_two_de=$(field show-ai-two .members.de.id)
		[ "$ai_two_de" != null ] || fail "translations add --source made no German translation."

		must rule-draft api patch /editions/de --field update_rule=draft --json
		wp_lab post update "$ai_two" --post_content='<!-- wp:paragraph --><p>The first paragraph, revised.</p><!-- /wp:paragraph --><!-- wp:paragraph --><p>The second paragraph.</p><!-- /wp:paragraph -->' >/dev/null
		must sync-update sync "$ai_two" --edition de --update --source wordpress-ai --yes --wait --json
		must diff-pending diff "$ai_two" --edition de --json
		[ "$(field diff-pending .pending_update)" != null ] || fail "The update was not kept as pending under the rule Save updates as drafts."
		must apply-pending sync "$ai_two" --edition de --apply-pending --json
		must show-applied content show post "$ai_two" --json
		check "status after applying the pending update" "$(field show-applied .members.de.status)" up_to_date
		must rule-publish api patch /editions/de --field update_rule=publish --json

		german=$(wp_lab post get "$ai_two_de" --field=post_content)
		wp_lab post update "$ai_two_de" --post_content="$(printf '%s' "$german" | perl -0pe 's/(.*<p>).*?(<\/p>)/$1Von Hand geschrieben.$2/s')" >/dev/null
		wp_lab post update "$ai_two" --post_content='<!-- wp:paragraph --><p>The first paragraph, revised.</p><!-- /wp:paragraph --><!-- wp:paragraph --><p>The second paragraph, revised.</p><!-- /wp:paragraph -->' >/dev/null
		must take-list conflicts list "$ai_two" --edition de --json
		key=$(field take-list '.segments[0].key')
		[ -n "$key" ] && [ "$key" != null ] || fail "conflicts list shows no decision after a hand edit."
		must take conflicts resolve "$ai_two" --edition de --part "$key" --take --source wordpress-ai --yes --wait --json
		must take-after conflicts list "$ai_two" --edition de --json
		check "decisions left after take" "$(field take-after '.segments | length')" 0
	}
else
	fail "The lab's plugin offers no translation runs: $why"
fi

if [ "$coverage_on" = 1 ]; then
	must status-after status --json
	must coverage-after coverage --edition de --json
	up_after=$(field coverage-after '[.items[].up_to_date] | add // 0')
	[ "$up_after" -gt "$up_before" ] || fail "coverage counts $up_after up-to-date translations in German, not more than the $up_before before."
fi

say "Settings, the glossary and the activity log"
if offers "" get /settings && offers "" patch /settings; then
	must settings-list settings set translatable_post_types post,page --json
	must settings-list-read settings get translatable_post_types --json
	check "translatable_post_types" "$(jq -c . "$out/settings-list-read.out")" '["post","page"]'
	must settings-default settings set translatable_post_types --default --json
	must settings-default-read settings get translatable_post_types --json
	check "translatable_post_types after --default" "$(jq -c . "$out/settings-default-read.out")" null
	if jq -e '.components.schemas.SettingsChanges.properties.glossary != null' "$tmp/openapi.json" >/dev/null; then
		printf '[{"term": "sourdough", "translations": {"de": "Sauerteig"}, "note": "Baking term."}]\n' >"$tmp/glossary.json"
		must glossary-dry-run settings set glossary --file "$tmp/glossary.json" --dry-run --json
		check "glossary dry run" "$(field glossary-dry-run .dry_run)" true
		must glossary-unchanged settings get glossary --json
		[ "$(jq '[.[] | select(.term == "sourdough")] | length' "$out/glossary-unchanged.out")" = 0 ] ||
			fail "The glossary dry run changed the glossary."
		must glossary settings set glossary --file "$tmp/glossary.json" --json
		must glossary-read settings get glossary --json
		check "glossary" "$(jq -c '[.[] | {term, de: .translations.de}]' "$out/glossary-read.out")" '[{"term":"sourdough","de":"Sauerteig"}]'
		settings_fields='["translatable_post_types","glossary"]'
	else
		skip "settings set glossary" "the lab's OpenAPI document has no glossary setting"
		settings_fields='["translatable_post_types"]'
	fi
	if offers "" get /activity; then
		must activity activity --limit 20 --json
		logged=$(jq -c '[.items[] | select(.action == "settings_changed") | .details.fields[]?] | unique' "$out/activity.out")
		missing=$(jq -n -c --argjson want "$settings_fields" --argjson got "$logged" '$want - $got')
		check "settings changes in the activity log" "$missing" '[]'
	else
		skip "activity" "$why"
	fi
else
	skip "settings get, settings set, activity" "$why"
fi

say "Images, links, reader choices, translating again and address words"
# openapi_has KEY succeeds when the lab's OpenAPI document names KEY as a
# field anywhere, and sets $why otherwise.
openapi_has() {
	jq -e --arg k "$1" 'any(.. | objects; has($k))' "$tmp/openapi.json" >/dev/null && return 0
	why="the lab's OpenAPI document names no field $1"
	return 1
}
# The plain seed has no images: two small PNGs from the media library, the
# first shown in a post that German gets through a bare list of parts. The
# image in the content has no alt text of its own, so its texts are the
# image's, which SiteChorus counts and fills.
printf '%s' 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==' | base64 -d >"$tmp/gate-sign.png"
cp "$tmp/gate-sign.png" "$tmp/gate-sign-de.png"
sign=$(wp_lab media import "$tmp/gate-sign.png" --title='Gate sign' --alt='A sign that says Garden' --caption='The sign at the gate' --porcelain)
sign_de=$(wp_lab media import "$tmp/gate-sign-de.png" --title='Gate sign in German' --alt='Ein Schild mit dem Wort Garten' --porcelain)
[[ "$sign" =~ ^[0-9]+$ && "$sign_de" =~ ^[0-9]+$ ]] || fail "WP-CLI did not import the images: $sign $sign_de"
sign_url=$(wp_lab eval "echo wp_get_attachment_url( $sign );")
gate_content="<!-- wp:image {\"id\":$sign} --><figure class=\"wp-block-image\"><img src=\"$sign_url\" alt=\"\" class=\"wp-image-$sign\"/></figure><!-- /wp:image --><!-- wp:paragraph --><p>The sign shows the way to the garden.</p><!-- /wp:paragraph --><!-- wp:paragraph --><p>Paint it again every spring.</p><!-- /wp:paragraph -->"
gate=$(wp_lab post create --post_title='The sign at the gate' --post_status=publish --post_content="$gate_content" --porcelain)
[[ "$gate" =~ ^[0-9]+$ ]] || fail "WP-CLI did not create the post with the image: $gate"

# A bare list of {key, hash, text} from a fresh segments get: sitechorus
# sends it with the batch of the parts it has just fetched. It applies, the
# same list applies again with --status publish, and once the original
# changed the site refuses that part.
if offers segments get '/content/{kind}/{id}/segments' && offers segments put '/content/{kind}/{id}/translations/{edition}/segments'; then
	must gate-parts segments get "$gate" --edition de --json
	jq '[.segments[] | select((.text | type) == "string") | {key, hash, text: ("DE: " + .text)}]' "$out/gate-parts.out" >"$tmp/gate-list.json"
	must bare-list segments apply "$gate" --edition de --file "$tmp/gate-list.json" --json
	check "a bare list applies" "$(field bare-list '(.applied | length) > 0 and (.rejected | length) == 0')" true
	must bare-list-publish segments apply "$gate" --edition de --file "$tmp/gate-list.json" --status publish --json
	check "the same bare list again with --status publish" "$(field bare-list-publish '(.applied | length) > 0 and (.rejected | length) == 0')" true
	must gate-show content show post "$gate" --json
	check "the German version after the bare list" "$(field gate-show '.members.de.post_status + " " + .members.de.status')" "publish up_to_date"
	wp_lab post update "$gate" --post_content="${gate_content/Paint it again every spring./Paint it again every second spring.}" >/dev/null
	must bare-list-moved-on segments apply "$gate" --edition de --file "$tmp/gate-list.json" --json
	check "the part whose original changed since" "$(field bare-list-moved-on '[.rejected[] | .code] | join(",")')" sitechorus_source_changed
	gate_de=1
else
	skip "segments apply with a bare list" "$why"
	gate_de=0
fi

# What needs a person, and each language's automatic translation and
# images, in status.
must status-images status --json
check "every language's auto_translate_new and images_missing" "$(field status-images '[.editions[] | has("auto_translate_new") and has("images_missing")] | all')" true
if offers "" get /status; then
	check "status --json carries attention" "$(field status-images '.attention | type')" array
	must status-images-human status
	if [ "$(field status-images '.attention | length')" -gt 0 ]; then
		grep -q '^Needs attention:$' "$out/status-images-human.out" || fail "status does not show what needs attention: $(cat "$out/status-images-human.out")"
	fi
	no_raw_json status-images-human
else
	skip "status's Needs attention list" "$why"
fi
if [ "$gate_de" = 1 ] && [ "$coverage_on" = 1 ]; then
	[ "$(field status-images '.editions[] | select(.id == "de") | .images_missing // 0')" -ge 1 ] ||
		fail "status counts no German image that needs texts: $(field status-images '.editions[] | select(.id == "de") | .images_missing')"
fi

if offers "" get /seo/links; then
	must seo-links seo links --edition de --json
	check "seo links counts the links" "$(field seo-links '(.links | type) == "number" and (.sentence | type) == "string"')" true
	must seo-links-human seo links --edition de
	no_raw_json seo-links-human
else
	skip "seo links" "$why"
fi
if offers "" get /seo/images; then
	must seo-images seo images --edition de --all --json
	check "seo images --all ends with next_cursor null" "$(field seo-images '.next_cursor')" null
	if [ "$gate_de" = 1 ]; then
		check "seo images lists the image without a German alt text" "$(field seo-images "[.items[] | select(.id == $sign)] | length")" 1
	fi
	must seo-images-human seo images --edition de
	no_raw_json seo-images-human
else
	skip "seo images" "$why"
fi

# Image texts with a source that fills them, and By hand, which cannot.
if [ "$gate_de" = 1 ] && openapi_has media_items; then
	must media-estimate translate --kind media --edition de --status missing --source wordpress-ai --dry-run --json
	[ "$(field media-estimate '.estimate.media_items // 0')" -ge 1 ] || fail "The estimate of German's image texts has no media_items: $(head -c 600 "$out/media-estimate.out")"
	must media-estimate-human translate --kind media --edition de --status missing --source wordpress-ai --dry-run
	[[ "$(printed_command media-estimate-human)" == *" --kind media"* ]] || fail "The printed start command leaves out --kind media: $(tail -n 1 "$out/media-estimate-human.out")"
	exits 1 media-manual translate --kind media --edition de --status missing --source manual --dry-run --json
	check "By hand fills no image texts" "$(jq -r .code "$out/media-manual.err")" sitechorus_media_unsupported
	no_raw_json media-estimate-human
else
	skip "translate --kind media" "${why:-no German page shows an image}"
fi

# An image version: dry run, the real call, the list, a refusal passed
# through, and the removal.
if offers "" put '/media/{id}/versions/{edition}'; then
	must media-set-dry-run media set-version "$sign" --edition de --image "$sign_de" --dry-run
	grep -q '^Dry run. The site would:$' "$out/media-set-dry-run.out" || fail "The image version's dry run has no dry-run heading: $(cat "$out/media-set-dry-run.out")"
	must media-set media set-version "$sign" --edition de --image "$sign_de" --json
	check "media set-version changed" "$(field media-set .changed)" true
	must media-versions media versions "$sign" --json
	check "the German version of the image" "$(field media-versions '[.versions[] | select(.edition == "de") | .image.id] | join(",")')" "$sign_de"
	exits 1 media-same media set-version "$sign" --edition de --image "$sign" --json
	check "an image as its own version" "$(jq -r '.code + " " + .details.reason' "$out/media-same.err")" "sitechorus_invalid_media_version same_image"
	must media-remove media remove-version "$sign" --edition de --json
	check "media remove-version changed" "$(field media-remove .changed)" true
	must media-versions-after media versions "$sign" --json
	check "no German version after the removal" "$(field media-versions-after '[.versions[] | select(.edition == "de")] | length')" 0
	no_raw_json media-set-dry-run
else
	skip "media set-version, media versions, media remove-version" "$why"
fi

# Where German readers live: the translator lines name the place, the site
# offers to translate German again, and "Not now" removes the offer.
if openapi_has translator_lines && offers "" patch /settings; then
	must readers-dry-run settings set translation_notes --edition de --readers Austria --dry-run
	must readers settings set translation_notes --edition de --readers Austria
	grep -q '^Translator lines for German now:$' "$out/readers.out" || fail "settings set does not show the new translator lines: $(cat "$out/readers.out")"
	must readers-lines editions show de --json
	check "the translator lines name the place" "$(field readers-lines '[.translator_lines[] | select(contains("Austria"))] | length > 0')" true
	no_raw_json readers-dry-run readers
	if offers "" post '/editions/{id}/dismiss-offer'; then
		must offer-status status --json
		check "notes_changed for German" "$(field offer-status '[.attention[] | select(.kind == "notes_changed" and .edition == "de")] | length')" 1
		must offer-dismiss-dry-run editions dismiss-offer de --dry-run
		grep -q '^Dry run. The site would:$' "$out/offer-dismiss-dry-run.out" || fail "The dismissal's dry run has no dry-run heading: $(cat "$out/offer-dismiss-dry-run.out")"
		must offer-dismiss editions dismiss-offer de --json
		check "editions dismiss-offer changed" "$(field offer-dismiss .changed)" true
		must offer-status-after status --json
		check "notes_changed for German after Not now" "$(field offer-status-after '[.attention[] | select(.kind == "notes_changed" and .edition == "de")] | length')" 0
	else
		skip "editions dismiss-offer" "$why"
	fi
else
	skip "settings set translation_notes --edition --readers, editions dismiss-offer" "$why"
fi

# Translating German again: the estimate's operation, the printed command,
# and By hand, which cannot.
if openapi_has include_edited; then
	must again-estimate translate --edition de --source wordpress-ai --again --dry-run --json
	check "the estimate translates again" "$(field again-estimate .estimate.operation)" again
	must again-estimate-human translate --edition de --source wordpress-ai --again --dry-run
	[[ "$(printed_command again-estimate-human)" == *" --again"* ]] || fail "The printed start command leaves out --again: $(tail -n 1 "$out/again-estimate-human.out")"
	exits 1 again-manual translate --edition de --source manual --again --dry-run --json
	check "By hand cannot translate again" "$(jq -r .code "$out/again-manual.err")" sitechorus_again_unsupported
	no_raw_json again-estimate-human
else
	skip "translate --again" "$why"
fi

# The fixed words at the start of German addresses, as a dry run. When
# the lab's permalinks start with no fixed words (Post name), the site
# ignores a front, so the dry run must not say that addresses move.
if openapi_has bases_main; then
	must bases-read settings get --json
	check "settings get --json carries bases_main" "$(field bases-read '.bases_main | type')" object
	must front-dry-run settings set bases --edition de --front thema --dry-run
	no_raw_json front-dry-run
	if [ "$(field bases-read '.bases_main.front | length')" = 0 ]; then
		grep -q 'No address would move' "$out/front-dry-run.out" || fail "the front's dry run says addresses move on a site without fixed words in its permalinks: $(cat "$out/front-dry-run.out")"
	fi
else
	skip "settings set bases --edition --front" "$why"
fi

# A finished run without a row in Needs attention has nothing to dismiss.
if offers "" post '/jobs/{id}/dismiss'; then
	must dismiss-dry-run jobs dismiss "$manual_run" --dry-run
	grep -qx 'Nothing to dismiss.' "$out/dismiss-dry-run.out" || fail "jobs dismiss of a run without a row does not say so: $(cat "$out/dismiss-dry-run.out")"
else
	skip "jobs dismiss" "$why"
fi

say "IndexNow, x-default, marking a copy, shared titles and the newer refusals"
# newer_answers is 1 when the lab's plugin knows IndexNow, and with it the
# other answers that came in the same plugin version.
newer_answers=0
if openapi_has indexnow; then
	newer_answers=1
fi
# schema_requires SCHEMA FIELD succeeds when the lab's OpenAPI document
# requires FIELD in SCHEMA, and sets $why otherwise.
schema_requires() {
	jq -e --arg s "$1" --arg f "$2" '(.components.schemas[$s].required // []) | index($f) != null' "$tmp/openapi.json" >/dev/null && return 0
	why="the lab's OpenAPI document does not require $2 in $1"
	return 1
}
if [ "$newer_answers" = 1 ]; then
	# 1. Off, as a new site has it.
	must indexnow-off settings get indexnow
	grep -q '^Off\. ' "$out/indexnow-off.out" || fail "settings get indexnow does not say that it is off: $(cat "$out/indexnow-off.out")"
	must indexnow-off-json settings get indexnow --json
	check "IndexNow on a new site" "$(field indexnow-off-json .enabled)" false
	# 2. On, as a dry run without a key yet, then for real with the key
	# file, whose address answers with the key.
	must indexnow-on-dry-run settings set indexnow true --dry-run
	grep -qx 'SiteChorus would tell search engines about new and changed pages (IndexNow).' "$out/indexnow-on-dry-run.out" ||
		fail "The dry run of turning IndexNow on does not print the site's sentence: $(cat "$out/indexnow-on-dry-run.out")"
	must indexnow-on-dry-run-json settings set indexnow true --dry-run --json
	check "the key file on the dry run that turns IndexNow on" "$(field indexnow-on-dry-run-json .settings.indexnow.key_url)" null
	must indexnow-on settings set indexnow true
	grep -qx 'SiteChorus now tells search engines about new and changed pages (IndexNow).' "$out/indexnow-on.out" ||
		fail "Turning IndexNow on does not print the site's sentence: $(cat "$out/indexnow-on.out")"
	must indexnow-read settings get indexnow --json
	key_url=$(field indexnow-read .key_url)
	[[ "$key_url" =~ ^$site/([A-Za-z0-9-]{8,128})\.txt$ ]] || fail "The key file's address is not on the site: $key_url"
	key=${BASH_REMATCH[1]}
	check "the key file answers with the key" "$(curl -sS "$key_url")" "$key"
	must indexnow-read-human settings get indexnow
	grep -qx "Key file: $key_url" "$out/indexnow-read-human.out" || fail "settings get indexnow does not show the key file: $(cat "$out/indexnow-read-human.out")"
	# 3. x-default on hidden French, and French's launch dry run, which
	# names IndexNow and x-default with their sentences.
	must x-default-fr settings set x_default fr
	grep -qx 'French is hidden. Pages get no x-default link until French goes live.' "$out/x-default-fr.out" ||
		fail "x-default on hidden French does not print the site's sentence: $(cat "$out/x-default-fr.out")"
	must fr-launch-search-engines editions launch fr --dry-run --json
	check "the launch's facts about search engines" "$(field fr-launch-search-engines '"\(.facts.indexnow) \(.facts.x_default)"')" "true true"
	must fr-launch-search-engines-human editions launch fr --dry-run
	grep -qx 'SiteChorus also tells them through IndexNow a few minutes after the launch.' "$out/fr-launch-search-engines-human.out" &&
		grep -qx 'French is the default version for search engines (x-default), so after the launch, pages with a version in French name it as the default.' "$out/fr-launch-search-engines-human.out" ||
		fail "The launch's dry run does not name IndexNow and x-default: $(cat "$out/fr-launch-search-engines-human.out")"
	# 4. The lab's own step stores a made-up key and a last request that
	# IndexNow accepted; nothing is sent.
	wp_lab eval-file "$plugin_dir/tools/lab/settings-scenario.php" indexnow on >"$tmp/indexnow-lab.log" 2>&1 ||
		fail "The lab step indexnow on failed: $(cat "$tmp/indexnow-lab.log")"
	must indexnow-last settings get indexnow
	grep -qx 'Last request: Told search engines about 12 new or changed pages.' "$out/indexnow-last.out" ||
		fail "settings get indexnow does not show the last request: $(cat "$out/indexnow-last.out")"
	# 5. Both back as they were.
	must x-default-back settings set x_default --default
	must indexnow-back settings set indexnow false
	grep -qx 'SiteChorus no longer tells search engines about changes (IndexNow).' "$out/indexnow-back.out" ||
		fail "Turning IndexNow off does not print the site's sentence: $(cat "$out/indexnow-back.out")"
	wp_lab eval-file "$plugin_dir/tools/lab/settings-scenario.php" indexnow off >"$tmp/indexnow-lab.log" 2>&1 ||
		fail "The lab step indexnow off failed: $(cat "$tmp/indexnow-lab.log")"
	must indexnow-gone settings get indexnow --json
	check "IndexNow after the lab step off" "$(field indexnow-gone '"\(.enabled) \(.key_url) \(.last)"')" "false null null"
	must x-default-gone settings get x_default --json
	check "x-default after --default" "$(jq -c . "$out/x-default-gone.out")" null
	no_raw_json indexnow-off indexnow-on-dry-run indexnow-on indexnow-read-human x-default-fr fr-launch-search-engines-human indexnow-last x-default-back indexnow-back
else
	skip "settings get|set indexnow and x_default, the launch's search engine facts" "$why"
fi

# A copy keeps the original's text in every part, so the marking's dry run
# counts the parts, lists them with the next step, and the real mark goes
# ahead all the same.
if openapi_has same_as_original && offers "" post '/content/{kind}/{id}/translations'; then
	mulch=$(wp_lab post create --post_title='Mulching the beds in autumn' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Spread the mulch after the first rain.</p><!-- /wp:paragraph --><!-- wp:paragraph --><p>Keep it a hand away from the stems.</p><!-- /wp:paragraph -->' --porcelain)
	[[ "$mulch" =~ ^[0-9]+$ ]] || fail "WP-CLI did not create the post to copy: $mulch"
	must mulch-copy translations add "$mulch" --edition de --json
	must mark-same-dry-run mark-up-to-date "$mulch" --edition de --dry-run
	grep -q '^Dry run. The site would:$' "$out/mark-same-dry-run.out" &&
		grep -Eq '^[0-9,]+ parts? still ha(s|ve) the same text as the English original' "$out/mark-same-dry-run.out" &&
		grep -Eq "^Parts that still have the original's text \([0-9,]+( of [0-9,]+)?\):$" "$out/mark-same-dry-run.out" &&
		grep -Eq '^  title +Mulching the beds in autumn$' "$out/mark-same-dry-run.out" &&
		grep -qx 'Next: Compare these parts with the original, translate them and send them back with segments apply.' "$out/mark-same-dry-run.out" &&
		grep -qx "Run: sitechorus segments get $mulch --edition de" "$out/mark-same-dry-run.out" ||
		fail "The marking's dry run does not count and list the parts with the original's text: $(cat "$out/mark-same-dry-run.out")"
	must mark-same-dry-run-json mark-up-to-date "$mulch" --edition de --dry-run --json
	check "same_as_original on the dry run" "$(field mark-same-dry-run-json '.same_as_original.count > 0 and (.same_as_original.parts | length) > 0')" true
	# The copy stays a draft, so its state stays draft too: the site's own
	# sentence says that the mark was recorded.
	must mark-same mark-up-to-date "$mulch" --edition de
	grep -Eq '^[0-9,]+ parts? still had the same text as the English original' "$out/mark-same.out" &&
		grep -Eq '^Marked .+ as up to date: ' "$out/mark-same.out" &&
		grep -qx "Run: sitechorus segments get $mulch --edition de" "$out/mark-same.out" ||
		fail "The real mark does not say that it was recorded and name the parts it left as they were: $(cat "$out/mark-same.out")"
	no_raw_json mark-same-dry-run mark-same
else
	skip "mark-up-to-date with parts that still have the original's text" "$why"
fi

# Two published English pages with one title.
if offers "" get /seo/titles; then
	for _ in 1 2; do
		shared=$(wp_lab post create --post_title='E2E shared title' --post_status=publish --post_content='<!-- wp:paragraph --><p>One of two.</p><!-- /wp:paragraph -->' --porcelain)
		[[ "$shared" =~ ^[0-9]+$ ]] || fail "WP-CLI did not create a post with the shared title: $shared"
	done
	must titles seo titles --edition "$main" --all --json
	check "seo titles --all ends with next_cursor null" "$(field titles .next_cursor)" null
	check "the shared title's pages" "$(field titles '[.items[] | select(.title == "E2E shared title") | .pages | length] | join(",")')" 2
	check "the shared title's originals" "$(field titles '[.items[] | select(.title == "E2E shared title") | .originals_differ] | join(",")')" false
	must titles-human seo titles --edition "$main" --all
	grep -Eq '^[0-9,]+ titles? (is|are each) used by more than one published English page' "$out/titles-human.out" &&
		grep -Eq '^TITLE +PAGES +ORIGINALS DIFFER$' "$out/titles-human.out" &&
		grep -Eq '^E2E shared title +2 +no$' "$out/titles-human.out" &&
		[ "$(grep -Ec '^  [0-9]+ +post +no original$' "$out/titles-human.out")" -ge 2 ] ||
		fail "seo titles does not show the shared title with its pages: $(cat "$out/titles-human.out")"
	no_raw_json titles-human
else
	skip "seo titles" "$why"
fi

# The site refuses a language ID without a letter, on the dry run too.
if [ "$newer_answers" = 1 ]; then
	exits 1 digits-id editions create 123 --language fr --locale fr_FR --name Digits --dry-run --json
	check "a language ID of digits" "$(jq -r .code "$out/digits-id.err")" sitechorus_invalid_edition_id
else
	skip "editions create with a language ID of digits" "$why"
fi

# An argument error names its code and the command's --help.
exits 1 usage-error seo titles --json
check "an argument error" "$(jq -r '.code + " " + .next_step.cli' "$out/usage-error.err")" "cli_usage sitechorus seo titles --help"

say "DeepL with the site's own key, how long records are kept, and activity after an erasure"
# deepl_offered succeeds when the lab's plugin lists DeepL among its sources
# and its settings say how long activity is kept, and sets $why otherwise.
deepl_offered() {
	if ! jq -e '.components.schemas.Settings.properties.keep_activity != null' "$tmp/openapi.json" >/dev/null; then
		why="the lab's OpenAPI document has no keep_activity in Settings"
		return 1
	fi
	offers jobs get /sources || return 1
	must deepl-sources sources list --json
	if [ "$(field deepl-sources '[.items[] | select(.id == "deepl")] | length')" != 1 ]; then
		why="the lab lists no DeepL source"
		return 1
	fi
}
# says NAME LINE fails unless the capture for people has exactly this line.
says() {
	grep -qxF -- "$2" "$out/$1.out" || fail "$1 does not say '$2': $(cat "$out/$1.out" "$out/$1.err")"
}
# shows NAME REGEX fails unless a line of the capture for people matches.
shows() {
	grep -Eq -- "$2" "$out/$1.out" || fail "$1 shows no line like '$2': $(cat "$out/$1.out" "$out/$1.err")"
}
deepl_keys="$tmp/deepl-keys"
: >"$deepl_keys"
if deepl_offered; then
	# Plugins that name the changed fields answer their own sentences for
	# a source's settings, which sitechorus prints; for older ones it makes
	# its own.
	site_words=0
	schema_requires SourceChanged fields && site_words=1
	# The two test keys the plugin's fake DeepL documents (a DeepL API Free
	# plan with 480,000 of 500,000 characters left, and a plan without a
	# limit) and a well-formed key it does not know. The files stay outside
	# $out, and the check at the end looks for the keys in everything
	# sitechorus printed.
	printf 'a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b3f9a:fx\n' >"$tmp/deepl-key.txt"
	printf 'b2c3d4e5-f6a7-4b8c-9d0e-1f2a3b4c7c2e\n' >"$tmp/deepl-paid-key.txt"
	printf '00000000-0000-4000-8000-000000000000:fx\n' >"$tmp/deepl-unknown-key.txt"
	cut -d: -f1 "$tmp/deepl-key.txt" "$tmp/deepl-paid-key.txt" "$tmp/deepl-unknown-key.txt" >"$deepl_keys"

	# 1. No key yet, in words.
	must deepl-none sources show deepl
	shows deepl-none '^Ready: +no: no key saved$'
	# 2. A key DeepL does not know is refused and not saved. A dry run would
	# pass, because it checks only the key's form.
	exits 1 deepl-unknown sources set deepl --secret api_key --json <"$tmp/deepl-unknown-key.txt"
	check "a key DeepL does not know" "$(jq -r .code "$out/deepl-unknown.err")" sitechorus_deepl_key_invalid
	must deepl-unknown-after sources show deepl --json
	check "no key saved after the refusal" "$(field deepl-unknown-after .key.saved)" false
	# 3. The test key, read from standard input: a dry run, then saved.
	must deepl-key-dry-run sources set deepl --secret api_key --dry-run <"$tmp/deepl-key.txt"
	if [ "$site_words" = 1 ]; then
		says deepl-key-dry-run 'Would save the DeepL key ending in 3f9a.'
	else
		says deepl-key-dry-run 'Would save the DeepL key. DeepL checks it when you save it without --dry-run.'
	fi
	must deepl-key-dry-run-after sources show deepl --json
	check "no key saved after the dry run" "$(field deepl-key-dry-run-after .key.saved)" false
	must deepl-key sources set deepl --secret api_key <"$tmp/deepl-key.txt"
	if [ "$site_words" = 1 ]; then
		says deepl-key 'Saved the DeepL key ending in 3f9a.'
	else
		says deepl-key 'Saved the DeepL key ending in 3f9a (DeepL API Free). 480,000 of 500,000 characters left on the plan.'
	fi
	# 4. The saved key by its last four characters, the plan, and the check
	# in the site's own sentence.
	must deepl-saved sources show deepl
	shows deepl-saved '^Ready: +yes$'
	shows deepl-saved '^Key: +ending in 3f9a \(DeepL API Free\), saved '
	shows deepl-saved '^Plan: +480,000 of 500,000 characters left, checked '
	must deepl-test sources test deepl
	says deepl-test 'DeepL accepted the key. 480,000 characters left on your DeepL plan.'
	# 5. The monthly cap, in characters.
	must deepl-cap sources set deepl --cap 100000
	if [ "$site_words" = 1 ]; then
		says deepl-cap 'Set the monthly cap of DeepL to 100,000 characters.'
	else
		says deepl-cap 'Updated DeepL: monthly cap 100,000 characters.'
	fi
	must deepl-capped sources show deepl
	shows deepl-capped '^Monthly cap: +100,000 characters$'
	# 6. The estimate says its characters and what is left on the plan.
	deepl_one=$(wp_lab post create --post_title='Storing carrots in sand' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Keep the carrots in a box of damp sand.</p><!-- /wp:paragraph -->' --porcelain)
	must deepl-estimate translate "$deepl_one" --edition de --source deepl --dry-run
	shows deepl-estimate 'into German with DeepL: 1 post, [0-9,]+ words, about [0-9,]+ characters\. DeepL counts characters against your plan\. Your DeepL plan has 480,000 characters left\.$'
	must deepl-estimate-json translate "$deepl_one" --edition de --source deepl --dry-run --json
	check "the estimate's characters and what is left" "$(field deepl-estimate-json '"\(.estimate.characters > .estimate.words) \(.estimate.allowance.left)"')" "true 480000"
	# 7. Exactly that estimate, started with the command it printed.
	deepl_run=$(sed -n 's/.* --confirm-estimate \([0-9A-Za-z]*\) --yes.*/\1/p' "$out/deepl-estimate.out")
	[ -n "$deepl_run" ] || fail "The DeepL dry run printed no command with --confirm-estimate: $(cat "$out/deepl-estimate.out")"
	run_printed deepl-start "$(printed_command deepl-estimate)"
	must deepl-wait jobs wait "$deepl_run" --json
	check "the DeepL run" "$(field deepl-wait '"\(.status) \(.unit) \(.spent == .estimate.characters and .spent > 0)"')" "done characters true"
	must deepl-show-run jobs show "$deepl_run"
	shows deepl-show-run '^Used: [0-9,]+ words, [0-9,]+ characters\.$'
	must deepl-translated content show post "$deepl_one" --json
	[ "$(field deepl-translated .members.de.id)" != null ] || fail "The DeepL run made no German version of post $deepl_one."
	must deepl-used sources show deepl --json
	check "the month's use of DeepL" "$(field deepl-used .usage.spent)" "$(field deepl-wait .spent)"
	# 8. A plan without characters: the item says why it failed, and the
	# next step says to wait for the plan and carries no command. Once DeepL
	# has characters again, here with the other test key, the retry the next
	# step names finishes the item.
	deepl_two=$(wp_lab post create --post_title='Drying beans' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Dry the beans in the shade for two weeks.</p><!-- /wp:paragraph -->' --porcelain)
	wp_lab option update sitechorus_lab_fake_deepl_mode used-up >/dev/null
	must used-up-estimate translate "$deepl_two" --edition de --source deepl --dry-run --json
	used_up=$(field used-up-estimate .estimate.id)
	must used-up-start translate "$deepl_two" --edition de --source deepl --confirm-estimate "$used_up" --yes --json
	exits 1 used-up-wait jobs wait "$used_up" --json
	check "an item of a plan that ran out" "$(field used-up-wait '[.items[] | "\(.status) \(.error.details.reason)"] | join(",")')" "failed quota_exceeded"
	check "jobs wait after the plan ran out" "$(jq -r '"\(.code) \(.next_step | has("cli"))"' "$out/used-up-wait.err")" "cli_run_incomplete false"
	exits 1 used-up-human jobs wait "$used_up"
	grep -qF 'Your DeepL plan has no characters left.' "$out/used-up-human.out" &&
		grep -qF "Next: Retry the failed items when your plan has characters again, or change your plan in your DeepL account. Then run: sitechorus jobs retry $used_up" "$out/used-up-human.err" ||
		fail "jobs wait does not say to wait for the plan: $(cat "$out/used-up-human.out" "$out/used-up-human.err")"
	must deepl-other-key sources set deepl --secret api_key <"$tmp/deepl-paid-key.txt"
	if [ "$site_words" = 1 ]; then
		says deepl-other-key 'Saved the DeepL key ending in 7c2e.'
	else
		says deepl-other-key 'Saved the DeepL key ending in 7c2e. Your DeepL plan has no character limit.'
	fi
	must used-up-retry jobs retry "$used_up" --yes --wait --json
	check "the retry with a plan that has characters" "$(field used-up-retry '"\(.status) \(.progress.failed)"')" "done 0"
	# 9. The key removed: a dry run, then for real.
	must deepl-remove-dry-run sources set deepl --remove-key --dry-run
	shows deepl-remove-dry-run '^Would remove the DeepL key\.'
	must deepl-still-saved sources show deepl --json
	check "the key after the dry run" "$(field deepl-still-saved .key.ends_with)" 7c2e
	must deepl-remove sources set deepl --remove-key
	shows deepl-remove '^Removed the DeepL key\.'
	must deepl-removed sources show deepl
	shows deepl-removed '^Ready: +no: no key saved$'
	no_raw_json deepl-none deepl-key-dry-run deepl-key deepl-saved deepl-test deepl-cap deepl-capped deepl-estimate deepl-start deepl-show-run used-up-human deepl-other-key deepl-remove-dry-run deepl-remove deepl-removed

	# 10. How long records are kept.
	must keep-activity-dry-run settings set keep_activity 2_years --dry-run
	says keep-activity-dry-run 'Set how long activity is kept to 2 years (was 1 year).'
	must keep-activity-unchanged settings get keep_activity --json
	check "keep_activity after the dry run" "$(field keep-activity-unchanged .)" 1_year
	must keep-activity settings set keep_activity 2_years
	says keep-activity 'How long activity is kept is now 2 years (was 1 year).'
	must keep-records-dry-run settings set keep_old_change_records 3_months --dry-run
	says keep-records-dry-run 'Set how long old change records are kept to 3 months (was 1 year).'
	must keep-records settings set keep_old_change_records 3_months
	says keep-records 'How long old change records are kept is now 3 months (was 1 year).'
	exits 1 keep-refused settings set keep_activity 5_years --json
	check "a value the site does not know" "$(jq -r .code "$out/keep-refused.err")" sitechorus_invalid_setting
	must keep-activity-read settings get keep_activity
	says keep-activity-read '2 years. Older entries are deleted once a day.'
	must keep-records-read settings get keep_old_change_records
	says keep-records-read '3 months. The current record of each translation is always kept.'
	no_raw_json keep-activity-dry-run keep-activity keep-records-dry-run keep-records keep-activity-read keep-records-read

	# 11. An administrator changes a setting with WP-CLI, and then their
	# personal data is erased, as Tools → Erase Personal Data does it.
	erased=$(wp_lab user create erased erased@example.com --role=administrator --porcelain)
	[[ "$erased" =~ ^[0-9]+$ ]] || fail "WP-CLI did not create the administrator: $erased"
	wp_lab --user=erased sitechorus settings set --keep-old-change-records=1_year >"$tmp/erased-settings.json" 2>&1 ||
		fail "The administrator could not change a setting with WP-CLI: $(cat "$tmp/erased-settings.json")"
	must activity-person activity --limit 20 --json
	entry=$(field activity-person "[.items[] | select(.action == \"settings_changed\" and .user_id == $erased and .channel == \"cli\")][0].id // empty")
	[ -n "$entry" ] || fail "Activity does not show the administrator's change: $(head -c 600 "$out/activity-person.out")"
	# WordPress calls an eraser page by page until it answers done, and
	# SiteChorus's removes what it finds over several pages.
	erased_any=false
	for page in $(seq 1 50); do
		wp_lab eval "\$e = apply_filters( 'wp_privacy_personal_data_erasers', array() ); echo wp_json_encode( call_user_func( \$e['sitechorus']['callback'], 'erased@example.com', $page ) );" >"$tmp/erased.json" 2>"$tmp/erased.err" ||
			fail "SiteChorus's eraser failed on page $page: $(cat "$tmp/erased.json" "$tmp/erased.err")"
		[ "$(jq -r .items_removed "$tmp/erased.json")" = true ] && erased_any=true
		[ "$(jq -r .done "$tmp/erased.json")" = true ] && break
	done
	check "SiteChorus's eraser is done" "$(jq -r .done "$tmp/erased.json")" true
	check "SiteChorus's eraser removed something" "$erased_any" true
	must activity-nobody activity --limit 20 --json
	check "the entry after the erasure" "$(jq -r --arg id "$entry" '.items[] | select((.id | tostring) == $id) | "\(.action) \(.user_id) \(.channel)"' "$out/activity-nobody.out")" "settings_changed 0 cli"
	must activity-nobody-human activity --limit 20
	shows activity-nobody-human ' UTC +WP-CLI +Changed how long old change records are kept\. '
	shows activity-nobody-human ' UTC +WP-CLI +Erased the personal data SiteChorus kept about a user: '
	if grep -q 'SiteChorus with WP-CLI' "$out/activity-nobody-human.out"; then
		fail "Activity credits SiteChorus with what a person did with WP-CLI: $(cat "$out/activity-nobody-human.out")"
	fi
	no_raw_json activity-nobody-human
else
	skip "sources set deepl, runs in characters, settings keep_activity and keep_old_change_records, activity after an erasure" "$why"
fi

say "Calling the MCP tools over standard input and output"
# One JSON-RPC message per line, as an agent's MCP client sends them.
coproc MCP { "$bin" mcp serve 2>"$out/mcp.err"; }
mcp_pid=$MCP_PID
mcp_send() { printf '%s\n' "$1" >&"${MCP[1]}"; }
mcp_call() {
	local name=$1 line=
	mcp_send "$2"
	IFS= read -r -t 60 line <&"${MCP[0]}" || fail "sitechorus mcp serve did not answer $name: $(cat "$out/mcp.err")"
	printf '%s\n' "$line" >"$out/$name.out"
}
mcp_call mcp-init '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"sitechorus-e2e","version":"1"}}}'
check "MCP server name" "$(field mcp-init .result.serverInfo.name)" sitechorus
mcp_send '{"jsonrpc":"2.0","method":"notifications/initialized"}'
mcp_call mcp-tools '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
check "MCP tools" "$(field mcp-tools '.result.tools | length')" 21
mcp_call mcp-editions '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"sitechorus_list_editions","arguments":{}}}'
check "MCP list_editions error" "$(field mcp-editions '.result.isError // false')" false
check "MCP list_editions main" "$(field mcp-editions '[.result.structuredContent.items[] | select(.main) | .id] | join(",")')" en
mcp_call mcp-status '{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"sitechorus_get_status","arguments":{}}}'
check "MCP get_status error" "$(field mcp-status '.result.isError // false')" false
check "MCP get_status coverage" "$(field mcp-status '.result.structuredContent.coverage_available')" "$([ "$coverage_on" = 1 ] && echo true || echo false)"
mcp_call mcp-launch '{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"sitechorus_launch_edition","arguments":{"id":"de"}}}'
check "MCP launch without confirm" "$(field mcp-launch '.result.structuredContent.code')" cli_confirmation_required
mcp_call mcp-launch-dry '{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"sitechorus_launch_edition","arguments":{"id":"de","dry_run":true}}}'
check "MCP launch dry run" "$(field mcp-launch-dry '.result.structuredContent.dry_run')" true
# The selection that matched nothing above is no error for a tool either:
# its estimate says why, and starting that estimate leaves no run.
nothing_arguments="\"editions\":[\"de\"],\"status\":\"missing\",\"search\":\"$nothing_search\",\"source\":\"wordpress-ai\""
mcp_call mcp-estimate '{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"sitechorus_estimate_job","arguments":{'"$nothing_arguments"'}}}'
check "MCP estimate_job error" "$(field mcp-estimate '.result.isError // false')" false
check "MCP estimate_job with nothing to do" "$(field mcp-estimate ".result.structuredContent | $nothing_answer")" "null false string"
nothing_estimate=$(field mcp-estimate '.result.structuredContent.estimate.id // empty')
[ -n "$nothing_estimate" ] || fail "sitechorus_estimate_job answered no estimate ID: $(cat "$out/mcp-estimate.out")"
mcp_call mcp-create '{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"sitechorus_create_job","arguments":{'"$nothing_arguments"',"confirm_estimate":"'"$nothing_estimate"'"}}}'
check "MCP create_job error" "$(field mcp-create '.result.isError // false')" false
check "MCP create_job with nothing to do" "$(field mcp-create ".result.structuredContent | $nothing_answer")" "null false string"
exec {MCP[1]}>&-
wait "$mcp_pid" || fail "sitechorus mcp serve exited with an error: $(cat "$out/mcp.err")"

say "Commands the plugin builds later"
# planned NAME METHOD PATH STEP... runs STEP once the lab serves the route,
# and prints a skip line until then.
planned() {
	local name=$1 method=$2 path=$3
	shift 3
	if offers "" "$method" "$path"; then
		"$@"
	else
		skip "$name" "$why"
	fi
}
strings_step() {
	# Before the first scan the list is empty and prints the plugin's next
	# step; the scan runs in the background, and --wait follows it.
	must strings-before strings list --edition de
	grep -q '^Next: ' "$out/strings-before.out" && grep -q '^Run: sitechorus strings scan$' "$out/strings-before.out" ||
		fail "strings list before the first scan does not print the plugin's next step: $(cat "$out/strings-before.out")"
	must strings-scan strings scan --dry-run --json
	must strings-scan-wait strings scan --wait --timeout 5m
	must strings-scan-status api get /strings/scan --json
	check "the scan after --wait" "$(field strings-scan-status .status)" done
	must strings-list strings list --edition de --limit 2 --json
	must strings-all strings list --edition de --all --json
	check "strings list --all keeps the fields of a page" "$(field strings-all 'keys | join(",")')" "$(field strings-list 'keys | join(",")')"
	local id
	id=$(field strings-list '.items[0].id // empty')
	if [ -n "$id" ]; then
		must strings-set strings set "$id" --edition de --text 'E2E Text' --dry-run --json
		# A --jq filter that does not fit the answer of a real write exits 1
		# and says that the change was made.
		exits 1 jq-write strings set "$id" --edition de --text 'E2E Text' --jq '.[0]'
		check "jq on a real write" "$(jq -r .code "$out/jq-write.err")" cli_jq_failed
		jq -r .error "$out/jq-write.err" | grep -q '^The change was made, but the --jq filter does not fit its answer: ' ||
			fail "The --jq error after a real write does not say that the change was made: $(cat "$out/jq-write.err")"
		[ ! -s "$out/jq-write.out" ] || fail "A --jq filter that does not fit wrote to stdout: $(cat "$out/jq-write.out")"
		# The real call prints the site's summary: what was saved, and
		# whether visitors see it.
		if schema_requires StringTranslated summary; then
			must strings-set-human strings set "$id" --edition de --text 'E2E Text 2'
			grep -q '^Saved "E2E Text 2" as the German text of "' "$out/strings-set-human.out" &&
				[ "$(grep -c . "$out/strings-set-human.out")" = 2 ] ||
				fail "The real strings set does not print the site's summary: $(cat "$out/strings-set-human.out")"
			no_raw_json strings-set-human
		else
			skip "the real strings set's summary" "$why"
		fi
	else
		skip "strings set" "the lab lists no strings"
	fi
	# Texts by their context: a word from the context of a listed text finds
	# only texts whose context holds it, and the counts follow the filter.
	local word
	word=$(field strings-all '[.items[].context // empty | select(test("^[A-Za-z]{3,}"))][0] // empty | capture("^(?<w>[A-Za-z]+)").w')
	if [ -n "$word" ]; then
		must strings-context strings list --edition de --context "$word" --all --json
		check "strings list --context finds texts" "$(field strings-context '(.items | length) > 0')" true
		check "strings list --context keeps to texts whose context holds $word" "$(jq -r --arg w "$word" '[.items[] | (.context // "") | ascii_downcase | contains($w | ascii_downcase)] | all' "$out/strings-context.out")" true
		check "the counts follow --context" "$(field strings-context '.counts.all == (.items | length)')" true
	else
		skip "strings list --context" "the lab lists no text with a context"
	fi
	# A text with plural forms takes one --plural per form, and a --text for
	# it exits 1 with a next step that names --plural that many times.
	local plural forms
	plural=$(field strings-all '[.items[] | select(.forms > 1)][0].id // empty')
	if [ -n "$plural" ]; then
		forms=$(field strings-all "[.items[] | select(.id == $plural)][0].forms")
		local forms_args=() i
		for ((i = 1; i <= forms; i++)); do
			forms_args+=(--plural "E2E form $i")
		done
		must strings-plural strings set "$plural" --edition de "${forms_args[@]}" --dry-run --json
		check "strings set --plural dry run" "$(field strings-plural .dry_run)" true
		exits 1 strings-plural-text strings set "$plural" --edition de --text 'E2E Text' --json
		check "--text for a text with plural forms" "$(jq -r .code "$out/strings-plural-text.err")" sitechorus_invalid_parameter
		check "the next step names --plural once per form" "$(jq -r .next_step.cli "$out/strings-plural-text.err" | grep -o -- '--plural' | grep -c .)" "$forms"
	else
		skip "strings set --plural" "the lab lists no text with plural forms"
	fi
	no_raw_json strings-before strings-scan-wait
}
menus_step() {
	must menus-list menus list --json
	local id version item label='E2E seed catalogue' has_label
	id=$(field menus-list '[.menus[] | select(.of == null)][0].id // empty')
	if [ -z "$id" ]; then
		skip "menus translate, menus texts set" "the lab has no menu"
		return
	fi
	# The seed's menu holds only page items, which show their pages'
	# titles, so a version would list no text: give it an item with a label
	# and a description of its own.
	wp_lab menu item add-custom "$id" "$label" https://example.org/catalogue/ --description='E2E free by post' --porcelain >"$tmp/menu-item.log" 2>&1 ||
		fail "WP-CLI did not add an item to menu $id: $(cat "$tmp/menu-item.log")"
	has_label="[.items.untranslated[] | select(.field == \"title\" and .text == \"$label\")] | length"
	must menus-translate-dry-run menus translate "$id" --edition de --dry-run --json
	check "the version's dry run lists the new label" "$(field menus-translate-dry-run "$has_label")" 1
	check "the dry run's next step" "$(field menus-translate-dry-run .next_step.api.path)" "/menus/$id/texts/de"
	must menus-translate menus translate "$id" --edition de --json
	check "the version lists the new label" "$(field menus-translate "$has_label")" 1
	check "the version's next step" "$(field menus-translate .next_step.api.path)" "/menus/$id/texts/de"
	version=$(field menus-translate .menu.id)
	item=$(field menus-translate ".items.untranslated[] | select(.field == \"title\" and .text == \"$label\") | .item")
	must menus-list-version menus list --json
	check "menus list --json lists the label in the version's untranslated" "$(field menus-list-version "[.menus[] | select(.id == $version) | .untranslated[] | select(.item == $item and .field == \"title\")] | length")" 1
	must menus-list-human menus list
	grep -Eq '^ID +NAME +LANGUAGE +VERSION OF +VERSIONS +UNTRANSLATED$' "$out/menus-list-human.out" &&
		grep -Eq "^  item $item +title +$label$" "$out/menus-list-human.out" &&
		! grep -q '^The site has no menus\.$' "$out/menus-list-human.out" ||
		fail "menus list does not show the menus and the version's texts: $(cat "$out/menus-list-human.out")"
	if offers "" put '/menus/{id}/texts/{edition}'; then
		must menus-texts-dry-run menus texts set "$id" --edition de --set "$item.title=E2E Saatgutkatalog" --dry-run
		grep -q '^Dry run. The site would:$' "$out/menus-texts-dry-run.out" ||
			fail "The dry run of menus texts set has no dry-run heading: $(cat "$out/menus-texts-dry-run.out")"
		must menus-texts menus texts set "$id" --edition de --set "$item.title=E2E Saatgutkatalog" --json
		check "menus texts set changed" "$(field menus-texts .changed)" true
		check "menus texts set summary" "$(field menus-texts '(.summary | length) > 0')" true
		must menus-list-set menus list --json
		check "the version's untranslated after menus texts set" "$(field menus-list-set "[.menus[] | select(.id == $version) | .untranslated[] | select(.item == $item and .field == \"title\")] | length")" 0
	else
		skip "menus texts set" "$why"
	fi
	no_raw_json menus-list-human menus-texts-dry-run
}
site_texts_step() {
	must site-texts-set site-texts set de --set 'blogname=E2E Seite' --json
	must site-texts-get site-texts get --json
	grep -q 'E2E Seite' "$out/site-texts-get.out" || fail "site-texts get does not show the German site title."
}
switcher_step() {
	must switcher switcher place header --dry-run --json
	# Where the switcher shows, as agents read it: its sentences say which
	# languages' pages show it.
	if offers "" get /switcher/placements; then
		must switcher-placements api get /switcher/placements --json
		check "the switcher placements' sentences" "$(field switcher-placements '(.sentences | type) == "array" and (.sentences | length) > 0 and ([.sentences[] | type == "string" and length > 0] | all)')" true
	else
		skip "api get /switcher/placements" "$why"
	fi
}
planned "strings list, strings scan, strings set" get /strings strings_step
planned "menus list, menus translate, menus texts set" get /menus menus_step
planned "site-texts get, site-texts set" put '/site-texts/{edition}' site_texts_step
planned "switcher place" post /switcher/placements switcher_step
planned "equivalents set" put '/content/{kind}/{id}/equivalents' must equivalents equivalents set "$seeded" de="$new" --dry-run --json
planned "seo check" get /seo/check must seo seo check --json
planned "export" get /export must export export --out "$tmp/export.json" --json

pll_port=$(free_port) || fail "ss could not say which ports are free."
say "Importing from Polylang on a second lab ($pll_lab on port $pll_port, Polylang seed)"
pll_created=1
bash "$lab_sh" create "$pll_lab" --port "$pll_port" --seed polylang --shape small >"$tmp/pll-create.log" 2>&1 || {
	tail -20 "$tmp/pll-create.log" >&2
	fail "tools/lab.sh create --seed polylang did not finish."
}
pll_dir="$labs_dir/$pll_lab"
pll_site="http://127.0.0.1:$pll_port"
record_issued "$pll_dir/wordpress"
# Its own login, as a second saved site; the main lab stays current.
device_login login-polylang "$pll_site" e2e-polylang
must pll-import import polylang --site e2e-polylang --confirm --wait --json
case "$(field pll-import .status)" in
	done | done_with_problems) ;;
	*) fail "The import ended $(field pll-import .status), want done or done_with_problems." ;;
esac
# Imported pairs are linked by Polylang, not checked by SiteChorus: the
# status table counts them as not checked yet.
must pll-status status --site e2e-polylang --json
unchecked=$(field pll-status '[.editions[].coverage.unknown_baseline // 0] | add // 0')
[ "$unchecked" -gt 0 ] || fail "status counts no translation as not checked yet after the import."
must pll-status-human status --site e2e-polylang
grep -q 'NOT CHECKED YET' "$out/pll-status-human.out" || fail "The status table has no Not checked yet column: $(cat "$out/pll-status-human.out")"
no_raw_json pll-status-human

say "The answers of plugin 5b553c9: the SEO check, markets, the export, plain titles and the site's own sentences"
# answers_5b553c9 succeeds when the lab's plugin offers markets, roles, the
# new SEO check and its start, and sets $why otherwise.
answers_5b553c9() {
	offers markets put '/editions/{id}/market' &&
		offers "" post '/content/post/{id}/market-page' &&
		offers "" post '/content/{kind}/{id}/role' &&
		offers "" post /seo/check &&
		schema_requires Estimate note
}
if answers_5b553c9; then
	# 1. The SEO check on a site never checked prints the site's sentence,
	# and findings is null, which does not mean that nothing is wrong.
	must seo-never-json seo check --json
	check "the SEO check before the first check" "$(field seo-never-json '"\(.status) \(.findings)"')" "never null"
	must seo-never seo check
	says seo-never 'SiteChorus has not checked this site yet.'
	# 2. One finding planted: x-default names French, which is hidden. A
	# dry run starts no check; --wait follows the check to its result.
	must x-default-hidden settings set x_default fr
	must seo-again-dry-run seo check-again --dry-run --json
	check "the dry run of a new check" "$(field seo-again-dry-run .dry_run)" true
	must seo-after-dry-run seo check --json
	check "the check after the dry run" "$(field seo-after-dry-run .status)" never
	must seo-again seo check-again --wait --timeout 5m --json
	check "the new check" "$(field seo-again .status)" done
	check "the finding about x-default" "$(field seo-again '[.findings[] | select(.code == "x_default_hidden")] | length')" 1
	must seo-again-human seo check
	grep -qF -- "$(field seo-again '[.findings[] | select(.code == "x_default_hidden")][0].message')" "$out/seo-again-human.out" ||
		fail "seo check does not show the finding about x-default: $(cat "$out/seo-again-human.out")"
	# 3. The repair, and the finding gone after another check.
	must x-default-back settings set x_default --default
	must seo-repaired seo check-again --wait --timeout 5m --json
	check "the finding after the repair" "$(field seo-repaired '"\(.status) \([.findings[] | select(.code == "x_default_hidden")] | length)"')" "done 0"
	no_raw_json seo-never seo-again-human

	# 4. A market language, built with the CLI's own commands: German
	# (Austria), hidden, with German as its fallback.
	must at-create editions create de-at --language de-AT --locale de_AT --name 'German (Austria)' --prefix at --fallback-edition de --json
	must at-show editions show de-at --json
	check "German (Austria)" "$(field at-show '"\(.state) \(.fallback_edition) \(.market)"')" "hidden de null"
	must market-kinds-dry-run settings set market_page_post_types page,post --dry-run
	must market-kinds settings set market_page_post_types page,post --json
	must market-kinds-read settings get market_page_post_types --json
	check "the kinds of market pages" "$(field market-kinds-read 'sort | join(",")')" page,post
	# 5. Market details as a dry run and for real, then one extra detail
	# changed while the others stay.
	must market-set-dry-run editions market set de-at --country AT --currency EUR --units metric --data 'hotline=+43 1 234 5678' --data partner_tag=at-2026 --dry-run
	says market-set-dry-run 'German (Austria) gets market details: Austria, Euro, metric units, and 2 extra details.'
	must market-unset editions show de-at --json
	check "no market details after the dry run" "$(field market-unset .market)" null
	must market-set editions market set de-at --country AT --currency EUR --units metric --data 'hotline=+43 1 234 5678' --data partner_tag=at-2026
	says market-set 'German (Austria) now has market details: Austria, Euro, metric units, and 2 extra details.'
	must market-detail editions market set de-at --data 'hotline=+43 1 999 0000' --json
	must market-after editions show de-at --json
	check "one extra detail changed, the others stayed" "$(field market-after '.market | "\(.country) \(.currency) \(.units) \(.data.hotline) \(.data.partner_tag)"')" "AT EUR metric +43 1 999 0000 at-2026"
	check "the translator lines name Austria" "$(field market-after '[.translator_lines[] | select(. == "The readers live in this country or region: Austria.")] | length')" 1
	# 6. The content policy market_pages, as a dry run and for real.
	must market-policy-dry-run editions update de-at --content-policy market_pages --dry-run --json
	check "the content policy's dry run" "$(field market-policy-dry-run .dry_run)" true
	must market-policy editions update de-at --content-policy market_pages --json
	must market-policy-read editions show de-at --json
	check "the content policy" "$(field market-policy-read .content_policy)" market_pages
	# 7. A page with a published German version is a market page, with its
	# address in German (Austria).
	market_en=$(wp_lab post create --post_title='Pruning apple trees' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Prune the apple trees in late winter.</p><!-- /wp:paragraph -->' --porcelain)
	market_de=$(wp_lab post create --post_title='Apfelbäume schneiden' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Schneide die Apfelbäume im späten Winter.</p><!-- /wp:paragraph -->' --porcelain)
	must market-link translations link post "$market_en" "$market_de:de" --json
	must market-pages content list --edition de-at --status market_page --all --json
	check "the market page's address" "$(field market-pages "[.items[] | select(.id == $market_en) | .translations[\"de-at\"].url | test(\"/at/\")] | first")" true
	must market-pages-human content list --edition de-at --status market_page --all
	grep -Eq "^$market_en +post +post +Pruning apple trees +en +publish +market_page at .*/at/" "$out/market-pages-human.out" ||
		fail "content list does not show the market page with its address: $(cat "$out/market-pages-human.out")"
	must market-coverage coverage --edition de-at --json
	[ "$(field market-coverage '[.items[].market_pages // 0] | add')" -ge 1 ] ||
		fail "coverage counts no market page in German (Austria): $(cat "$out/market-coverage.out")"
	# 8. The page left out of the market and taken back.
	must leave-out-dry-run market-pages leave-out "$market_en" --edition de-at --dry-run
	shows leave-out-dry-run ' would lead to '
	must leave-out market-pages leave-out "$market_en" --edition de-at --json
	must left-out content show post "$market_en" --json
	check "the page left out" "$(field left-out '.members["de-at"] | "\(.status) \(.left_untranslated_by) \(.market_reason)"')" "left_untranslated market left_out"
	must left-out-human content show post "$market_en"
	shows left-out-human '^de-at .*left_untranslated \(not shown: it was left out\)$'
	must leave-out-undo market-pages leave-out "$market_en" --edition de-at --undo --json
	must taken-back content show post "$market_en" --json
	check "the page taken back" "$(field taken-back '.members["de-at"].status')" market_page
	# 9. An adapted version made, and a translation turned into one.
	must adapt-dry-run translations add "$market_en" --edition de-at --role adaptation --dry-run --json
	check "the adapted version's dry run" "$(field adapt-dry-run .dry_run)" true
	must adapt translations add "$market_en" --edition de-at --role adaptation --json
	must adapted content show post "$market_en" --json
	check "the adapted version" "$(field adapted '.members["de-at"] | "\(.role) \(.id != null)"')" "adaptation true"
	later_en=$(wp_lab post create --post_title='Mulching strawberries' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Mulch the strawberries with straw.</p><!-- /wp:paragraph -->' --porcelain)
	must later-copy translations add "$later_en" --edition de-at --json
	must later-copied content show post "$later_en" --json
	later_at=$(field later-copied '.members["de-at"].id')
	check "the copy into German (Austria)" "$(field later-copied '.members["de-at"].role')" translation
	must set-role-dry-run set-role "$later_at" adaptation --dry-run --json
	check "the role's dry run" "$(field set-role-dry-run .dry_run)" true
	must set-role set-role "$later_at" adaptation --json
	must later-adapted content show post "$later_en" --json
	check "the translation turned into an adapted version" "$(field later-adapted '.members["de-at"].role')" adaptation
	# 10. A page kept in one language: a legal page written for Austria.
	solo=$(wp_lab post create --post_title='Impressum für Österreich' --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>Angaben für Österreich.</p><!-- /wp:paragraph -->' --porcelain)
	must solo-language api patch "/content/post/$solo" --field edition=de-at --json
	must solo-dry-run set-role "$solo" market_only --dry-run --json
	check "the dry run of a page kept in one language" "$(field solo-dry-run .dry_run)" true
	must solo-only set-role "$solo" market_only
	must solo-show content show post "$solo" --json
	check "the page kept in one language" "$(field solo-show '"\(.edition) \(.role) \(.members.de.status) \(.members.de.left_untranslated_by)"')" "de-at market_only left_untranslated market_only"
	must solo-none set-role "$solo" none --json
	must solo-back content show post "$solo" --json
	check "the page after none" "$(field solo-back '"\(.role != "market_only") \(.members.de.status)"')" "true missing"
	# 11. An equivalent between two posts, set and removed with none.
	eq_en=$(wp_lab post create --post_title='Our shop in Vienna' --post_status=publish --porcelain)
	eq_at=$(wp_lab post create --post_title='Unser Geschäft in Wien' --post_status=publish --porcelain)
	must eq-language api patch "/content/post/$eq_at" --field edition=de-at --json
	must eq-dry-run equivalents set "$eq_en" de-at="$eq_at" --dry-run --json
	check "the equivalent's dry run" "$(field eq-dry-run .dry_run)" true
	must eq-set equivalents set "$eq_en" de-at="$eq_at" --json
	must eq-show content show post "$eq_en" --json
	check "the equivalent" "$(field eq-show '.equivalents["de-at"].id')" "$eq_at"
	must eq-none equivalents set "$eq_en" de-at=none --json
	must eq-gone content show post "$eq_en" --json
	check "the equivalent after none" "$(field eq-gone '.equivalents | has("de-at")')" false
	no_raw_json market-set-dry-run market-set market-pages-human leave-out-dry-run left-out-human solo-only

	# 12. The export, with the candidate's format and plugin version and the
	# market details of German (Austria).
	must export-status status --json
	must export-out export --out "$tmp/export-candidate.json" --json
	check "the export's file" "$(field export-out '"\(.file) \(.bytes > 0)"')" "$tmp/export-candidate.json true"
	check "the export's format and plugin version" "$(jq -r '"\(.format) \(.plugin_version)"' "$tmp/export-candidate.json")" "sitechorus.export.v1 $(field export-status .site.plugin_version)"
	check "the market in the export" "$(jq -r '.editions[] | select(.id == "de-at") | .market.country' "$tmp/export-candidate.json")" AT

	# 13. Market details are removed only after another content policy, and
	# German (Austria) goes again, so the steps below see the site as before.
	exits 1 market-clear-refused editions market clear de-at --json
	check "clearing the details of a language with market pages" "$(jq -r .code "$out/market-clear-refused.err")" sitechorus_market_required
	must market-policy-hide editions update de-at --content-policy hide --json
	must market-clear-dry-run editions market clear de-at --dry-run --json
	check "the clear's dry run" "$(field market-clear-dry-run .dry_run)" true
	must market-clear editions market clear de-at --json
	must market-cleared editions show de-at --json
	check "German (Austria) without market details" "$(field market-cleared .market)" null
	must at-delete-dry-run editions delete de-at --delete-content --dry-run --json
	must at-delete editions delete de-at --delete-content --confirm --json
	exits 5 at-gone editions show de-at

	# 14. A title with an apostrophe, quotation marks and an & reads as
	# plain text everywhere.
	title="It's a \"notebook\" & more"
	titled=$(wp_lab --user=admin post create --post_title="$title" --post_status=publish \
		--post_content='<!-- wp:paragraph --><p>A notebook for the garden.</p><!-- /wp:paragraph -->' --porcelain)
	must titled-dry-run translate "$titled" --edition de --source manual --dry-run
	must titled-run translate "$titled" --edition de --source manual --wait --json
	titled_run=$(field titled-run .id)
	must titled-show jobs show "$titled_run"
	must titled-show-json jobs show "$titled_run" --json
	check "the run's title and its item's title" "$(jq -r --arg t "$title" '"\(.title | contains($t)) \([.items[].title == $t] | all)"' "$out/titled-show-json.out")" "true true"
	must titled-parts segments get "$titled" --edition de --json
	check "the parts document's title" "$(field titled-parts .object.title)" "$title"
	must titled-activity activity --limit 20 --json
	jq -r '.items[] | .. | strings' "$out/titled-activity.out" | grep -qF -- "$title" ||
		fail "activity names no run with the plain title: $(head -c 600 "$out/titled-activity.out")"
	for name in titled-dry-run titled-show; do
		grep -qF -- "$title" "$out/$name.out" || fail "$name does not show the plain title: $(cat "$out/$name.out")"
	done
	for name in titled-dry-run titled-show titled-show-json titled-parts titled-activity; do
		if grep -q '&#[0-9]*;\|&amp;' "$out/$name.out"; then
			fail "$name shows HTML entities in a title: $(grep -m 3 '&#[0-9]*;\|&amp;' "$out/$name.out")"
		fi
	done

	# 15. The dry run of sources set says what it would save in the site's
	# own sentence.
	if [ -s "$tmp/deepl-key.txt" ]; then
		must site-words-dry-run sources set deepl --secret api_key --dry-run <"$tmp/deepl-key.txt"
		says site-words-dry-run 'Would save the DeepL key ending in 3f9a.'
		must site-words-dry-run-json sources set deepl --secret api_key --dry-run --json <"$tmp/deepl-key.txt"
		check "the dry run's fields and summary" "$(field site-words-dry-run-json '"\(.fields | join(",")) \(.summary | join(" "))"')" "api_key Would save the DeepL key ending in 3f9a."
	else
		fail "The lab has no fake DeepL, so the site's sentence for a DeepL key is not checked."
	fi
	# 16. help with an unknown word fails as the command line does.
	exits 1 help-unknown help frobnicate --json
	check "help with an unknown word" "$(jq -r .code "$out/help-unknown.err")" cli_usage
else
	skip "seo check-again, editions market set and clear, market-pages leave-out, set-role, equivalents set none, export --out with the candidate's format, plain titles, the site's sentence of sources set" "$why"
fi
skip "jobs wait during a paused run" "the lab's sources cannot be told to pause a run and try again later; the fake-site tests cover the waiting and its timeout"

say "Deleting German"
# German as the default version for search engines, so the delete names
# that it goes back to the main language, next to German's notes for
# translators.
if [ "$newer_answers" = 1 ]; then
	must x-default-de settings set x_default de
fi
must delete-dry-run editions delete de --reassign-to "$main" --dry-run --json
check "delete dry run" "$(field delete-dry-run .dry_run)" true
check "delete dry run target" "$(field delete-dry-run .reassign_to)" "$main"
# Every moved item says which member stays in its group: a move that leaves
# its group names the member already in the main language, by ID and title.
check "group_member on every moved item" "$(field delete-dry-run '[.moved[] | has("group_member")] | all')" true
[ "$(field delete-dry-run '[.moved[] | select(.left_group)] | length')" -gt 0 ] ||
	fail "The delete's dry run moves nothing out of its group, so group_member is not checked: $(head -c 600 "$out/delete-dry-run.out")"
check "the member that stays in the group" "$(field delete-dry-run '[.moved[] | select(.left_group) | .group_member | type == "object" and (.id | type) == "number" and has("title")] | all')" true
# For people the dry run lists the items by title under the plugin's
# summary, which only counts them.
must delete-dry-run-human editions delete de --reassign-to "$main" --dry-run
grep -q '^Dry run. The site would:$' "$out/delete-dry-run-human.out" &&
	grep -q '^Would move to English:$' "$out/delete-dry-run-human.out" &&
	grep -Eq '^  post +Roggenbrot mit langsamem Sauerteig$' "$out/delete-dry-run-human.out" ||
	fail "The delete's dry run does not list the items by title: $(cat "$out/delete-dry-run-human.out")"
if [ "$newer_answers" = 1 ]; then
	grep -Eq '^Its notes for translators.* (is|are) deleted with it\.$' "$out/delete-dry-run-human.out" &&
		grep -qx 'The default version for search engines goes back to English, the main language.' "$out/delete-dry-run-human.out" ||
		fail "The delete's dry run does not name what goes with German: $(cat "$out/delete-dry-run-human.out")"
fi
no_raw_json delete-dry-run-human
must editions-still editions show de --json
check "German after the dry run" "$(field editions-still .id)" de
must delete editions delete de --reassign-to "$main" --confirm --json
check "delete report" "$(field delete .dry_run)/$(field delete .action)" false/delete
# The real delete answers its own summary of what it did.
check "the real delete's summary" "$(field delete '(.summary | type) == "array" and (.summary | length) > 0')" true
check "the real delete names the members of its dry run" "$(field delete '[.moved[] | [.id, .group_member]]' | jq -c .)" "$(field delete-dry-run '[.moved[] | [.id, .group_member]]' | jq -c .)"
exits 5 editions-gone editions show de
must show-moved content show post "$new" --json
check "new post edition after the delete" "$(field show-moved .edition)" "$main"
if [ "$newer_answers" = 1 ]; then
	check "the real delete names what went with German" "$(field delete '[.summary[] | select(test("were deleted with it\\.$") or . == "The default version for search engines went back to English, the main language.")] | length')" 2
	must x-default-after-delete settings get x_default --json
	check "x-default after deleting German" "$(jq -c . "$out/x-default-after-delete.out")" null
	# The notes went with German, so another language's reader choices can
	# be set again.
	must readers-fr settings set translation_notes --edition fr --readers France
	must readers-fr-lines editions show fr --json
	check "French's translator lines name the place" "$(field readers-fr-lines '[.translator_lines[] | select(contains("France"))] | length > 0')" true
else
	skip "what goes with a deleted language" "$why"
fi

say "The token dry run says in a sentence what it would do"
# The site has no dry run for tokens, so sitechorus words it and asks
# nothing; the skill file tells agents to show its summary.
must token-dry-run-json auth token create --name CI --scopes read --dry-run --json
check "the token dry run's summary" "$(field token-dry-run-json '(.summary | type) == "array" and (.summary | length) > 0 and ([.summary[] | type == "string" and length > 0] | all)')" true
must token-dry-run auth token create --name CI --scopes read --dry-run
check "the token dry run's heading" "$(head -1 "$out/token-dry-run.out")" "Dry run. The site would:"
no_raw_json token-dry-run

say "Creating a personal access token and checking it as the skill file shows"
# The skill file's token passage, run as it stands with the lab's address:
# the new token goes from the create's answer into SITECHORUS_TOKEN within
# one shell command, so no later command line holds it. Its output holds
# the token, so it stays in $tmp, where the leak check does not look.
token_form=$(sed -n '/created=\$(sitechorus auth token create/,/sitechorus status --json/p' .agents/skills/sitechorus/SKILL.md)
[ "$(grep -c . <<<"$token_form")" = 2 ] || fail "The skill file shows no two-line token check: $token_form"
token_form=${token_form//<address>/$site}
printf '%s\n' "$token_form" >&2
PATH="$tmp/bin:$PATH" bash -c "$token_form" >"$tmp/pat.json" 2>"$out/pat.err" ||
	fail "The skill file's token check failed: $(cat "$out/pat.err")"
pat=$(jq -rs '.[0].token' "$tmp/pat.json")
[[ "$pat" == sc_pat_* ]] || fail "The skill file's token check printed no personal access token."
check "token credential source" "$(jq -rs '.[1].login.credential_source' "$tmp/pat.json")" environment
check "token scopes" "$(jq -rs '.[1].login.scopes | join(",")' "$tmp/pat.json")" read
must whoami-stored whoami --json
check "stored login after the token" "$(field whoami-stored .credential_source)" stored

say "Logging out and checking that the site refuses the old tokens"
profile=e2e-main
access=$(jq -r --arg p "$profile" '.entries[$p].token' "$SITECHORUS_AUTH_FILE")
refresh=$(jq -r --arg p "$profile" '.entries[$p].refresh_token' "$SITECHORUS_AUTH_FILE")
[[ "$access" == sc_at_* && "$refresh" == sc_rt_* ]] || fail "The credentials file holds no access and refresh token."
printf 'Authorization: Bearer %s\n' "$access" >"$tmp/access-header"
printf '%s' "$refresh" >"$tmp/refresh-token"
must logout logout
status=$(curl -sS -o "$tmp/me.json" -w '%{http_code}' -H @"$tmp/access-header" "$api/me")
check "old access token on GET /me" "$status $(jq -r .code "$tmp/me.json")" "401 sitechorus_invalid_token"
status=$(curl -sS -o "$tmp/refresh.json" -w '%{http_code}' --data-urlencode grant_type=refresh_token \
	--data-urlencode client_id=sitechorus-cli --data-urlencode "refresh_token@$tmp/refresh-token" "$api/oauth/token")
check "old refresh token on the token endpoint" "$status $(jq -r .error "$tmp/refresh.json")" "400 invalid_grant"
exits 3 whoami-after whoami

say "Checking that no token, device code or DeepL key leaked"
for kind in device_code access_token refresh_token; do
	grep -q "^$kind	" "$issued" || fail "The lab recorded no $kind, so the leak check cannot run."
done
secrets="$tmp/secrets"
{
	cut -f2 "$issued"
	printf '%s\n%s\n' "$access" "$refresh"
} >"$secrets"
printf '%s\n' "$pat" >"$tmp/pat-secret"
unset access refresh pat
logs=("$lab_dir/debug.log" "$lab_dir/server.log" "$wp_dir/wp-content/sitechorus-lab-http.log"
	"$pll_dir/debug.log" "$pll_dir/server.log" "$pll_dir/wordpress/wp-content/sitechorus-lab-http.log")
for f in "$out"/* "${logs[@]}"; do
	[ -s "$f" ] || continue
	if grep -Fq -f "$secrets" "$f"; then
		fail "A token or device code appeared in $(basename "$f")."
	fi
	if grep -Fq -f "$tmp/pat-secret" "$f"; then
		fail "The personal access token appeared in $(basename "$f")."
	fi
	# Empty when the lab offers no DeepL, and then it matches nothing.
	if grep -Fq -f "$deepl_keys" "$f"; then
		fail "A DeepL key appeared in $(basename "$f")."
	fi
done
grep -Fq -f "$tmp/pat-secret" "$tmp/pat.json" || fail "The personal access token is missing from its own capture."

plugin_commit=$(git -C "$plugin_dir" rev-parse --short HEAD 2>/dev/null || echo unknown)
if [ -n "$(git -C "$plugin_dir" status --porcelain 2>/dev/null)" ]; then
	plugin_commit="$plugin_commit (with uncommitted changes)"
fi
if [ "${#skips[@]}" -gt 0 ]; then
	say "Skipped ${#skips[@]} steps the lab's plugin does not offer yet:"
	printf '  %s\n' "${skips[@]}" >&2
fi
say "End-to-end check passed: WordPress $LAB_WP_VERSION, PHP $(php -r 'echo PHP_VERSION;'), plugin $plugin_commit, $(grep -c . "$issued") issued secrets checked, ${#skips[@]} steps skipped."
