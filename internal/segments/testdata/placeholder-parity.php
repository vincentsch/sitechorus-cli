<?php
/**
 * Writes placeholder-parity.json: the SiteChorus plugin's own answer for each
 * placeholder and length case below, so the CLI's local check can be compared
 * with it. Run from the repository root with a plugin checkout:
 *
 *   php internal/segments/testdata/placeholder-parity.php ../sitechorus > internal/segments/testdata/placeholder-parity.json
 */

declare(strict_types=1);

$plugin = $argv[1] ?? '../sitechorus';
foreach ( array( 'Destination', 'Placeholder', 'Segment', 'Placeholders' ) as $class ) {
	require_once $plugin . '/src/Sync/' . $class . '.php';
}

use SiteChorus\Sync\Destination;
use SiteChorus\Sync\Placeholder;
use SiteChorus\Sync\Placeholders;
use SiteChorus\Sync\Segment;

// name, original, translated text, max_length.
$cases = array(
	array( 'paired', 'Ein <1>wichtiger</1> Satz.', 'An <1>important</1> sentence.', null ),
	array( 'standalone', 'Frag <1/> jetzt.', 'Ask <1/> now.', null ),
	array( 'reordered', 'Erst <1>dies</1>, dann <2>das</2>.', 'First <2>that</2>, then <1>this</1>.', null ),
	array( 'nested', 'Eine <1><2>kühne</2> und sehr</1> Idee.', 'A <1>very <2>bold</2></1> idea.', null ),
	array( 'missing pair', 'Lies <1>die Anleitung</1>.', 'Read the guide.', null ),
	array( 'missing standalone', 'Nimm <1/> oder <2/>.', 'Take <1/>.', null ),
	array( 'repeated marker', 'Lies <1>das</1>.', 'Read <1>this</1> and <1>that</1>.', null ),
	array( 'repeated standalone', 'Frag <1/>.', 'Ask <1/> or <1/>.', null ),
	array( 'crossed pairs', 'Erst <1>dies</1> und <2>das</2>.', 'First <1>this <2>and</1> that</2>.', null ),
	array( 'closed before opened', 'Lies <1>das</1>.', 'Read </1>this<1>.', null ),
	array( 'renumbered marker', 'Lies <1>das</1>.', 'Read <3>this</3>.', null ),
	array( 'pair written as standalone', 'Lies <1>das</1>.', 'Read <1/> this.', null ),
	array( 'standalone written as pair', 'Frag <1/>.', 'Ask <1>him</1>.', null ),
	array( 'markers where the original has none', 'Ganz schlicht.', 'Quite <1>plain</1>.', null ),
	array( 'text that only looks like markers', 'a < b', 'a < b <0> </1/> <12345>', null ),
	array( 'non-ASCII at the limit', 'Größe', 'Ärger über', 10 ),
	array( 'non-ASCII over the limit', 'Größe', 'Ärger übers', 10 ),
	array( 'emoji at the limit', 'Hallo', '😀😀😀', 3 ),
	array( 'emoji over the limit', 'Hallo', '😀😀😀😀', 3 ),
);

$out = array();
foreach ( $cases as list( $name, $original, $text, $max ) ) {
	$numbers = array();
	foreach ( Placeholders::pieces( $original ) as $piece ) {
		if ( 'text' === $piece['type'] ) {
			continue;
		}
		$numbers[ $piece['number'] ] = ( $numbers[ $piece['number'] ] ?? false ) || 'single' !== $piece['type'];
	}
	ksort( $numbers );
	$placeholders = array();
	foreach ( $numbers as $number => $paired ) {
		$placeholders[ $number ] = new Placeholder( $number, $paired, 0, 0 );
	}
	$segment = new Segment( 'blocks/1/p', 'paragraph', 'content', $original, 'sha256:x', 0, strlen( $original ), Destination::cases()[0], $placeholders, '', $max );
	$out[]   = array(
		'name'       => $name,
		'original'   => $original,
		'text'       => $text,
		'max_length' => $max,
		'problems'   => Placeholders::problems( $segment, $text ),
		'length'     => mb_strlen( $text ),
		'too_long'   => null !== $max && mb_strlen( $text ) > $max,
	);
}
echo json_encode( $out, JSON_PRETTY_PRINT | JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES ), "\n";
