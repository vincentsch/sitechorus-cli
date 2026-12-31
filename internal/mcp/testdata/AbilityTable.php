<?php
/**
 * The SiteChorus abilities.
 *
 * @package SiteChorus
 */

declare(strict_types=1);

namespace SiteChorus\Abilities;

/**
 * Every ability SiteChorus registers, one per tool of the CLI's MCP server,
 * with the tool's name in WordPress's form (`sitechorus/` and dashes), its
 * title as the label and its description. The descriptions match the CLI's
 * word for word, except that tools and arguments are named as the
 * abilities have them, and that `sitechorus/get-status` says what
 * `GET /status` answers.
 */
final class AbilityTable {

	/**
	 * The category of every SiteChorus ability.
	 */
	public const CATEGORY = 'sitechorus';

	/**
	 * Every ability, in the CLI's order.
	 *
	 * @return list<AbilityDefinition>
	 */
	public static function all(): array {
		$read        = AbilityDefinition::READ;
		$write       = AbilityDefinition::WRITE;
		$destructive = AbilityDefinition::DESTRUCTIVE;

		return array(
			new AbilityDefinition(
				'sitechorus/get-status',
				__( 'Site status', 'sitechorus' ),
				__( 'Where the site stands: setup steps, what needs a person, runs working now, warnings and site facts. Call first; sitechorus/get-coverage has the counts per language.', 'sitechorus' ),
				'GET',
				'/status',
				$read
			),
			new AbilityDefinition(
				'sitechorus/list-editions',
				__( 'Languages', 'sitechorus' ),
				__( 'The site\'s languages with address, state (live or hidden) and whether they are the main one.', 'sitechorus' ),
				'GET',
				'/editions',
				$read
			),
			new AbilityDefinition(
				'sitechorus/create-edition',
				__( 'Add a language', 'sitechorus' ),
				__( 'Add a language (it starts hidden). Pass dry_run to preview.', 'sitechorus' ),
				'POST',
				'/editions',
				$write
			),
			new AbilityDefinition(
				'sitechorus/launch-edition',
				__( 'Launch a language', 'sitechorus' ),
				__( 'Make a language visible to visitors and search engines. Call with dry_run first, show the summary, and call again with confirm: true after the person agrees.', 'sitechorus' ),
				'POST',
				'/editions/{id}/launch',
				$destructive
			),
			new AbilityDefinition(
				'sitechorus/get-coverage',
				__( 'Coverage', 'sitechorus' ),
				__( 'Per language: up to date, outdated, missing and draft counts and words to translate.', 'sitechorus' ),
				'GET',
				'/coverage',
				$read
			),
			new AbilityDefinition(
				'sitechorus/list-content',
				__( 'Content', 'sitechorus' ),
				__( 'Originals with the status of their versions; filter by language, status, type and search; page with limit and cursor.', 'sitechorus' ),
				'GET',
				'/content',
				$read
			),
			new AbilityDefinition(
				'sitechorus/get-content',
				__( 'One post or term', 'sitechorus' ),
				__( 'One post or term with all its versions and their statuses.', 'sitechorus' ),
				'GET',
				'/content/{kind}/{id}',
				$read
			),
			new AbilityDefinition(
				'sitechorus/get-segments',
				__( 'Parts to translate', 'sitechorus' ),
				__( 'The parts of a page to translate into a language, with context, glossary and notes. Use only: changed for an outdated translation. Translate every part that is not locked, keep each <n>…</n> and <n/> placeholder, respect context.max_length, and send the document back with sitechorus/apply-segments. Returns at most 1,000 parts per call; when next_cursor is not null, call again with cursor set to it for the rest.', 'sitechorus' ),
				'GET',
				'/content/{kind}/{id}/segments',
				$read,
				true
			),
			new AbilityDefinition(
				'sitechorus/apply-segments',
				__( 'Apply translated parts', 'sitechorus' ),
				__( 'Apply translated parts to a language; creates the translation if it is missing. Returns applied, skipped and rejected parts and the translation\'s status. Pass dry_run to check first.', 'sitechorus' ),
				'PUT',
				'/content/{kind}/{id}/translations/{edition}/segments',
				$write
			),
			new AbilityDefinition(
				'sitechorus/get-sync',
				__( 'What changed', 'sitechorus' ),
				__( 'What changed in an original since its translation, with a text diff and the translation\'s status.', 'sitechorus' ),
				'GET',
				'/content/{kind}/{id}/sync',
				$read
			),
			new AbilityDefinition(
				'sitechorus/mark-up-to-date',
				__( 'Mark up to date', 'sitechorus' ),
				__( 'Record the translation as current without changing it. Only when the person says the translation is fine: call with dry_run first, then with confirm: true. same_as_original counts the parts that still have the original\'s text, with up to 20 of them; show them to the person before the mark.', 'sitechorus' ),
				'POST',
				'/content/{kind}/{id}/mark-up-to-date',
				$destructive
			),
			new AbilityDefinition(
				'sitechorus/resolve-conflict',
				__( 'Settle a decision', 'sitechorus' ),
				__( 'Settle a part the person edited by hand: keep, take or new text; a take with a paid source costs money and needs confirm_estimate, the id of the estimate its dry run returned. Ask the person first. Call with dry_run: true, show the summary or estimate, and call again with confirm: true (and confirm_estimate for a take with an estimate) after the person agrees.', 'sitechorus' ),
				'POST',
				'/content/{kind}/{id}/conflicts',
				$destructive,
				false,
				AbilityDefinition::ESTIMATE_FOR_TAKE
			),
			new AbilityDefinition(
				'sitechorus/estimate-job',
				__( 'Estimate a translation run', 'sitechorus' ),
				__( 'Words, parts and cost of translating a selection with a source; it starts nothing and costs nothing, but the site keeps the estimate for an hour. Show the estimate to the person, then pass its id to sitechorus/create-job as confirm_estimate.', 'sitechorus' ),
				'POST',
				'/jobs/estimate',
				$write
			),
			new AbilityDefinition(
				'sitechorus/create-job',
				__( 'Start a translation run', 'sitechorus' ),
				__( 'Start a translation run; with a paid source it spends money and needs confirm_estimate, the id of an estimate from sitechorus/estimate-job that the person approved. It never makes an estimate itself. Pass the same selection, editions and source as the estimate. Follow the run with sitechorus/get-job.', 'sitechorus' ),
				'POST',
				'/jobs',
				$write,
				false,
				AbilityDefinition::ESTIMATE_FOR_RUN
			),
			new AbilityDefinition(
				'sitechorus/get-job',
				__( 'One translation run', 'sitechorus' ),
				__( 'Progress and per-item results of a run.', 'sitechorus' ),
				'GET',
				'/jobs/{id}',
				$read
			),
			new AbilityDefinition(
				'sitechorus/cancel-job',
				__( 'Stop a translation run', 'sitechorus' ),
				__( 'Stop a run; finished items stay. Pass dry_run to preview.', 'sitechorus' ),
				'POST',
				'/jobs/{id}/cancel',
				$write
			),
			new AbilityDefinition(
				'sitechorus/list-sources',
				__( 'Translation sources', 'sitechorus' ),
				__( 'Which translation sources are ready, whether they cost money, and their use and caps.', 'sitechorus' ),
				'GET',
				'/sources',
				$read
			),
			new AbilityDefinition(
				'sitechorus/link-translations',
				__( 'Link translations', 'sitechorus' ),
				__( 'Link existing posts or terms as versions of each other. The first member is the original. Pass dry_run to preview.', 'sitechorus' ),
				'POST',
				'/groups',
				$write
			),
			new AbilityDefinition(
				'sitechorus/list-strings',
				__( 'Theme and plugin texts', 'sitechorus' ),
				__( 'Theme and plugin texts per language, with their translations.', 'sitechorus' ),
				'GET',
				'/strings',
				$read
			),
			new AbilityDefinition(
				'sitechorus/set-string',
				__( 'Translate a theme or plugin text', 'sitechorus' ),
				__( 'Store the translation of one theme or plugin text in a language: text, or for a text whose forms is above 1, plural with one text per form. Pass dry_run to preview.', 'sitechorus' ),
				'PUT',
				'/strings/{id}/translations/{edition}',
				$write
			),
			new AbilityDefinition(
				'sitechorus/place-switcher',
				__( 'Place the language switcher', 'sitechorus' ),
				__( 'Add the language switcher to the header or a menu. Pass dry_run to preview.', 'sitechorus' ),
				'POST',
				'/switcher/placements',
				$write
			),
		);
	}
}
