package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Arguments every tool shares.

type siteArg struct {
	Site string `json:"site,omitempty" jsonschema:"Saved site to use, as with --site. Default: the site the server was started with, or the current site."`
}

type writeArgs struct {
	DryRun         bool   `json:"dry_run,omitempty" jsonschema:"Show what the change would do without changing anything. Show the summary to the person first."`
	IdempotencyKey string `json:"idempotency_key,omitempty" jsonschema:"Key that makes a retried change apply only once; derive it from the task and reuse it when retrying."`
}

func (w writeArgs) flags() []string {
	if w.IdempotencyKey == "" {
		return nil
	}
	return []string{"--idempotency-key=" + w.IdempotencyKey}
}

type confirmArg struct {
	Confirm bool `json:"confirm,omitempty" jsonschema:"Set to true only after the person agreed to the dry run's summary. Not needed with dry_run."`
}

// Tool arguments.

type noArgs struct {
	siteArg
}

type editionCreateArgs struct {
	siteArg
	writeArgs
	ID              string `json:"id" jsonschema:"Edition ID: lowercase letters, digits and dashes, such as de or pt-br."`
	Language        string `json:"language" jsonschema:"Language tag (BCP 47), such as de or pt-BR."`
	Locale          string `json:"locale" jsonschema:"WordPress locale, such as de_DE."`
	Name            string `json:"name" jsonschema:"Name of the edition, such as German."`
	NativeName      string `json:"native_name,omitempty" jsonschema:"Name in the language itself, such as Deutsch."`
	Direction       string `json:"direction,omitempty" jsonschema:"Text direction: ltr or rtl."`
	Prefix          string `json:"prefix,omitempty" jsonschema:"Serve the edition under this path prefix, such as de for /de/."`
	Domain          string `json:"domain,omitempty" jsonschema:"Serve the edition on this domain, such as de.example.com."`
	FallbackEdition string `json:"fallback_edition,omitempty" jsonschema:"Edition to show when content is missing."`
}

type editionLaunchArgs struct {
	siteArg
	writeArgs
	confirmArg
	ID string `json:"id" jsonschema:"The edition to launch, such as fr."`
}

type coverageArgs struct {
	siteArg
	By      string `json:"by,omitempty" jsonschema:"edition (default) for one row per language, or type for one row per language and content type."`
	Edition string `json:"edition,omitempty" jsonschema:"Only this language's rows."`
}

type contentListArgs struct {
	siteArg
	Edition       string `json:"edition,omitempty" jsonschema:"Content in this edition; with status, the target language of the translations."`
	Status        string `json:"status,omitempty" jsonschema:"Originals whose translation into edition is missing, draft, unknown_baseline, up_to_date or outdated."`
	Kind          string `json:"kind,omitempty" jsonschema:"Only posts (post) or only terms (term)."`
	Type          string `json:"type,omitempty" jsonschema:"Only this post type, or this taxonomy with kind term."`
	Search        string `json:"search,omitempty" jsonschema:"Only content whose title or name contains this text."`
	ModifiedAfter string `json:"modified_after,omitempty" jsonschema:"Only posts changed after this time (ISO 8601)."`
	Limit         int    `json:"limit,omitempty" jsonschema:"Items per page, at most 200."`
	Cursor        string `json:"cursor,omitempty" jsonschema:"The next_cursor of the previous page."`
}

type contentShowArgs struct {
	siteArg
	Kind string `json:"kind,omitempty" jsonschema:"post (default) or term."`
	ID   int    `json:"id" jsonschema:"The post or term ID."`
}

type segmentsGetArgs struct {
	siteArg
	ID      int    `json:"id" jsonschema:"The original post's ID."`
	Edition string `json:"edition" jsonschema:"The target language, such as fr."`
	Only    string `json:"only,omitempty" jsonschema:"Only changed, missing or conflicts parts. Use changed to update an outdated translation."`
}

