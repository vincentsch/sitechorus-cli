package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// linkMember is one member of POST /groups. Edition, when set, assigns the
// object to that edition first.
type linkMember struct {
	Kind    string `json:"kind"`
	ID      int    `json:"id"`
	Edition string `json:"edition,omitempty"`
}

type objectRef struct {
	Kind string `json:"kind"`
	ID   int    `json:"id"`
}

func (o objectRef) String() string { return fmt.Sprintf("%s %d", o.Kind, o.ID) }

// linkResult is the plugin's report for POST /groups.
type linkResult struct {
	DryRun   bool `json:"dry_run"`
	Changed  bool `json:"changed"`
	NewGroup bool `json:"new_group"`
	Members  []struct {
		objectRef
		Edition string  `json:"edition"`
		Role    *string `json:"role"`
	} `json:"members"`
	Assignments []struct {
		objectRef
		Title *string `json:"title"`
		From  string  `json:"from"`
		To    string  `json:"to"`
		// NewSlug is the slug a site part gets in its new language when its
		// own is taken there; "" when it keeps it.
		NewSlug string `json:"new_slug"`
	} `json:"assignments"`
	// Summary says what the link did, naming its members by title, on
	// plugins that send it on the real call.
	Summary []string `json:"summary"`
}

// unlinkResult is the plugin's report for DELETE /groups/.../members/....
type unlinkResult struct {
	DryRun    bool      `json:"dry_run"`
	Object    objectRef `json:"object"`
	Group     string    `json:"group"`
	Dissolved bool      `json:"dissolved"`
	Updates   []struct {
		objectRef
		Role *string `json:"role"`
	} `json:"updates"`
}

func translationsCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "translations",
		Short: "Link existing posts and terms as translations",
		Long: "Posts (or terms) that are translations of each other form a translation group, with at most one member per edition. " +
			"Link existing content into a group, or take one member out of its group again.",
		Examples: []string{"sitechorus translations link post 12 34:de", "sitechorus translations unlink post 34"},
		Related:  []string{"sitechorus content show", "sitechorus content list"},
	}
	cmd.AddCommand(
		withIdempotencyKey(translationsAddCommand(d)),
		withIdempotencyKey(translationsLinkCommand(d)),
		withIdempotencyKey(translationsUnlinkCommand(d)),
	)
	return cmd
}

// parseMembers reads "<id>" or "<id>:<edition>" for each member.
func parseMembers(kind string, args []string) ([]linkMember, error) {
	members := make([]linkMember, 0, len(args))
	for _, arg := range args {
		rawID, edition, hasEdition := strings.Cut(arg, ":")
		id, err := strconv.Atoi(rawID)
		if err != nil || id < 1 || (hasEdition && edition == "") {
			return nil, usageError(fmt.Sprintf("%q is not a member. Give a %s ID, optionally followed by :<edition>, such as 34 or 34:de.", arg, kind))
		}
		if hasEdition {
			if err := checkEditionID(edition); err != nil {
				return nil, err
			}
		}
		members = append(members, linkMember{Kind: kind, ID: id, Edition: edition})
	}
	return members, nil
}

func linkArgs(args []string) (string, []linkMember, error) {
	if len(args) < 3 {
		return "", nil, usageError("Name the kind and at least two members, such as `sitechorus translations link post 12 34:de`.")
	}
	if !contentKinds[args[0]] {
		return "", nil, usageError(fmt.Sprintf("%q is not a kind of content. Use post or term.", args[0]))
	}
	members, err := parseMembers(args[0], args[1:])
	return args[0], members, err
}

func translationsLinkCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "link <post|term> <member> <member>...",
		Short: "Link posts or terms as translations of each other",
		Long: "Link existing posts (or terms) as translations of each other. A member is an ID, optionally followed by :<edition> to move it to that edition first, as in `34:de`.\n\n" +
			"If one of them already has translations, the others join that group; two groups are never merged. A group has at most one member per edition, and all members have the same post type or taxonomy.",
		Examples: []string{
			"sitechorus translations link post 12 34:de",
			"sitechorus translations link term 5 9:de --dry-run",
			"sitechorus translations link post 12 34:de 56:fr --json",
		},
		Related:      []string{"sitechorus translations unlink", "sitechorus content show"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, _, err := linkArgs(args)
			return err
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			kind, members, _ := linkArgs(args)
			body, _ := json.Marshal(map[string]any{"members": members})
			req := wpapi.Request{Method: http.MethodPost, Route: "/groups", Body: body}
			return sendWrite(f, cmd, d, req, func(w io.Writer, r linkResult) { renderLink(w, kind, r) }, writeNewSlugs)
		},
	}
}

