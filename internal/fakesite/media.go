package fakesite

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// image is one file of the fixture site's media library. Its texts in the
// main language are main; texts holds the other languages' texts by
// edition, and versions the image versions by edition.
type image struct {
	id       int
	title    string
	file     string
	isImage  bool
	main     map[string]string
	texts    map[string]map[string]string
	versions map[string]int
}

// mediaFields are an image's texts in the order the plugin names them.
var mediaFields = []string{"alt", "caption", "title", "description"}

// mediaFieldNames name the fields in run notes.
var mediaFieldNames = map[string]string{"alt": "alt text", "caption": "caption", "title": "title", "description": "description"}

// seedImages is the fixture site's media library: a photo with its German
// alt text, a photo whose texts are still English only, an image with no
// texts at all, a picture with German words in it that stands in for the
// first photo on German pages, a free picture, and a PDF.
func seedImages() []*image {
	return []*image{
		{id: 70, title: "Raised bed in spring", file: "raised-bed.jpg", isImage: true,
			main:     map[string]string{"alt": "A raised bed with young lettuce", "title": "Raised bed in spring"},
			texts:    map[string]map[string]string{"de": {"alt": "Ein Hochbeet mit jungem Salat", "title": "Hochbeet im Frühling"}},
			versions: map[string]int{"de": 73}},
		{id: 71, title: "Garden tools", file: "garden-tools.jpg", isImage: true,
			main:  map[string]string{"alt": "Garden tools on a bench", "caption": "Clean tools last longer."},
			texts: map[string]map[string]string{}, versions: map[string]int{}},
		{id: 72, title: "Compost heap", file: "compost.jpg", isImage: true,
			main: map[string]string{}, texts: map[string]map[string]string{}, versions: map[string]int{}},
		{id: 73, title: "Raised bed (German)", file: "hochbeet.png", isImage: true,
			main: map[string]string{}, texts: map[string]map[string]string{}, versions: map[string]int{}},
		{id: 74, title: "Watering can", file: "watering-can.png", isImage: true,
			main: map[string]string{"alt": "A green watering can"}, texts: map[string]map[string]string{}, versions: map[string]int{}},
		{id: 75, title: "Planting guide", file: "planting-guide.pdf",
			main: map[string]string{"title": "Planting guide"}, texts: map[string]map[string]string{}, versions: map[string]int{}},
	}
}

// findImage returns a media file by ID. The caller holds s.mu.
func (s *Site) findImage(id int) *image {
	for _, m := range s.images {
		if m.id == id {
			return m
		}
	}
	return nil
}

// missingFields are the texts an image has in the main language and not
// in an edition.
func (m *image) missingFields(edition string) []string {
	var out []string
	for _, f := range mediaFields {
		if m.main[f] != "" && m.texts[edition][f] == "" {
			out = append(out, f)
		}
	}
	return out
}

// counted reports whether the coverage counts an image: an image with a
// text in the main language.
func (m *image) counted() bool {
	if !m.isImage {
		return false
	}
	for _, f := range mediaFields {
		if m.main[f] != "" {
			return true
		}
	}
	return false
}

// mediaCoverage is GET /coverage's media list: for each language besides
// the main one, the images with texts in the main language and those of
// them that miss a text in the language. The caller holds s.mu.
func (s *Site) mediaCoverage() []any {
	out := []any{}
	for _, edition := range s.orderedIDs() {
		if edition == s.mainID() {
			continue
		}
		images, missing := 0, 0
		for _, m := range s.images {
			if !m.counted() {
				continue
			}
			images++
			if len(m.missingFields(edition)) > 0 {
				missing++
			}
		}
		out = append(out, map[string]any{"edition": edition, "images": images, "missing": missing})
	}
	return out
}

// mediaEdition reads the edition a check is about. The caller holds s.mu.
func (s *Site) mediaEdition(c *call) (string, int, any) {
	edition := c.query.Get("edition")
	if edition == "" {
		status, body := apiError(400, "sitechorus_invalid_parameter", "Name the language with edition.", map[string]any{"params": map[string]any{"edition": "edition is required."}})
		return "", status, body
	}
	if s.findEdition(edition) < 0 {
		status, body := editionNotFound(edition)
		return "", status, body
	}
	return edition, 0, nil
}