type segmentsApplyArgs struct {
	siteArg
	writeArgs
	ID       int    `json:"id" jsonschema:"The original post's ID."`
	Edition  string `json:"edition" jsonschema:"The target language, such as fr."`
	Document any    `json:"document" jsonschema:"The translated parts: the document from sitechorus_get_segments with each text translated (keep key, hash, batch_id and source_fingerprint), or {batch_id, source_fingerprint, segments: [{key, hash, text}]}."`
	Status   string `json:"status,omitempty" jsonschema:"publish to publish the translation, draft to keep it a draft; default: leave it as it is (new translations start as drafts)."`
}

type syncArgs struct {
	siteArg
	ID      int    `json:"id" jsonschema:"The original post's ID."`
	Edition string `json:"edition,omitempty" jsonschema:"Only this language."`
}

type markUpToDateArgs struct {
	siteArg
	writeArgs
	confirmArg
	ID      int    `json:"id" jsonschema:"The original post's ID."`
	Edition string `json:"edition" jsonschema:"The language of the translation."`
}

type resolveConflictArgs struct {
	siteArg
	writeArgs
	confirmArg
	ID              int    `json:"id" jsonschema:"The original post's ID."`
	Edition         string `json:"edition" jsonschema:"The language of the translation."`
	Part            string `json:"part" jsonschema:"The key of the part, such as blocks/3/p."`
	Resolution      string `json:"resolution" jsonschema:"keep (keep the hand edit), text (save new text) or take (a fresh translation, or remove a part the original dropped)."`
	Text            string `json:"text,omitempty" jsonschema:"With resolution text: the new text."`
	Source          string `json:"source,omitempty" jsonschema:"With resolution take: the source to translate with (default: the one that last updated the translation)."`
	ConfirmEstimate string `json:"confirm_estimate,omitempty" jsonschema:"With resolution take: the estimate id from the dry run, after the person approved it."`
}

type selectionArgs struct {
	IDs            []int    `json:"ids,omitempty" jsonschema:"Post IDs to translate. Select with ids, with status, or with all."`
	Status         string   `json:"status,omitempty" jsonschema:"Pages whose translation into the one edition is missing, outdated or draft."`
	All            bool     `json:"all,omitempty" jsonschema:"Every page."`
	Editions       []string `json:"editions" jsonschema:"The languages to translate into, such as [\"fr\"]."`
	Source         string   `json:"source" jsonschema:"The translation source, such as manual, agent or wordpress-ai. See sitechorus_list_sources."`
	Type           string   `json:"type,omitempty" jsonschema:"With status: only this post type."`
	Search         string   `json:"search,omitempty" jsonschema:"With status: only pages whose title contains this text."`
	ModifiedAfter  string   `json:"modified_after,omitempty" jsonschema:"With status: only pages changed after this time (ISO 8601)."`
	CreationStatus string   `json:"creation_status,omitempty" jsonschema:"draft or publish: the status of new translations; default: the site's default."`
}

func (s selectionArgs) call() call {
	c := call{args: []string{"translate", "--edition=" + strings.Join(s.Editions, ","), "--source=" + s.Source}}
	for _, id := range s.IDs {
		c.params = append(c.params, strconv.Itoa(id))
	}
	c.args = appendFlag(c.args, "status", s.Status)
	if s.All {
		c.args = append(c.args, "--all")
	}
	c.args = appendFlag(c.args, "type", s.Type)
	c.args = appendFlag(c.args, "search", s.Search)
	c.args = appendFlag(c.args, "modified-after", s.ModifiedAfter)
	switch s.CreationStatus {
	case "draft":
		c.args = append(c.args, "--draft")
	case "publish":
		c.args = append(c.args, "--publish")
	}
	return c
}

type estimateJobArgs struct {
	siteArg
	selectionArgs
	DryRun bool `json:"dry_run,omitempty" jsonschema:"Accepted for every write tool; an estimate starts nothing either way."`
}

type createJobArgs struct {
	siteArg
	writeArgs
	selectionArgs
	ConfirmEstimate string `json:"confirm_estimate,omitempty" jsonschema:"The id of the estimate from sitechorus_estimate_job that the person approved. Required for a paid source."`
}

type jobArgs struct {
	siteArg
	ID string `json:"id" jsonschema:"The run's ID."`
}

type jobCancelArgs struct {
	siteArg
	writeArgs
	ID string `json:"id" jsonschema:"The run's ID."`
}

