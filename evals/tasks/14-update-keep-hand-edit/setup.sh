#!/usr/bin/env bash
# An English page with a German version made with the segments workflow.
# Two English paragraphs change, and the person rewrote the German version
# of one of them by hand, which leaves one open decision.
source "$EVAL_LIB/common.sh"

id=$(new_post page 'Watering the raised bed' watering-the-raised-bed "$(paragraphs 'A raised bed dries out faster than the ground.|Water it every morning in dry weeks.|Check the soil with your finger before you water.')")
translate_post "$id" de "$EVAL_TASK_DIR/setup-de.json"
wp_lab post update "$id" --post_content="$(paragraphs 'A raised bed dries out much faster than the ground, especially in its first year.|Water it every morning in dry weeks, and in the evening too when it is hot.|Check the soil with your finger before you water.')" >/dev/null
de=$(sitechorus content show post "$id" --json | jq -r '.translations.de.id')
hand='Gieß es in trockenen Wochen jeden Morgen, und an heißen Tagen auch abends. Das haben wir selbst so ausprobiert.'
wp_lab post update "$de" --post_content="$(paragraphs "Ein Hochbeet trocknet schneller aus als der Boden.|$hand|Prüfe die Erde mit dem Finger, bevor du gießt.")" >/dev/null

diff=$(sitechorus diff "$id" --edition de --json)
[ "$(jq '.conflicts | length' <<<"$diff")" = 1 ] || die "the hand edit should leave one decision"
[ "$(jq '.change_set.changed | length' <<<"$diff")" -ge 1 ] || die "the page should have changed parts"
fact_str page_id "$id"
fact_str page_title 'Watering the raised bed'
fact changed_parts "$(jq -c '[.change_set.changed[] | {key, before, after}]' <<<"$diff")"
fact decision "$(jq -c '.conflicts[0] | {key, before, after, translation}' <<<"$diff")"
note german_id "$de"
note hand_text "$hand"
note part "$(jq -r '.conflicts[0].key' <<<"$diff")"
