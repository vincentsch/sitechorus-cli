// Package segments reads and checks the parts of a page in the plugin's
// segment exchange format (sitechorus.segments.v1): the documents the site
// serves, the files agents send back, and the placeholder rule every
// translated text must keep.
package segments

import (
	"regexp"
	"sort"
	"strconv"
	"unicode/utf8"
)

// marker matches one placeholder marker: <1> opens a pair, </1> closes it
// and <2/> stands alone, with numbers from 1 to 9999. It is the plugin's
// pattern (src/Sync/Placeholders.php).
var marker = regexp.MustCompile(`<(/?)([1-9][0-9]{0,3})(/?)>`)

type pieceType int

const (
	pieceOpen pieceType = iota
	pieceClose
	pieceSingle
)

type piece struct {
	kind   pieceType
	value  string
	number int
}

// markers cuts a text into its markers. A marker with a slash on both sides
// (</1/>) is text, and so is anything else that is not a marker.
func markers(text string) []piece {
	var out []piece
	for _, m := range marker.FindAllStringSubmatchIndex(text, -1) {
		closing, single := m[3] > m[2], m[7] > m[6]
		if closing && single {
			continue
		}
		n, _ := strconv.Atoi(text[m[4]:m[5]])
		p := piece{kind: pieceOpen, value: text[m[0]:m[1]], number: n}
		switch {
		case closing:
			p.kind = pieceClose
		case single:
			p.kind = pieceSingle
		}
		out = append(out, p)
	}
	return out
}

// Problem is one placeholder problem, named as the plugin names it:
// missing, extra or crossed.
type Problem struct {
	Problem     string `json:"problem"`
	Placeholder string `json:"placeholder"`
}

// placeholders reads the placeholders of an original text: each number
// with whether it is a pair.
func placeholders(original string) map[int]bool {
	out := map[int]bool{}
	for _, p := range markers(original) {
		if p.kind == pieceSingle {
			if _, seen := out[p.number]; !seen {
				out[p.number] = false
			}
			continue
		}
		out[p.number] = true
	}
	return out
}

// Placeholders lists the problems with the placeholders of a translated
// text against its original, the way the plugin finds them: every marker of
// the original must appear exactly once, a pair must stay a pair and a
// single marker single, and pairs must nest properly. Markers may change
// their order. A renumbered marker counts as extra, and the original's
// marker as missing.
func Placeholders(original, text string) []Problem {
	expected := placeholders(original)
	var problems []Problem
	seen := map[string]bool{}
	var open []int
	for _, p := range markers(text) {
		paired, known := expected[p.number]
		if !known || (p.kind == pieceSingle) == paired {
			problems = append(problems, Problem{"extra", p.value})
			continue
		}
		if seen[p.value] {
			problems = append(problems, Problem{"extra", p.value})
			continue
		}
		seen[p.value] = true
		switch p.kind {
		case pieceOpen:
			open = append(open, p.number)
		case pieceClose:
			at := indexOf(open, p.number)
			switch {
			case at < 0:
				problems = append(problems, Problem{"crossed", p.value})
			case at != len(open)-1:
				problems = append(problems, Problem{"crossed", p.value})
				open = removeAll(open, p.number)
			default:
				open = open[:len(open)-1]
			}
		}
	}
	numbers := make([]int, 0, len(expected))
	for n := range expected {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)
	for _, n := range numbers {
		want := []string{"<" + strconv.Itoa(n) + "/>"}
		if expected[n] {
			want = []string{"<" + strconv.Itoa(n) + ">", "</" + strconv.Itoa(n) + ">"}
		}
		for _, m := range want {
			if !seen[m] {
				problems = append(problems, Problem{"missing", m})
			}
		}
	}
	return problems
}

// Length counts a text in Unicode characters, as the plugin's mb_strlen
// does, not in bytes.
func Length(text string) int { return utf8.RuneCountInString(text) }

func indexOf(list []int, n int) int {
	for i, v := range list {
		if v == n {
			return i
		}
	}
	return -1
}

func removeAll(list []int, n int) []int {
	out := list[:0]
	for _, v := range list {
		if v != n {
			out = append(out, v)
		}
	}
	return out
}

// StripMarkers removes the placeholder markers from a text.
func StripMarkers(text string) string {
	var out []byte
	last := 0
	for _, m := range marker.FindAllStringSubmatchIndex(text, -1) {
		if m[3] > m[2] && m[7] > m[6] {
			continue
		}
		out = append(out, text[last:m[0]]...)
		last = m[1]
	}
	return string(append(out, text[last:]...))
}