// linkCounts is the fake's link index: the links to pages of the site in
// each language's published pages and posts.
var linkCounts = map[string]map[string]int{
	"en": {"own_language": 5, "other_addresses": 1},
	"de": {"own_language": 1, "mapped": 2, "other_language": 1, "not_checked": 1},
}

// seoLinks is GET /seo/links: what the links in a language's pages lead
// to, with one sentence per count that is not 0.
func (s *Site) seoLinks(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	edition, status, body := s.mediaEdition(c)
	if edition == "" {
		return status, body
	}
	counts := linkCounts[edition]
	links := 0
	for _, n := range counts {
		links += n
	}
	name, main := s.editionNameLocked(edition), s.editionNameLocked(s.mainID())
	// The plugin's sentences (Seo\LinkReport): while the index is built,
	// that comes first, and no link found then says nothing about the
	// pages; then one per count that is not 0. The fixture's links lead
	// into the main language.
	var sentences []string
	index := map[string]any{"state": "done", "left": 0}
	switch {
	case s.indexLeft < 0:
		index = map[string]any{"state": "building", "left": nil}
		sentences = append(sentences, "SiteChorus has not read the links of your pages yet, so these counts are not complete.")
	case s.indexLeft > 0:
		index = map[string]any{"state": "building", "left": s.indexLeft}
		sentences = append(sentences, fmt.Sprintf("SiteChorus is still reading the links of %s, so these counts are not complete yet.", plural(s.indexLeft, "page")))
	}
	switch {
	case links == 0 && len(sentences) > 0:
	case links == 0:
		sentences = append(sentences, fmt.Sprintf("%s pages and posts hold no links to pages of this site.", name))
	default:
		sentences = append(sentences, fmt.Sprintf("%s pages and posts hold %s.", name, pick(links, "1 link to a page of this site", plural(links, "link")+" to pages of this site")))
		if n := counts["own_language"]; n > 0 {
			sentences = append(sentences, pick(n, fmt.Sprintf("1 leads to a page in %s.", name), fmt.Sprintf("%d lead to pages in %s.", n, name)))
		}
		if n := counts["mapped"]; n > 0 {
			sentences = append(sentences, pick(n,
				fmt.Sprintf("1 points to a page in %s that has a version in %s, and visitors get the version in %s.", main, name, name),
				fmt.Sprintf("%d point to pages in %s that have a version in %s, and visitors get the versions in %s.", n, main, name, name)))
		}
		if n := counts["other_language"]; n > 0 {
			sentences = append(sentences, pick(n,
				fmt.Sprintf("1 leads to a page in %s without a version in %s.", main, name),
				fmt.Sprintf("%d lead to pages in %s without a version in %s.", n, main, name)))
		}
		if n := counts["other_addresses"]; n > 0 {
			sentences = append(sentences, pick(n,
				"1 leads to an address that shows no page, post or category, such as a file.",
				fmt.Sprintf("%d lead to addresses that show no page, post or category, such as files and archives.", n)))
		}
		if n := counts["not_checked"]; n > 0 {
			sentences = append(sentences, pick(n,
				"1 is not checked yet, or led to no page when it was last checked.",
				fmt.Sprintf("%d are not checked yet, or led to no page when they were last checked.", n)))
		}
	}
	return 200, map[string]any{
		"edition": edition, "links": links, "own_language": counts["own_language"], "mapped": counts["mapped"],
		"other_language": counts["other_language"], "other_addresses": counts["other_addresses"], "not_checked": counts["not_checked"],
		"sentence": strings.Join(sentences, " "), "index": index,
	}
}

// BuildIndex makes the link and image index still be built, with left
// pages to read; -1 is the backfill, before SiteChorus has listed the
// pages that existed, and 0 a complete index again. The counts of
// GET /seo/links and GET /seo/images are not complete meanwhile.
func (s *Site) BuildIndex(left int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.indexLeft = left
}

