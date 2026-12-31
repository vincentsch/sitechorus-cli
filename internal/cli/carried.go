package cli

import (
	"fmt"
	"io"

	"github.com/vincentsch/sitechorus-cli/internal/segments"
)

// An update of a translation carries more over than texts: the parts the
// original removed or moved, and what it changed outside its texts, such
// as a link's address, an image or the layout (markup in the API). None of
// it is translated, so an update of nothing else costs nothing and needs
// no source.

// carriedCounts count what an update carries over without a text. Markup
// is nil for a site that carries over no changes outside the texts.
type carriedCounts struct {
	Removed int  `json:"removed"`
	Moved   int  `json:"moved"`
	Markup  *int `json:"markup,omitempty"`
}

func carriedOf(s segments.Structure) carriedCounts {
	c := carriedCounts{Removed: len(s.Removed), Moved: len(s.Moved)}
	if s.Markup != nil {
		n := len(s.Markup)
		c.Markup = &n
	}
	return c
}

func (c carriedCounts) markup() int {
	if c.Markup == nil {
		return 0
	}
	return *c.Markup
}

// words are the counts above zero for people: "1 part removed", "2 parts
// moved", "3 changes outside the texts".
func (c carriedCounts) words() []string {
	var out []string
	if c.Removed > 0 {
		out = append(out, plural(c.Removed, "part")+" removed")
	}
	if c.Moved > 0 {
		out = append(out, plural(c.Moved, "part")+" moved")
	}
	if n := c.markup(); n > 0 {
		out = append(out, outsideWords(n))
	}
	return out
}

// join puts the counts of two chunks of one update together. On a real
// call each chunk counts what it carried over itself, so they add up; on a
// dry run every chunk is checked against the same translation, so the
// larger count is the update's.
func (c carriedCounts) join(other carriedCounts, dryRun bool) carriedCounts {
	put := func(a, b int) int {
		if dryRun {
			return max(a, b)
		}
		return a + b
	}
	out := carriedCounts{Removed: put(c.Removed, other.Removed), Moved: put(c.Moved, other.Moved)}
	if c.Markup != nil || other.Markup != nil {
		n := put(c.markup(), other.markup())
		out.Markup = &n
	}
	return out
}

// outsideWords counts changes outside the texts, as the plugin's What
// changed screen does.
func outsideWords(n int) string { return plural(n, "change") + " outside the texts" }

// outsideKinds and outsideChanges are the plugin's words for what changed
// outside the texts and how.
var (
	outsideKinds   = map[string]string{"link": "Link", "code": "Code", "image": "Image", "layout": "Layout", "other": "Element without text"}
	outsideChanges = map[string]string{"added": "new"}
)

// writeOutside lists what changed outside the texts in the site's order,
// each with what to find it by: "Link changed: our pruning guide", "Image
// new: roses.jpg". Changes that read the same are one line with their
// number. It writes nothing when nothing changed there.
func writeOutside(w io.Writer, changes []segments.MarkupChange) {
	if len(changes) == 0 {
		return
	}
	times := map[segments.MarkupChange]int{}
	var kinds []segments.MarkupChange
	for _, c := range changes {
		if times[c] == 0 {
			kinds = append(kinds, c)
		}
		times[c]++
	}
	fmt.Fprintln(w, "Outside the texts:")
	for _, c := range kinds {
		what, change := outsideKinds[c.What], outsideChanges[c.Change]
		if what == "" {
			what = capitalize(c.What)
		}
		if change == "" {
			change = c.Change
		}
		line := fmt.Sprintf("  %s %s", what, change)
		if c.About != "" {
			line += ": " + c.About
		}
		if n := times[c]; n > 1 {
			line += fmt.Sprintf(" (%d times)", n)
		}
		fmt.Fprintln(w, line)
	}
}

// noTextsLine and carriedLine say what an update does with the changes
// outside the texts, in the plugin's words: alone, and next to texts.
const (
	noTextsLine = "Nothing has to be translated for this update, so it costs nothing."
	carriedLine = "An update carries this over without translating anything."
	keptLine    = "What someone changed in the translation stays."
)

// writeCarried lists the changes outside the texts and says what an update
// does with them; when it has no text to translate, with the command that
// carries it out. It writes nothing when nothing changed there.
func writeCarried(w io.Writer, changes []segments.MarkupChange, noTexts bool, command string) {
	if len(changes) == 0 {
		return
	}
	writeOutside(w, changes)
	if !noTexts {
		fmt.Fprintln(w, carriedLine+" "+keptLine)
		return
	}
	fmt.Fprintln(w, noTextsLine+" "+keptLine)
	fmt.Fprintln(w, "Carry it out with: "+command)
}

func carryCommand(id int, edition string) string {
	return fmt.Sprintf("sitechorus sync %d --edition %s --update", id, edition)
}