// writeNewSlugs names the slugs that site parts get in the language they
// move to, which the site's summary does not say.
func writeNewSlugs(w io.Writer, r linkResult) {
	for _, a := range r.Assignments {
		if a.NewSlug == "" {
			continue
		}
		name := a.String()
		if a.Title != nil {
			name = fmt.Sprintf("%q", *a.Title)
		}
		fmt.Fprintf(w, "New slug of %s in %s: %s\n", name, a.To, a.NewSlug)
	}
}

func renderLink(w io.Writer, kind string, r linkResult) {
	if !r.DryRun && writeSaid(w, r.Summary) {
		return
	}
	var listed []string
	original := ""
	for _, m := range r.Members {
		if m.Role != nil && *m.Role == "original" {
			listed = append(listed, fmt.Sprintf("%d (%s, original)", m.ID, m.Edition))
			original = m.String()
		} else {
			listed = append(listed, fmt.Sprintf("%d (%s)", m.ID, m.Edition))
		}
	}
	members := strings.Join(listed, ", ")
	count := plural(len(r.Members), kind)
	switch {
	case !r.Changed:
		fmt.Fprintf(w, "Already linked: %s.\n", members)
	case r.NewGroup && r.DryRun:
		fmt.Fprintf(w, "Would link %s: %s.\n", count, members)
	case r.NewGroup:
		fmt.Fprintf(w, "Linked %s: %s.\n", count, members)
	case r.DryRun:
		fmt.Fprintf(w, "Would join the translations of %s: %s.\n", original, members)
	default:
		fmt.Fprintf(w, "Joined the translations of %s: %s.\n", original, members)
	}
	for _, a := range r.Assignments {
		if r.DryRun {
			fmt.Fprintf(w, "Would move %s from %s to %s first.\n", a.objectRef, a.From, a.To)
		} else {
			fmt.Fprintf(w, "Moved %s from %s to %s.\n", a.objectRef, a.From, a.To)
		}
	}
}

func translationsUnlinkCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "unlink <post|term> <id>",
		Short: "Take a post or term out of its translations",
		Long: "Take a post or term out of its translation group. It keeps its edition and content. When the original leaves, the member in the main edition, or else the oldest, becomes the original; a group left with one member is removed.\n\n" +
			"sitechorus first asks the site what would happen, shows that, and asks before it unlinks. Without a terminal, with --json or with --no-prompt it needs --confirm. --dry-run only shows what would happen.",
		Examples: []string{
			"sitechorus translations unlink post 34 --dry-run",
			"sitechorus translations unlink post 34",
			"sitechorus translations unlink term 9 --confirm --json",
		},
		Related:      []string{"sitechorus translations link", "sitechorus content show"},
		OutputModes:  machineModes,
		Destructive:  true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(2)(cmd, args); err != nil {
				return err
			}
			_, _, err := objectArgs(args, false)
			return err
		},
		Configure: func(cmd *cobra.Command) { addConfirmFlag(cmd, "Unlink without asking") },
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			kind, id, _ := objectArgs(args, false)
			retry := fmt.Sprintf("sitechorus translations unlink %s %d", kind, id)
			if err := requireConfirmation(f, cmd, "Unlinking", retry); err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			resp, err := client.Do(cmd.Context(), wpapi.Request{Method: http.MethodGet, Route: contentRoute(kind, id)})
			if err != nil {
				return err
			}
			var current struct {
				Group *string `json:"group"`
			}
			if err := json.Unmarshal(resp.Body, &current); err != nil {
				return &wpapi.Error{Message: "The site's answer about this content has an unexpected shape.", Exit: rungrad.ExitAPI, Code: wpapi.CodeInvalidResponse}
			}
			if current.Group == nil || *current.Group == "" {
				return &wpapi.Error{
					Message: fmt.Sprintf("This %s is not linked to any translations.", kind),
					Exit:    rungrad.ExitUsage,
					Code:    wpapi.CodeNotLinked,
					Details: map[string]any{"kind": kind, "id": id},
				}
			}
			call := destructiveCall[unlinkResult]{
				req:    wpapi.Request{Method: http.MethodDelete, Route: fmt.Sprintf("/groups/%s/members/%s/%d", *current.Group, kind, id)},
				action: "unlink",
				target: func(unlinkResult) string { return fmt.Sprintf("%s %d from its translations", kind, id) },
			}
			return runDestructive(f, cmd, client, call, renderUnlink)
		},
	}
}

