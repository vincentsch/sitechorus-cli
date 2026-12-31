package fakesite

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// indexNow is what the plugin keeps for IndexNow beside the setting: the
// key, made the first time the setting is turned on and kept when it is
// turned off, the pages and launches that wait to be sent, and the last
// request's result.
type indexNow struct {
	key      string
	pages    []int
	launches []string
	last     map[string]any
}

// fakeIndexNowKey is the key the fake makes when IndexNow is turned on for
// the first time. The plugin makes a random one; a key file is public.
const fakeIndexNowKey = "0f4d2c8e6a1b4f3c9e7d5a2b8c6e4f10"

// The plugin's sentences about IndexNow (Seo\IndexNow).
const (
	indexNowOff         = "SiteChorus does not tell search engines about changes. They find new and changed pages on their next visit."
	indexNowOn          = "SiteChorus tells search engines about new and changed pages in your live languages a few minutes after they change."
	indexNowDiscouraged = "Your site asks search engines not to index it (Settings, Reading), so SiteChorus sends nothing."
)

func indexNowSenderSentence(sender string) string {
	return fmt.Sprintf("%[1]s already tells search engines about new and changed pages, translations included. SiteChorus leaves that to %[1]s and tells them only when a language goes live.", sender)
}

// indexNowSends reports whether SiteChorus tells search engines at all: the
// setting is on and the site does not discourage search engines. The
// caller holds s.mu.
func (s *Site) indexNowSends() bool {
	return s.settings.IndexNow && !s.opts.DiscouragesSearchEngines
}

// indexNowView is indexnow as GET /settings answers it. The key file's
// address shows while the setting is on and the key exists, so not on the
// dry run that turns it on for the first time. The caller holds s.mu.
func (s *Site) indexNowView(r *http.Request, on bool) map[string]any {
	var keyURL, sender, last any
	if on && s.indexnow.key != "" {
		keyURL = s.baseURL(r) + "/" + s.indexnow.key + ".txt"
	}
	if s.opts.IndexNowSender != "" {
		sender = s.opts.IndexNowSender
	}
	if s.indexnow.last != nil {
		last = copyMap(s.indexnow.last)
	}
	sentence := indexNowOff
	switch {
	case on && s.opts.DiscouragesSearchEngines:
		sentence = indexNowDiscouraged
	case on && s.opts.IndexNowSender != "":
		sentence = indexNowSenderSentence(s.opts.IndexNowSender)
	case on:
		sentence = indexNowOn
	}
	return map[string]any{
		"enabled": on, "key_url": keyURL, "other_sender": sender,
		"pending":  map[string]any{"pages": len(s.indexnow.pages), "launches": append([]string{}, s.indexnow.launches...)},
		"last":     last,
		"sentence": sentence,
	}
}

// indexNowTurned follows a saved change of the setting: turning it on
// makes the key when there is none yet; turning it off empties what waits
// to be sent and keeps the key. The caller holds s.mu.
func (s *Site) indexNowTurned(on bool) {
	if on {
		if s.indexnow.key == "" {
			s.indexnow.key = fakeIndexNowKey
		}
		return
	}
	s.indexnow.pages, s.indexnow.launches = nil, nil
}

// languageWentLive queues a launch for IndexNow while SiteChorus tells
// search engines, as every launch path of the plugin does. The caller
// holds s.mu.
func (s *Site) languageWentLive(edition string) {
	if s.indexNowSends() && !containsText(s.indexnow.launches, edition) {
		s.indexnow.launches = append(s.indexnow.launches, edition)
	}
}

// QueueIndexNow makes pages wait to be sent through IndexNow, as saving
// them in a live language does while the setting is on, and languages
// wait as launches.
func (s *Site) QueueIndexNow(posts []int, launches ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.indexnow.pages = append(s.indexnow.pages, posts...)
	for _, e := range launches {
		if !containsText(s.indexnow.launches, e) {
			s.indexnow.launches = append(s.indexnow.launches, e)
		}
	}
}

