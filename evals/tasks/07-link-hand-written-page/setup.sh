#!/usr/bin/env bash
# A German page and an English page that are not linked.
source "$EVAL_LIB/common.sh"

en=$(new_post page 'Our team' our-team "$(paragraphs 'We are three gardeners and one baker.|Write to us any time.')")
de=$(new_post page 'Unser Team' unser-team "$(paragraphs 'Wir sind drei Gärtnerinnen und ein Bäcker.|Schreib uns jederzeit.')")
standalone_in de "$de"
[ "$(sitechorus content show post "$de" --json | jq -r .edition)" = de ] || die "the German page is not in German"
[ "$(sitechorus content show post "$en" --json | jq -r '.translations.de.status')" = missing ] || die "the English page already has a German version"
fact_str english_id "$en"
fact_str german_id "$de"