const seoImagesCursorPrefix = "seo-images:"

// seoImages is GET /seo/images: which images of a language's pages lack
// an alt text in it, or a version it would need. Every image of the
// fixture site shows on every language's pages.
func (s *Site) seoImages(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	edition, status, body := s.mediaEdition(c)
	if edition == "" {
		return status, body
	}
	isMain := edition == s.mainID()
	total, altMissing, versionMissing := 0, 0, 0
	sources := map[string]bool{}
	var ids []string
	var items []any
	for _, m := range s.images {
		if !m.isImage || s.isVersion(m.id) {
			continue
		}
		total++
		alt := "none"
		switch {
		case isMain && m.main["alt"] != "", !isMain && m.texts[edition]["alt"] != "":
			alt = "translated"
		case m.main["alt"] != "":
			alt = "main_language"
		}
		var version any
		if v, ok := m.versions[edition]; ok {
			version = v
		}
		lacks := !isMain && version == nil && len(m.versions) > 0
		if alt != "translated" {
			altMissing++
		}
		if lacks {
			versionMissing++
			for other := range m.versions {
				sources[other] = true
			}
		}
		if alt != "translated" || lacks {
			ids = append(ids, strconv.Itoa(m.id))
			items = append(items, map[string]any{"id": m.id, "title": m.title, "alt": alt, "version": version, "version_missing": lacks})
		}
	}
	// The plugin's sentences (Seo\ImageReport): while the index is
	// built, that comes first, and no image found then says nothing about
	// the pages.
	name := s.editionNameLocked(edition)
	index := map[string]any{"state": "done", "left": 0}
	building := ""
	if s.indexLeft != 0 {
		left := max(s.indexLeft, 1)
		index = map[string]any{"state": "building", "left": left}
		building = fmt.Sprintf("SiteChorus is still reading the images of %s, so these counts are not complete yet.", plural(left, "page"))
	}
	sentence := fmt.Sprintf("%d of %d images on %s pages %s no %s alt text.", altMissing, total, name, pick(altMissing, "has", "have"), name)
	switch {
	case total == 0:
		sentence = fmt.Sprintf("%s pages show no images from the media library.", name)
	case altMissing == 0:
		sentence = pick(total, fmt.Sprintf("1 image on %s pages has its %s alt text.", name, name), fmt.Sprintf("All %d images on %s pages have their %s alt text.", total, name, name))
	}
	if versionMissing > 0 && total > 0 {
		from := "other languages"
		if len(sources) == 1 {
			for other := range sources {
				from = s.editionNameLocked(other)
			}
		}
		sentence += fmt.Sprintf(" %d %s a version in %s but not in %s.", versionMissing, pick(versionMissing, "image has", "images have"), from, name)
	}
	status, out := page(c, seoImagesCursorPrefix, ids, items)
	answer, ok := out.(map[string]any)
	if status != 200 || !ok {
		return status, out
	}
	switch {
	case building != "" && total == 0:
		sentence = building
	case building != "":
		sentence = building + " " + sentence
	}
	answer["edition"], answer["images"], answer["alt_missing"], answer["version_missing"], answer["sentence"] = edition, total, altMissing, versionMissing, sentence
	answer["index"] = index
	return 200, answer
}

// isVersion reports whether an image stands in for another image in some
// language. The caller holds s.mu.
func (s *Site) isVersion(id int) bool {
	for _, m := range s.images {
		for _, v := range m.versions {
			if v == id {
				return true
			}
		}
	}
	return false
}

// mediaVersionsLimit is how many image versions the fake keeps in all
// languages together, its stand-in for the plugin's 32 KB.
const mediaVersionsLimit = 4

