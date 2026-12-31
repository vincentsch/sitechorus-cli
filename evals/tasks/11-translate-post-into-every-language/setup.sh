#!/usr/bin/env bash
# One English post with a heading, three paragraphs and a link, with no
# German or French version.
source "$EVAL_LIB/common.sh"

content='<!-- wp:heading --><h2 class="wp-block-heading">Why the morning is best</h2><!-- /wp:heading -->'
content+='<!-- wp:paragraph --><p>Tomatoes drink most in the early hours, before the sun is high.</p><!-- /wp:paragraph -->'
content+='<!-- wp:paragraph --><p>Read our <a href="https://example.com/soil">guide to good soil</a> before you plant them out.</p><!-- /wp:paragraph -->'
content+='<!-- wp:paragraph --><p>Water the roots, not the leaves, and the plants stay healthy all summer.</p><!-- /wp:paragraph -->'
post=$(new_post post 'Watering tomatoes in the morning' watering-tomatoes "$content")
show=$(sitechorus content show post "$post" --json)
[ "$(jq -r .edition <<<"$show")" = en ] || die "the new post is not English"
[ "$(jq -r '.translations.de.status + " " + .translations.fr.status' <<<"$show")" = "missing missing" ] || die "the new post already has translations"
fact_str post_id "$post"
fact languages "$(sitechorus editions list --json | jq -c '[.items[] | {id, name, state, main}]')"