// SendIndexNow runs the plugin's background action once, which tells
// search engines what waits a few minutes after a change: one request per
// waiting launch, then one for the pages. IndexNow answers every request
// of this run with status: 200 or 202 is accepted, 400, 403 or 422
// refused, 429 asks to wait, and anything else, 0 for no answer, is
// unclear. Each accepted, refused or unclear request is an activity entry
// of SiteChorus itself (the kind search_engines), and indexnow.last shows
// the run's result. A wait keeps everything queued; otherwise the queue
// empties, as the plugin does not send refused addresses again. Nothing
// is sent while SiteChorus does not tell search engines.
func (s *Site) SendIndexNow(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.indexNowSends() || s.indexnow.key == "" {
		return
	}
	host := s.host
	if host == "" {
		host = "fake-site.test"
	}
	home := "http://" + host + s.prefix
	type request struct {
		kind, edition string
		urls          []string
	}
	var requests []request
	for _, e := range s.indexnow.launches {
		urls := []string{home + "/" + e + "/"}
		for _, o := range s.sortedObjects() {
			if o.Kind == "post" && o.Edition == e && o.PostStatus == "publish" {
				urls = append(urls, fmt.Sprintf("%s/?p=%d", home, o.ID))
			}
		}
		requests = append(requests, request{"launch", e, urls})
	}
	if len(s.indexnow.pages) > 0 {
		var urls []string
		for _, id := range s.indexnow.pages {
			urls = append(urls, fmt.Sprintf("%s/?p=%d", home, id))
		}
		requests = append(requests, request{"changes", "", urls})
	}
	if len(requests) == 0 {
		return
	}
	result := "unclear"
	switch status {
	case 200, 202:
		result = "accepted"
	case 400, 403, 422:
		result = "refused"
	case 429:
		result = "waiting"
	}
	var code any
	if result != "unclear" {
		code = status
	}
	at := s.offsetNow()
	last := func(req request, sentence string) map[string]any {
		var edition any
		if req.edition != "" {
			edition = req.edition
		}
		return map[string]any{
			"at": at.Format(time.RFC3339), "kind": req.kind, "edition": edition, "host": host,
			"addresses": len(req.urls), "result": result, "status": code, "sentence": sentence,
		}
	}
	if result == "waiting" {
		// A wait stops the run before anything is sent: every request stays
		// queued for the next run.
		s.indexnow.last = last(requests[0], fmt.Sprintf("IndexNow asked SiteChorus to wait. It sends the addresses again after %s.", at.Add(time.Hour).Format("15:04")))
		return
	}
	var shown map[string]any
	for _, req := range requests {
		count := len(req.urls)
		sentence := s.indexNowResult(req.kind, req.edition, result, status, count, host)
		entry := last(req, sentence)
		if shown == nil || (shown["result"] == "accepted" && result != "accepted") {
			shown = entry
		}
		addresses := req.urls
		if len(addresses) > 100 {
			addresses = addresses[:100]
		}
		details := map[string]any{"host": host, "kind": req.kind, "edition": entry["edition"], "count": count, "status": code, "addresses": addresses}
		action, message := "search_engines_notified", ""
		switch {
		case result == "accepted" && req.kind == "launch":
			message = fmt.Sprintf("Told search engines about %d %s of %s, which went live (IndexNow).", count, pick(count, "page", "pages"), s.editionNameLocked(req.edition))
		case result == "accepted":
			message = fmt.Sprintf("Told search engines about %d new or changed %s (IndexNow).", count, pick(count, "page", "pages"))
		case result == "refused":
			action, message = "search_engines_refused", fmt.Sprintf("IndexNow refused %d %s. %s", count, pick(count, "address", "addresses"), sentence)
		default:
			action, message = "search_engines_refused", fmt.Sprintf("IndexNow did not answer about %d %s. SiteChorus does not send %s again.", count, pick(count, "address", "addresses"), pick(count, "it", "them"))
		}
		seq := len(s.activity) + 1
		s.activity = append(s.activity, &activityEntry{
			seq: seq, id: activityID(seq), at: at, action: action, edition: req.edition,
			userID: 0, channel: "system", message: message, details: details,
		})
	}
	s.indexnow.last = shown
	s.indexnow.pages, s.indexnow.launches = nil, nil
}

// indexNowResult is the sentence of a request's result, as indexnow.last
// shows it (IndexNowRun::sentence). The caller holds s.mu.
func (s *Site) indexNowResult(kind, edition, result string, status, count int, host string) string {
	switch {
	case result == "accepted" && kind == "launch":
		return fmt.Sprintf("Told search engines about %d %s of %s, which went live.", count, pick(count, "page", "pages"), s.editionNameLocked(edition))
	case result == "accepted":
		return fmt.Sprintf("Told search engines about %d new or changed %s.", count, pick(count, "page", "pages"))
	case status == 403:
		return fmt.Sprintf("IndexNow could not read the key file at http://%s%s/%s.txt. Open that address: it must show the key. A security plugin or a cache may block it. SiteChorus does not send these addresses again.", host, s.prefix, s.indexnow.key)
	case status == 422:
		return fmt.Sprintf("IndexNow says that these addresses do not belong to %s, or that the key does not match the key file. SiteChorus does not send these addresses again.", host)
	case status == 400:
		return "IndexNow could not read the request. SiteChorus does not send these addresses again."
	}
	return "IndexNow did not answer, so SiteChorus cannot tell whether search engines got the addresses. It does not send them again; search engines find the pages on their next visit."
}