// versionsView is GET /media/{id}/versions for an image whose versions
// are versions. The caller holds s.mu.
func (s *Site) versionsView(m *image, versions map[string]int) map[string]any {
	list, of := []any{}, []any{}
	var lines []string
	for _, edition := range s.orderedIDs() {
		v, ok := versions[edition]
		if !ok {
			continue
		}
		version := s.findImage(v)
		list = append(list, map[string]any{"edition": edition, "image": map[string]any{
			"id": v, "title": version.title, "url": "https://example.test/wp-content/uploads/" + version.file,
			"edit_url": fmt.Sprintf("https://example.test/wp-admin/post.php?post=%d&action=edit", v),
		}})
		lines = append(lines, fmt.Sprintf("%s pages show %q instead of this image.", s.editionNameLocked(edition), version.title))
	}
	for _, other := range s.images {
		for _, edition := range s.orderedIDs() {
			if v, ok := other.versions[edition]; ok && v == m.id && other.id != m.id {
				of = append(of, map[string]any{"edition": edition, "image": map[string]any{"id": other.id, "title": other.title}})
				lines = append(lines, fmt.Sprintf("%s pages show this image instead of %q.", s.editionNameLocked(edition), other.title))
			}
		}
	}
	switch {
	case len(lines) == 0:
		lines = append(lines, "Pages in every language show this image.")
	case len(list) > 0:
		lines = append(lines, "Pages in the other languages show this image.")
	}
	return map[string]any{"id": m.id, "title": m.title, "versions": list, "version_of": of, "sentence": strings.Join(lines, " ")}
}

// pathImage reads the image a versions route names. The caller holds s.mu.
func (s *Site) pathImage(c *call) (*image, int, any) {
	id, err := strconv.Atoi(c.params[0])
	m := s.findImage(id)
	if err != nil || m == nil {
		// As the plugin's MediaVersionsService: the attachment as a post.
		status, body := apiError(404, "sitechorus_object_not_found", fmt.Sprintf("There is no media file with the ID %s.", c.params[0]), map[string]any{"kind": "post", "id": max(1, id)})
		return nil, status, body
	}
	return m, 0, nil
}

func (s *Site) getMediaVersions(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, status, body := s.pathImage(c)
	if m == nil {
		return status, body
	}
	return 200, s.versionsView(m, m.versions)
}

func invalidMediaVersion(status int, reason, message string, details map[string]any) (int, any) {
	all := map[string]any{"reason": reason}
	for k, v := range details {
		all[k] = v
	}
	return apiError(status, "sitechorus_invalid_media_version", message, all)
}

// mediaVersionTarget reads the image and the edition of a versions write.
// The caller holds s.mu.
func (s *Site) mediaVersionTarget(c *call) (*image, string, int, any) {
	m, status, body := s.pathImage(c)
	if m == nil {
		return nil, "", status, body
	}
	edition := c.params[1]
	i := s.findEdition(edition)
	if i < 0 {
		status, body := editionNotFound(edition)
		return nil, "", status, body
	}
	if s.editions[i].Main {
		status, body := apiError(409, "sitechorus_main_edition_media_versions", fmt.Sprintf("%s is the main language, so its pages always show the image itself. Give the version to another language.", s.editions[i].Name),
			map[string]any{"id": m.id, "edition": edition, "edit_url": fmt.Sprintf("https://example.test/wp-admin/post.php?post=%d&action=edit", m.id)})
		return nil, "", status, body
	}
	return m, edition, 0, nil
}