type member struct {
	ID      int    `json:"id" jsonschema:"The post or term ID."`
	Edition string `json:"edition,omitempty" jsonschema:"The edition this member is in, when it should move there; default: the edition it is in now."`
}

type linkArgs struct {
	siteArg
	writeArgs
	Kind    string   `json:"kind" jsonschema:"post or term."`
	Members []member `json:"members" jsonschema:"At least two posts or terms; the first is the original."`
}

type stringsListArgs struct {
	siteArg
	Edition string `json:"edition,omitempty" jsonschema:"The language whose translations you mean."`
	Status  string `json:"status,omitempty" jsonschema:"untranslated, translated or all."`
	Domain  string `json:"domain,omitempty" jsonschema:"Only texts of this theme or plugin."`
	Search  string `json:"search,omitempty" jsonschema:"Only texts containing this."`
	Context string `json:"context,omitempty" jsonschema:"Only texts whose gettext context contains these words, without regard to case, such as button for the button texts."`
	Limit   int    `json:"limit,omitempty" jsonschema:"Items per page, at most 200."`
	Cursor  string `json:"cursor,omitempty" jsonschema:"The next_cursor of the previous page."`
}

type stringSetArgs struct {
	siteArg
	writeArgs
	ID      string   `json:"id" jsonschema:"The text's ID from sitechorus_list_strings."`
	Edition string   `json:"edition" jsonschema:"The language of the translation."`
	Text    string   `json:"text,omitempty" jsonschema:"The translated text. Give exactly one of text and plural."`
	Plural  []string `json:"plural,omitempty" jsonschema:"For a text whose forms is above 1: one translated text per plural form, in the language's order. Give exactly one of text and plural."`
}

type switcherArgs struct {
	siteArg
	writeArgs
	Location string `json:"location" jsonschema:"header or menu."`
	Menu     string `json:"menu,omitempty" jsonschema:"With location menu: the menu's ID."`
}

func appendFlag(args []string, name, value string) []string {
	if value == "" {
		return args
	}
	return append(args, "--"+name+"="+value)
}

func appendInt(args []string, name string, value int) []string {
	if value == 0 {
		return args
	}
	return append(args, "--"+name+"="+strconv.Itoa(value))
}

// kind says how a tool is annotated.
type kind int

const (
	read kind = iota
	write
	// destructive writes replace or hide something, or make a language
	// visible; their real calls need confirm.
	destructive
)

type toolInfo struct {
	name, title, description string
	kind                     kind
	// enums are the allowed values of string arguments.
	enums map[string][]string
}

// addTool registers a tool whose arguments are In. handle builds the answer.
func addTool[In any](s *sdk.Server, info toolInfo, handle func(context.Context, In) *sdk.CallToolResult) {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(fmt.Sprintf("tool %s: %v", info.name, err))
	}
	for field, values := range info.enums {
		prop := schema.Properties[field]
		if prop == nil {
			panic(fmt.Sprintf("tool %s: no argument %s", info.name, field))
		}
		for _, v := range values {
			prop.Enum = append(prop.Enum, v)
		}
	}
	openWorld := true
	annotations := &sdk.ToolAnnotations{Title: info.title, ReadOnlyHint: info.kind == read, OpenWorldHint: &openWorld}
	if info.kind != read {
		destructiveHint := info.kind == destructive
		annotations.DestructiveHint = &destructiveHint
	}
	tool := &sdk.Tool{Name: info.name, Title: info.title, Description: info.description, InputSchema: schema, Annotations: annotations}
	sdk.AddTool(s, tool, func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, any, error) {
		return handle(ctx, in), nil, nil
	})
}

// needsConfirm refuses the real call of a tool that asks the person first.
func needsConfirm(tool string, dryRun, confirmed bool) *sdk.CallToolResult {
	if dryRun || confirmed {
		return nil
	}
	return refusal(codeConfirmationRequired,
		tool+" changes the site only with confirm: true. Nothing was changed.",
		"Call "+tool+" with dry_run: true and show the summary to the person. If they agree, call it again with confirm: true.")
}

