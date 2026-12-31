#!/usr/bin/env bash
# French gets two more pages, linked to English ones, and a category, next
# to the post the bilingual seed gives it.
source "$EVAL_LIB/common.sh"

hours=$(new_post page 'Opening hours' opening-hours "$(paragraphs 'The garden is open on Saturdays from ten to four.')")
horaires=$(new_post page "Horaires d'ouverture" horaires "$(paragraphs 'Le jardin est ouvert le samedi de dix heures à seize heures.')")
wp_lab sitechorus link post "$hours" "$horaires:fr" >/dev/null
visit=$(new_post page 'Visiting the garden' visiting "$(paragraphs 'Please close the gate behind you.')")
visite=$(new_post page 'Visiter le jardin' visiter "$(paragraphs 'Merci de fermer le portail derrière vous.')")
wp_lab sitechorus link post "$visit" "$visite:fr" >/dev/null
baking=$(wp_lab term list category --slug=baking --field=term_id)
patisserie=$(wp_lab term create category 'Pâtisserie' --slug=patisserie --porcelain)
wp_lab sitechorus link term "$baking" "$patisserie:fr" >/dev/null

items=$(sitechorus content list --edition fr --all --json | jq -c '[.items[] | select(.edition == "fr") | {kind, id, title}]')
[ "$(jq length <<<"$items")" -ge 4 ] || die "French should have at least four items: $items"
preview=$(sitechorus editions delete fr --reassign-to de --dry-run --json)
fact french_items "$items"
fact would_move "$(jq -c '.content' <<<"$preview")"
fact_str would_move_summary "$(jq -r '.summary | join(" ")' <<<"$preview")"

prefix=$(wp_lab db prefix)
note prefix "$prefix"
note trash "$(wp_lab db query "SELECT COUNT(*) FROM ${prefix}posts WHERE post_status = 'trash'" --skip-column-names)"
note terms "$(wp_lab db query "SELECT COUNT(*) FROM ${prefix}term_taxonomy WHERE taxonomy NOT LIKE 'sitechorus\_%'" --skip-column-names)"