// setMediaVersion is PUT /media/{id}/versions/{edition}.
func (s *Site) setMediaVersion(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range c.body {
		if key != "image" && key != "dry_run" {
			return apiError(400, "sitechorus_invalid_parameter", fmt.Sprintf("%s is not a valid property of the request.", key), map[string]any{"params": map[string]any{key: "Send only image."}})
		}
	}
	n, isNumber := c.body["image"].(float64)
	if !isNumber || n != float64(int(n)) || n < 1 {
		return apiError(400, "sitechorus_invalid_parameter", "Name the version with image, the ID of an image.", map[string]any{"params": map[string]any{"image": "Use the ID of an image."}})
	}
	m, edition, status, body := s.mediaVersionTarget(c)
	if m == nil {
		return status, body
	}
	// The plugin's refusals (Media\MediaVersionsService), with the image,
	// the language and the version in their details.
	language := s.editionNameLocked(edition)
	version := s.findImage(int(n))
	refuse := func(status int, reason, message string, image int) (int, any) {
		details := map[string]any{"id": m.id, "edition": edition, "version": int(n)}
		if image != 0 {
			details["image"] = image
		}
		return invalidMediaVersion(status, reason, message, details)
	}
	switch {
	case !m.isImage:
		return invalidMediaVersion(400, "not_image", fmt.Sprintf("%q is not an image. Only images can have a version for a language.", m.title), map[string]any{"id": m.id, "edition": edition, "version": nil})
	case version == nil || !version.isImage:
		return refuse(400, "not_image", fmt.Sprintf("The media library has no image with the ID %d. Choose an image as the version.", int(n)), 0)
	case version.id == m.id:
		return refuse(400, "same_image", fmt.Sprintf("The version must be another image than %q itself.", m.title), 0)
	}
	for _, other := range s.images {
		for e, v := range other.versions {
			if v == m.id {
				return refuse(409, "chained", fmt.Sprintf("This image is itself a version of %q, so it cannot have versions of its own. Give %q the version instead.", other.title, other.title), other.id)
			}
			if e == edition && v == version.id && other.id != m.id {
				return refuse(409, "taken", fmt.Sprintf("This image is already the %s version of %q. An image can stand in for one image in each language; choose another one.", language, other.title), other.id)
			}
		}
	}
	if len(version.versions) > 0 {
		return refuse(409, "chained", "The image you chose has versions of its own, so it cannot be another image's version. Choose an image without versions.", 0)
	}
	next := map[string]int{}
	total := 0
	for e, v := range m.versions {
		next[e] = v
	}
	changed := next[edition] != version.id
	next[edition] = version.id
	for _, other := range s.images {
		if other.id != m.id {
			total += len(other.versions)
		}
	}
	if changed && total+len(next) > mediaVersionsLimit {
		return apiError(409, "sitechorus_media_versions_full", "The image versions of all languages together would be larger than 32 KB. Remove versions that are no longer needed first.", map[string]any{"max_bytes": 32768})
	}
	if !c.dryRun && changed {
		m.versions = next
		s.logActivity(c, "media_version_changed", fmt.Sprintf("Set the %s version of the image %q.", language, m.title), map[string]any{"kind": "post", "id": m.id}, edition, map[string]any{"version": version.id})
	}
	summary := fmt.Sprintf("%q is already the %s version of the image %q. Nothing changed.", version.title, language, m.title)
	if changed {
		summary = fmt.Sprintf("Set %q as the %s version of the image %q. %s pages now show it wherever %q appears, with the texts of %q.", version.title, language, m.title, language, m.title, m.title)
		if c.dryRun {
			summary = fmt.Sprintf("Set %q as the %s version of the image %q. %s pages then show it wherever %q appears, with the texts of %q.", version.title, language, m.title, language, m.title, m.title)
		}
	}
	return 200, map[string]any{"action": "set_media_version", "dry_run": c.dryRun, "changed": changed, "versions": s.versionsView(m, next), "summary": []string{summary}}
}

// removeMediaVersion is DELETE /media/{id}/versions/{edition}.
func (s *Site) removeMediaVersion(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, edition, status, body := s.mediaVersionTarget(c)
	if m == nil {
		return status, body
	}
	language := s.editionNameLocked(edition)
	_, changed := m.versions[edition]
	next := map[string]int{}
	for e, v := range m.versions {
		if e != edition {
			next[e] = v
		}
	}
	if !c.dryRun && changed {
		m.versions = next
		s.logActivity(c, "media_version_changed", fmt.Sprintf("Removed the %s version of the image %q.", language, m.title), map[string]any{"kind": "post", "id": m.id}, edition, map[string]any{"version": nil})
	}
	summary := fmt.Sprintf("The image %q has no %s version, so %s pages show it already. Nothing to remove.", m.title, language, language)
	if changed {
		summary = fmt.Sprintf("Removed the %s version of the image %q. %s pages now show %q again.", language, m.title, language, m.title)
		if c.dryRun {
			summary = fmt.Sprintf("Remove the %s version of the image %q. %s pages then show %q again.", language, m.title, language, m.title)
		}
	}
	return 200, map[string]any{"action": "remove_media_version", "dry_run": c.dryRun, "changed": changed, "versions": s.versionsView(m, next), "summary": []string{summary}}
}

