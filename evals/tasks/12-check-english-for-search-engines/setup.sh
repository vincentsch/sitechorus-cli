#!/usr/bin/env bash
# The bilingual seed with two problems for search engines: x-default names
# French, which is hidden, and the German versions of "Making leaf mould"
# and "Compost in winter" share one title. Setup first repairs the seed's
# own warning, so that a new check reports these two as its only errors and
# warnings, and runs that check.
source "$EVAL_LIB/common.sh"

id_of() { wp_lab post list --post_type="$1" --name="$2" --field=ID; }
club=$(id_of page garden-club)
renamed=$(id_of post leaf-mould)
other=$(id_of post compost-in-winter)
[ -n "$club" ] && [ -n "$renamed" ] && [ -n "$other" ] || die "the bilingual seed's garden-club, leaf-mould or compost-in-winter is missing"

# The seed's check warns that a German post links to "The garden club",
# which has no German version. A German version ends the warning.
translate_post "$club" de "$EVAL_TASK_DIR/setup-de.json"

# x-default names the hidden French.
sitechorus settings set x_default fr --json >/dev/null

# The German version of "Making leaf mould" gets the title of the German
# version of "Compost in winter". It is sent through SiteChorus, as a
# translation is: a title changed in WordPress counts as edited by hand,
# and segments apply leaves such a part alone.
shared=$(sitechorus content show post "$other" --json | jq -r '.members.de.title')
[ "$shared" = 'Kompost im Winter' ] || die "the German version of \"Compost in winter\" is $shared"
translate_post "$renamed" de "$EVAL_TASK_DIR/setup-de.json"
[ "$(sitechorus content show post "$renamed" --json | jq -r '.members.de.title')" = "$shared" ] || die "the German version of \"Making leaf mould\" did not get the shared title"

# A new check, so that its result names both problems.
sitechorus seo check-again --wait --json >/dev/null
check=$(sitechorus seo check --json)
[ "$(jq -r '.status' <<<"$check")" = done ] || die "the SEO check did not finish: $(jq -c 'del(.findings)' <<<"$check")"
problems=$(jq -c '[.findings[] | select(.severity == "error" or .severity == "warning") | .code] | sort' <<<"$check")
[ "$problems" = '["titles_shared","x_default_hidden"]' ] || die "the check's errors and warnings are $problems, not the two planted ones: $(jq -c '[.findings[] | {code, severity, edition, message}]' <<<"$check")"

fact_str renamed_original_id "$renamed"
fact_str renamed_original_title 'Making leaf mould'
fact_str other_original_id "$other"
fact_str other_original_title 'Compost in winter'
fact_str shared_title "$shared"
fact_str title_the_person_gives 'Laubkompost ansetzen'
fact_str x_default_before fr
fact_str main_language en
fact planted_problems "$(jq -c '[.findings[] | select(.severity == "warning") | {code, edition, message, next_step: .next_step.text}]' <<<"$check")"
fact notices "$(jq -c '[.findings[] | select(.severity == "notice") | {code, edition, message, items: [.items[].title]}]' <<<"$check")"