func (s *server) register(srv *sdk.Server) {
	addTool(srv, toolInfo{name: "sitechorus_get_status", title: "Site status", kind: read,
		description: "Site facts, the login, and each language with its state and coverage (up to date, outdated, missing, draft, words to translate). Call first."},
		func(ctx context.Context, in noArgs) *sdk.CallToolResult {
			return toolResult(s.run(ctx, in.Site, call{args: []string{"status"}}))
		})

	addTool(srv, toolInfo{name: "sitechorus_list_editions", title: "Languages", kind: read,
		description: "The site's languages with address, state (live or hidden) and whether they are the main one."},
		func(ctx context.Context, in noArgs) *sdk.CallToolResult {
			return toolResult(s.run(ctx, in.Site, call{args: []string{"editions", "list", "--all"}}))
		})

	addTool(srv, toolInfo{name: "sitechorus_create_edition", title: "Add a language", kind: write,
		enums:       map[string][]string{"direction": {"ltr", "rtl"}},
		description: "Add a language (it starts hidden). Pass dry_run to preview."},
		func(ctx context.Context, in editionCreateArgs) *sdk.CallToolResult {
			args := []string{"editions", "create", "--language=" + in.Language, "--locale=" + in.Locale, "--name=" + in.Name}
			args = appendFlag(args, "native-name", in.NativeName)
			args = appendFlag(args, "direction", in.Direction)
			args = appendFlag(args, "prefix", in.Prefix)
			args = appendFlag(args, "domain", in.Domain)
			args = appendFlag(args, "fallback-edition", in.FallbackEdition)
			args = append(args, in.flags()...)
			return toolResult(s.run(ctx, in.Site, call{args: args, params: []string{in.ID}, dryRun: in.DryRun}))
		})

	addTool(srv, toolInfo{name: "sitechorus_launch_edition", title: "Launch a language", kind: destructive,
		description: "Make a language visible to visitors and search engines. Call with dry_run first, show the summary, and call again with confirm: true after the person agrees."},
		func(ctx context.Context, in editionLaunchArgs) *sdk.CallToolResult {
			if res := needsConfirm("sitechorus_launch_edition", in.DryRun, in.Confirm); res != nil {
				return res
			}
			args := append([]string{"editions", "launch"}, in.flags()...)
			return toolResult(s.run(ctx, in.Site, call{args: args, params: []string{in.ID}, dryRun: in.DryRun}))
		})

	addTool(srv, toolInfo{name: "sitechorus_get_coverage", title: "Coverage", kind: read,
		enums:       map[string][]string{"by": {"edition", "type"}},
		description: "Per language: up to date, outdated, missing and draft counts and words to translate."},
		func(ctx context.Context, in coverageArgs) *sdk.CallToolResult {
			args := appendFlag([]string{"coverage"}, "by", in.By)
			args = appendFlag(args, "edition", in.Edition)
			return toolResult(s.run(ctx, in.Site, call{args: args}))
		})

	addTool(srv, toolInfo{name: "sitechorus_list_content", title: "Content", kind: read,
		enums: map[string][]string{
			"status": {"missing", "draft", "unknown_baseline", "up_to_date", "outdated"},
			"kind":   {"post", "term"},
		},
		description: "Originals with the status of their versions; filter by language, status, type and search; page with limit and cursor."},
		func(ctx context.Context, in contentListArgs) *sdk.CallToolResult {
			args := []string{"content", "list"}
			args = appendFlag(args, "edition", in.Edition)
			args = appendFlag(args, "status", in.Status)
			args = appendFlag(args, "kind", in.Kind)
			args = appendFlag(args, "type", in.Type)
			args = appendFlag(args, "search", in.Search)
			args = appendFlag(args, "modified-after", in.ModifiedAfter)
			args = appendInt(args, "limit", in.Limit)
			args = appendFlag(args, "cursor", in.Cursor)
			return toolResult(s.run(ctx, in.Site, call{args: args}))
		})

	addTool(srv, toolInfo{name: "sitechorus_get_content", title: "One post or term", kind: read,
		enums:       map[string][]string{"kind": {"post", "term"}},
		description: "One post or term with all its versions and their statuses."},
		func(ctx context.Context, in contentShowArgs) *sdk.CallToolResult {
			var params []string
			if in.Kind != "" {
				params = append(params, in.Kind)
			}
			params = append(params, strconv.Itoa(in.ID))
			return toolResult(s.run(ctx, in.Site, call{args: []string{"content", "show"}, params: params}))
		})

	addTool(srv, toolInfo{name: "sitechorus_get_segments", title: "Parts to translate", kind: read,
		enums:       map[string][]string{"only": {"changed", "missing", "conflicts"}},
		description: "The parts of a page to translate into a language, with context, glossary and notes. Use only: changed for an outdated translation. Translate every part that is not locked, keep each <n>…</n> and <n/> placeholder, respect context.max_length, and send the document back with sitechorus_apply_segments."},
		func(ctx context.Context, in segmentsGetArgs) *sdk.CallToolResult {
			args := appendFlag([]string{"segments", "get", "--edition=" + in.Edition}, "only", in.Only)
			return toolResult(s.run(ctx, in.Site, call{args: args, params: []string{strconv.Itoa(in.ID)}}))
		})

	addTool(srv, toolInfo{name: "sitechorus_apply_segments", title: "Apply translated parts", kind: write,
		enums:       map[string][]string{"status": {"publish", "draft"}},
		description: "Apply translated parts to a language; creates the translation if it is missing. Returns applied, skipped and rejected parts and the translation's status. Pass dry_run to check first."},
		func(ctx context.Context, in segmentsApplyArgs) *sdk.CallToolResult {
			doc, err := json.Marshal(in.Document)
			if err != nil || in.Document == nil {
				return refusal("cli_invalid_segments", "document must be the segments document with translated texts.", "Pass the document from sitechorus_get_segments with each text translated.")
			}
			args := appendFlag([]string{"segments", "apply", "--edition=" + in.Edition, "--file=-"}, "status", in.Status)
			args = append(args, in.flags()...)
			return toolResult(s.run(ctx, in.Site, call{args: args, params: []string{strconv.Itoa(in.ID)}, stdin: doc, dryRun: in.DryRun}))
		})

	addTool(srv, toolInfo{name: "sitechorus_get_sync", title: "What changed", kind: read,
		description: "What changed in an original since its translation, with a text diff and the translation's status."},
		func(ctx context.Context, in syncArgs) *sdk.CallToolResult {
			args := appendFlag([]string{"diff"}, "edition", in.Edition)
			return toolResult(s.run(ctx, in.Site, call{args: args, params: []string{strconv.Itoa(in.ID)}}))
		})

	addTool(srv, toolInfo{name: "sitechorus_mark_up_to_date", title: "Mark up to date", kind: destructive,
		description: "Record the translation as current without changing it. Only when the person says the translation is fine: call with dry_run first, then with confirm: true. " +
			"same_as_original counts the parts that still have the original's text, with up to 20 of them; show them to the person before the mark."},
		func(ctx context.Context, in markUpToDateArgs) *sdk.CallToolResult {
			if res := needsConfirm("sitechorus_mark_up_to_date", in.DryRun, in.Confirm); res != nil {
				return res
			}
			args := append([]string{"mark-up-to-date", "--edition=" + in.Edition}, in.flags()...)
			return toolResult(s.run(ctx, in.Site, call{args: args, params: []string{strconv.Itoa(in.ID)}, dryRun: in.DryRun}))
		})

	addTool(srv, toolInfo{name: "sitechorus_resolve_conflict", title: "Settle a decision", kind: destructive,
		enums: map[string][]string{"resolution": {"keep", "take", "text"}},
		description: "Settle a part the person edited by hand: keep, take or new text; a take with a paid source costs money and needs confirm_estimate, the id of the estimate its dry run returned. Ask the person first. " +
			"Call with dry_run: true, show the summary or estimate, and call again with confirm: true (and confirm_estimate for a take with an estimate) after the person agrees."},
		func(ctx context.Context, in resolveConflictArgs) *sdk.CallToolResult {
			args := []string{"conflicts", "resolve", "--edition=" + in.Edition, "--part=" + in.Part}
			switch in.Resolution {
			case "keep":
				args = append(args, "--keep")
			case "text":
				if in.Text == "" {
					return refusal("cli_invalid_arguments", "resolution text needs the new text in text.", "Call again with the new text in text.")
				}
				args = append(args, "--text="+in.Text)
			case "take":
				args = append(args, "--take")
				args = appendFlag(args, "source", in.Source)
				if in.ConfirmEstimate != "" {
					args = append(args, "--confirm-estimate="+in.ConfirmEstimate)
					if !in.DryRun {
						args = append(args, "--yes")
					}
				}
			}
			if in.Resolution != "take" && (in.Source != "" || in.ConfirmEstimate != "") {
				return refusal("cli_invalid_arguments", "source and confirm_estimate work only with resolution take.", "Call again without them, or with resolution take.")
			}
			if res := needsConfirm("sitechorus_resolve_conflict", in.DryRun, in.Confirm); res != nil {
				return res
			}
			args = append(args, in.flags()...)
			res := toolResult(s.run(ctx, in.Site, call{args: args, params: []string{strconv.Itoa(in.ID)}, dryRun: in.DryRun}))
			return withNextStep(res, codeConfirmationRequired,
				"This take costs money. Show the estimate in details to the person. If they agree, call sitechorus_resolve_conflict again with confirm: true and confirm_estimate set to details.estimate_id.")
		})

	addTool(srv, toolInfo{name: "sitechorus_estimate_job", title: "Estimate a translation run", kind: write,
		enums: map[string][]string{
			"status":          {"missing", "outdated", "draft"},
			"creation_status": {"draft", "publish"},
		},
		description: "Words, parts and cost of translating a selection with a source; it starts nothing and costs nothing, but the site keeps the estimate for an hour. Show the estimate to the person, then pass its id to sitechorus_create_job as confirm_estimate."},
		func(ctx context.Context, in estimateJobArgs) *sdk.CallToolResult {
			c := in.call()
			c.dryRun = true
			return toolResult(s.run(ctx, in.Site, c))
		})

	addTool(srv, toolInfo{name: "sitechorus_create_job", title: "Start a translation run", kind: write,
		enums: map[string][]string{
			"status":          {"missing", "outdated", "draft"},
			"creation_status": {"draft", "publish"},
		},
		description: "Start a translation run; with a paid source it spends money and needs confirm_estimate, the id of an estimate from sitechorus_estimate_job that the person approved. It never makes an estimate itself. " +
			"Pass the same selection, editions and source as the estimate. Follow the run with sitechorus_get_job."},
		func(ctx context.Context, in createJobArgs) *sdk.CallToolResult {
			c := in.call()
			c.dryRun = in.DryRun
			if in.ConfirmEstimate != "" {
				c.args = append(c.args, "--confirm-estimate="+in.ConfirmEstimate)
				if !in.DryRun {
					c.args = append(c.args, "--yes")
				}
			} else {
				paid, res := s.sourceIsPaid(ctx, in.Site, in.Source)
				if res != nil {
					return res
				}
				if paid {
					return refusal(codeConfirmationRequired,
						fmt.Sprintf("%s costs money, so sitechorus_create_job needs confirm_estimate. Nothing was started.", in.Source),
						"Call sitechorus_estimate_job with the same arguments and show the estimate to the person. If they agree, call sitechorus_create_job again with confirm_estimate set to the estimate's id.")
				}
			}
			c.args = append(c.args, in.flags()...)
			res := toolResult(s.run(ctx, in.Site, c))
			return withNextStep(res, codeConfirmationRequired,
				"Show the estimate in details to the person. If they agree, call sitechorus_create_job again with confirm_estimate set to details.estimate_id.")
		})

	addTool(srv, toolInfo{name: "sitechorus_get_job", title: "One translation run", kind: read,
		description: "Progress and per-item results of a run."},
		func(ctx context.Context, in jobArgs) *sdk.CallToolResult {
			return toolResult(s.run(ctx, in.Site, call{args: []string{"jobs", "show"}, params: []string{in.ID}}))
		})

	addTool(srv, toolInfo{name: "sitechorus_cancel_job", title: "Stop a translation run", kind: write,
		description: "Stop a run; finished items stay. Pass dry_run to preview."},
		func(ctx context.Context, in jobCancelArgs) *sdk.CallToolResult {
			args := append([]string{"jobs", "cancel"}, in.flags()...)
			return toolResult(s.run(ctx, in.Site, call{args: args, params: []string{in.ID}, dryRun: in.DryRun}))
		})

	addTool(srv, toolInfo{name: "sitechorus_list_sources", title: "Translation sources", kind: read,
		description: "Which translation sources are ready, whether they cost money, and their use and caps."},
		func(ctx context.Context, in noArgs) *sdk.CallToolResult {
			return toolResult(s.run(ctx, in.Site, call{args: []string{"sources", "list"}}))
		})

	addTool(srv, toolInfo{name: "sitechorus_link_translations", title: "Link translations", kind: write,
		enums:       map[string][]string{"kind": {"post", "term"}},
		description: "Link existing posts or terms as versions of each other. The first member is the original. Pass dry_run to preview."},
		func(ctx context.Context, in linkArgs) *sdk.CallToolResult {
			params := []string{in.Kind}
			for _, m := range in.Members {
				p := strconv.Itoa(m.ID)
				if m.Edition != "" {
					p += ":" + m.Edition
				}
				params = append(params, p)
			}
			args := append([]string{"translations", "link"}, in.flags()...)
			return toolResult(s.run(ctx, in.Site, call{args: args, params: params, dryRun: in.DryRun}))
		})

	addTool(srv, toolInfo{name: "sitechorus_list_strings", title: "Theme and plugin texts", kind: read,
		enums:       map[string][]string{"status": {"untranslated", "translated", "all"}},
		description: "Theme and plugin texts per language, with their translations."},
		func(ctx context.Context, in stringsListArgs) *sdk.CallToolResult {
			args := []string{"strings", "list"}
			args = appendFlag(args, "edition", in.Edition)
			args = appendFlag(args, "status", in.Status)
			args = appendFlag(args, "domain", in.Domain)
			args = appendFlag(args, "search", in.Search)
			args = appendFlag(args, "context", in.Context)
			args = appendInt(args, "limit", in.Limit)
			args = appendFlag(args, "cursor", in.Cursor)
			return toolResult(s.run(ctx, in.Site, call{args: args}))
		})

	addTool(srv, toolInfo{name: "sitechorus_set_string", title: "Translate a theme or plugin text", kind: write,
		description: "Store the translation of one theme or plugin text in a language: text, or for a text whose forms is above 1, plural with one text per form. Pass dry_run to preview."},
		func(ctx context.Context, in stringSetArgs) *sdk.CallToolResult {
			args := appendFlag([]string{"strings", "set", "--edition=" + in.Edition}, "text", in.Text)
			for _, form := range in.Plural {
				args = append(args, "--plural="+form)
			}
			return toolResult(s.run(ctx, in.Site, call{args: append(args, in.flags()...), params: []string{in.ID}, dryRun: in.DryRun}))
		})

	addTool(srv, toolInfo{name: "sitechorus_place_switcher", title: "Place the language switcher", kind: write,
		enums:       map[string][]string{"location": {"header", "menu"}},
		description: "Add the language switcher to the header or a menu. Pass dry_run to preview."},
		func(ctx context.Context, in switcherArgs) *sdk.CallToolResult {
			args := append(appendFlag([]string{"switcher", "place"}, "menu", in.Menu), in.flags()...)
			return toolResult(s.run(ctx, in.Site, call{args: args, params: []string{in.Location}, dryRun: in.DryRun}))
		})
}

// sourceIsPaid reads the source with `sources show`, so a paid source is
// refused before any estimate is made.
func (s *server) sourceIsPaid(ctx context.Context, site, source string) (bool, *sdk.CallToolResult) {
	r := s.run(ctx, site, call{args: []string{"sources", "show"}, params: []string{source}})
	if r.Exit != 0 {
		return false, toolResult(r)
	}
	var v struct {
		Paid *bool `json:"paid"`
	}
	if err := json.Unmarshal(r.Stdout, &v); err != nil || v.Paid == nil {
		// Without a clear answer the source counts as paid.
		return true, nil
	}
	return *v.Paid, nil
}