func renderUnlink(w io.Writer, r unlinkResult) {
	if r.DryRun {
		fmt.Fprintf(w, "Would unlink %s from its translations.\n", r.Object)
	} else {
		fmt.Fprintf(w, "Unlinked %s from its translations.\n", r.Object)
	}
	if r.Dissolved {
		if r.DryRun {
			fmt.Fprintln(w, "No translations would be left, so the group would be removed.")
		} else {
			fmt.Fprintln(w, "No translations were left, so the group was removed.")
		}
		return
	}
	for _, u := range r.Updates {
		if u.Role == nil || *u.Role != "original" {
			continue
		}
		if r.DryRun {
			fmt.Fprintf(w, "%s would become the original.\n", capitalize(u.objectRef.String()))
		} else {
			fmt.Fprintf(w, "%s is now the original.\n", capitalize(u.objectRef.String()))
		}
	}
}

// copyResult is the plugin's report for POST /content/post/{id}/translations.
type copyResult struct {
	DryRun   bool   `json:"dry_run"`
	PostID   *int   `json:"post_id"`
	SourceID int    `json:"source_id"`
	Edition  string `json:"edition"`
	Status   string `json:"status"`
	Post     *struct {
		Title string `json:"title"`
		Links struct {
			View string `json:"view"`
		} `json:"links"`
	} `json:"post"`
}

// postIDArg reads the ID of the original a command works on.
func postIDArg(args []string) (int, error) {
	if len(args) != 1 {
		return 0, usageError("Name the page by the ID of its original, such as 41.")
	}
	id, err := strconv.Atoi(args[0])
	if err != nil || id < 1 {
		return 0, usageError(fmt.Sprintf("%q is not a post ID. IDs are whole numbers from 1.", args[0]))
	}
	return id, nil
}

// requiredEdition reads --edition and checks its form.
func requiredEdition(cmd *cobra.Command) (string, error) {
	edition, _ := cmd.Flags().GetString("edition")
	if edition == "" {
		return "", usageError("Name the language with --edition, such as --edition de.")
	}
	return edition, checkEditionID(edition)
}

func translationsAddCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "add <id> --edition <edition> [--source <source>] [--role adaptation]",
		Short: "Copy or translate a post into another language",
		Long: "Copy a post into another edition as its translation. The copy is a draft unless you add --publish, and it is linked to the original.\n\n" +
			"Translate the copy afterwards with `sitechorus segments get` and `sitechorus segments apply`, or edit it in WordPress. " +
			"With --dry-run the site reports what would happen and changes nothing.\n\n" +
			"--role adaptation makes an adapted version instead: a draft with the text the language's readers have now, such as the German text for German (Austria), for a person to change where the language differs. " +
			"No run or automatic update writes an adapted version; changes of the page it was made from still show on What changed (`sitechorus diff`). " +
			"An adapted version is never translated by a source, so --role adaptation does not go with --source. `sitechorus set-role` changes the role later.\n\n" +
			"Where the language's version is a translation in the trash, the copy takes its place and the site's sentence says that the old version was unlinked; it stays in the trash (unlinked_id in --json). " +
			"An adapted version in the trash keeps its place until the person restores it or deletes it permanently.\n\n" +
			"With --source the site translates the post with that source instead, as a run of one page; without --draft or --publish the site's default applies. " + moneyHelp,
		Examples: []string{
			"sitechorus translations add 21 --edition de",
			"sitechorus translations add 21 --edition de --publish --dry-run",
			"sitechorus translations add 21 --edition de --json",
			"sitechorus translations add 21 --edition fr --source wordpress-ai --dry-run",
			"sitechorus translations add 41 --edition de-at --role adaptation --dry-run",
		},
		Related:      []string{"sitechorus segments get", "sitechorus content show", "sitechorus translate"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := postIDArg(args); err != nil {
				return err
			}
			if _, err := requiredEdition(cmd); err != nil {
				return err
			}
			role, _ := cmd.Flags().GetString("role")
			src, _ := cmd.Flags().GetString("source")
			switch {
			case cmd.Flags().Changed("role") && role != "translation" && role != "adaptation":
				return usageError("--role must be translation or adaptation.")
			case role == "adaptation" && src != "":
				return usageError("An adapted version is never translated by a source, so --role adaptation does not go with --source. Leave out --source to make the adapted version as a copy.")
			}
			if src == "" {
				return refuseRunFlags(cmd, "--source")
			}
			_, err := readRunFlags(cmd, false)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language to copy into (required)")
			cmd.Flags().String("source", "", "Translate with this source instead of copying, such as wordpress-ai")
			cmd.Flags().String("role", "", "adaptation makes an adapted version, which no run updates; translation is the default")
			cmd.Flags().Bool("draft", false, "Keep the copy as a draft (the default for copies)")
			cmd.Flags().Bool("publish", false, "Publish the copy at once")
			cmd.MarkFlagsMutuallyExclusive("draft", "publish")
			addRunFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := postIDArg(args)
			edition, _ := requiredEdition(cmd)
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			route := fmt.Sprintf("/content/post/%d/translations", id)
			if src, _ := cmd.Flags().GetString("source"); src != "" {
				body := map[string]any{"edition": edition, "method": "translate", "source": src}
				if status := creationStatus(cmd); status != "" {
					body["status"] = status
				}
				return startRun(f, cmd, d, client, runRequest{
					route: route, body: body, verb: "Translate",
					repeat: repeatCommand(cmd, args, "edition", "source", "draft", "publish"),
				})
			}
			status := "draft"
			if publish, _ := cmd.Flags().GetBool("publish"); publish {
				status = "publish"
			}
			key, err := idempotencyKey(cmd)
			if err != nil {
				return err
			}
			copyBody := map[string]any{"edition": edition, "method": "copy", "status": status}
			if role, _ := cmd.Flags().GetString("role"); role == "adaptation" {
				// A plugin without adapted versions would make a plain
				// translation, so the role needs the feature first.
				if err := checkFeature(cmd.Context(), client, featureRoles); err != nil {
					return err
				}
				copyBody["role"] = role
			}
			body, _ := json.Marshal(copyBody)
			req := wpapi.Request{Method: http.MethodPost, Route: route, Body: body, DryRun: f.DryRun(), IdempotencyKey: key}
			resp, err := featureDo(cmd.Context(), client, featureCopy, req)
			if err != nil {
				return err
			}
			human := humanOf(resp.Body, renderCopy)
			if summary := summaryOf(resp.Body); len(summary) > 0 && !req.DryRun {
				// The site says what the copy did, such as that it unlinked
				// a version in the trash or made an adapted version.
				human = func(w io.Writer) { writeSaid(w, summary) }
			}
			return writeAnswerNext(f, client, resp, req.DryRun, human)
		},
	}
}

func renderCopy(w io.Writer, r copyResult) {
	as := "a draft"
	if r.Status == "publish" {
		as = "a published post"
	}
	if r.DryRun || r.PostID == nil {
		fmt.Fprintf(w, "Would copy post %d into %s as %s.\n", r.SourceID, r.Edition, as)
		return
	}
	line := fmt.Sprintf("Copied post %d into %s as %s: post %d", r.SourceID, r.Edition, as, *r.PostID)
	if r.Post != nil {
		line += fmt.Sprintf(" %q", titleOf(r.Post.Title))
		if r.Post.Links.View != "" {
			line += " at " + r.Post.Links.View
		}
	}
	fmt.Fprintln(w, line+".")
}