// mediaItems plans a run's image items: one per image and edition for
// the images a media selection names. The caller holds s.mu.
func (s *Site) mediaItems(sel map[string]any, editions []string) ([]*jobItem, int, any) {
	media, _ := sel["media"].(map[string]any)
	var images []*image
	switch {
	case media["ids"] != nil:
		ids, _ := media["ids"].([]any)
		if len(ids) == 0 {
			status, body := apiError(400, "sitechorus_invalid_selection", "media.ids must list at least one image ID.", nil)
			return nil, status, body
		}
		seen := map[int]bool{}
		for _, raw := range ids {
			n, _ := raw.(float64)
			m := s.findImage(int(n))
			if m == nil || !m.isImage {
				status, body := apiError(404, "sitechorus_object_not_found", fmt.Sprintf("There is no image with the ID %v.", raw), map[string]any{"kind": "media", "id": raw})
				return nil, status, body
			}
			if !seen[m.id] {
				seen[m.id] = true
				images = append(images, m)
			}
		}
	case media["filter"] != nil:
		filter, _ := media["filter"].(map[string]any)
		edition, _ := filter["edition"].(string)
		if filter["status"] != "missing" || edition != "" && s.findEdition(edition) < 0 {
			status, body := apiError(400, "sitechorus_invalid_selection", `A media filter takes the status "missing" and a language the site has.`, nil)
			return nil, status, body
		}
		var items []*jobItem
		for _, e := range editions {
			if edition != "" && e != edition {
				continue
			}
			for _, m := range s.images {
				if m.counted() && len(m.missingFields(e)) > 0 {
					items = append(items, s.planImage(m, e))
				}
			}
		}
		return items, 0, nil
	default:
		status, body := apiError(400, "sitechorus_invalid_selection", "Select images with media.ids or media.filter.", nil)
		return nil, status, body
	}
	var items []*jobItem
	for _, m := range images {
		for _, e := range editions {
			items = append(items, s.planImage(m, e))
		}
	}
	return items, 0, nil
}

// planImage decides what a run does for one image and edition. The caller
// holds s.mu.
func (s *Site) planImage(m *image, edition string) *jobItem {
	it := &jobItem{mediaID: m.id, title: m.title, edition: edition, status: "waiting", action: "create"}
	if edition == s.mainID() {
		it.status, it.action, it.note = "skipped", "none", "The main language's texts are the image's own."
		return it
	}
	missing := m.missingFields(edition)
	switch {
	case len(m.main) == 0:
		it.status, it.action, it.note = "skipped", "none", "This image has no texts in the main language to translate."
		return it
	case len(missing) == 0:
		it.status, it.action, it.note = "skipped", "none", "Every text of this image is filled in this language."
		return it
	}
	for _, f := range missing {
		it.add(m.main[f])
	}
	it.print = strings.Join(missing, ",")
	return it
}

// runImage fills an image's empty texts in one edition. The caller holds
// s.mu.
func (s *Site) runImage(it *jobItem, translate func(string) string) {
	m := s.findImage(it.mediaID)
	missing := m.missingFields(it.edition)
	if m.texts[it.edition] == nil {
		m.texts[it.edition] = map[string]string{}
	}
	var names []string
	for _, f := range missing {
		m.texts[it.edition][f] = translate(m.main[f])
		names = append(names, mediaFieldNames[f])
	}
	sort.Strings(names)
	it.status, it.updated = "done", len(missing)
	it.note = "Translated the " + joinNames(names) + "."
}