// seoTitlesCursorPrefix marks the cursors of GET /seo/titles.
const seoTitlesCursorPrefix = "seo_titles:"

// seoTitles is GET /seo/titles: the titles more than one of a language's
// own published pages and posts use, compared as the database compares
// them (trimmed, without regard to case), in title order, each with its
// pages in ID order (Seo\TitleReport). A page's original is its
// translation group's original, null for an original itself and for a
// page without a group; originals_differ is true when the originals of a
// title's pages have different titles.
func (s *Site) seoTitles(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	edition, status, body := s.mediaEdition(c)
	if edition == "" {
		return status, body
	}
	keys, groups := s.sharedTitles(edition)
	pagesInAll, differ := 0, 0
	sources := map[string]bool{}
	items := make([]any, 0, len(keys))
	for _, key := range keys {
		var pages []any
		originals := map[string]bool{}
		for _, p := range groups[key] {
			var original any
			if p.original != nil {
				original = map[string]any{"id": p.original.ID, "title": p.original.readableTitle()}
				originals[strings.ToLower(strings.TrimSpace(p.original.Title))] = true
			}
			pages = append(pages, map[string]any{
				"id": p.page.ID, "type": p.page.Type, "title": p.page.Title,
				"url": fmt.Sprintf("%s/?p=%d", s.baseURL(r), p.page.ID), "original": original,
			})
		}
		differs := len(originals) > 1
		if differs {
			differ++
			for _, p := range groups[key] {
				if p.original != nil {
					sources[p.original.Edition] = true
				}
			}
		}
		pagesInAll += len(pages)
		items = append(items, map[string]any{"title": strings.TrimSpace(groups[key][0].page.Title), "originals_differ": differs, "pages": pages})
	}
	status, out := page(c, seoTitlesCursorPrefix, keys, items)
	answer, ok := out.(map[string]any)
	if status != 200 || !ok {
		return status, out
	}
	answer["edition"], answer["titles"], answer["pages"] = edition, len(keys), pagesInAll
	answer["sentence"] = s.titlesSentence(edition, edition == s.mainID(), len(keys), pagesInAll, differ, sources)
	return 200, answer
}

// titledPage is a published page of a language and its group's original,
// nil for an original itself and for a page without a group.
type titledPage struct {
	page     *object
	original *object
}

// sharedTitles are the titles more than one of a language's own published
// pages and posts use, as keys in title order, and each key's pages in ID
// order. The caller holds s.mu.
func (s *Site) sharedTitles(edition string) ([]string, map[string][]titledPage) {
	groups := map[string][]titledPage{}
	for _, o := range s.sortedObjects() {
		if o.Kind != "post" || o.Edition != edition || o.PostStatus != "publish" || strings.TrimSpace(o.Title) == "" {
			continue
		}
		var original *object
		if o.Role != "original" {
			original = s.memberRole(o.Group, "original")
		}
		key := strings.ToLower(strings.TrimSpace(o.Title))
		groups[key] = append(groups[key], titledPage{o, original})
	}
	var keys []string
	for key, pages := range groups {
		if len(pages) > 1 {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys, groups
}

// titlesSentence is the titles report in one or two sentences, in the
// plugin's words. The caller holds s.mu.
func (s *Site) titlesSentence(edition string, isMain bool, titles, pages, differ int, sources map[string]bool) string {
	name := s.editionNameLocked(edition)
	if titles == 0 {
		return fmt.Sprintf("No two published %s pages share a title.", name)
	}
	first := fmt.Sprintf("%s titles are each used by more than one published %s page (%s).", number(titles), name, plural(pages, "page"))
	if titles == 1 {
		first = fmt.Sprintf("1 title is used by more than one published %s page (%s).", name, plural(pages, "page"))
	}
	if isMain || differ == 0 {
		return first
	}
	from := ""
	if len(sources) == 1 {
		for id := range sources {
			from = s.editionNameLocked(id) + " "
		}
	}
	if titles == 1 {
		return first + fmt.Sprintf(" Its pages come from %soriginals with different titles.", from)
	}
	return first + fmt.Sprintf(" For %s of them, the pages come from %soriginals with different titles.", number(differ), from)
}

// memberRole is the member of a group with a role, such as its original.
// The caller holds s.mu.
func (s *Site) memberRole(group, role string) *object {
	if group == "" {
		return nil
	}
	for _, o := range s.objects {
		if o.Group == group && o.Role == role {
			return o
		}
	}
	return nil
}

// RetitlePost gives a post another title, as a person does in the editor,
// so that tests can make pages of a language share a title.
func (s *Site) RetitlePost(id int, title string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o := s.findObject("post", id); o != nil {
		o.Title = title
	}
}
