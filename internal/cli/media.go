package cli

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

func mediaCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "media",
		Short: "Give images versions in other languages",
		Long: "An image with words in it, such as a logo, a featured image with a headline or an infographic, can have an image version in a language other than the main one: " +
			"another image from the media library that the language's pages show wherever the image appears (featured images, images in content, galleries, the logo, the site icon and the images SEO plugins print), with the image's own texts in that language. " +
			"For other images their texts are enough.\n\n" +
			"One level only: a version has no versions of its own, an image with versions is nobody's version, an image stands in for at most one image per language, and the main language always shows the image itself. " +
			"Stored content, the texts, the admin, the editors, the REST API and WP-CLI see the image as it is.\n\n" +
			"The commands take image IDs, the attachment IDs of the media library. Apart from `sitechorus seo images`, which lists the images of a language's pages that lack an alt text or a version, no command lists images: ask the person for an ID you do not have.",
		Examples: []string{
			"sitechorus media versions 57",
			"sitechorus media set-version 57 --edition de --image 58 --dry-run",
			"sitechorus media remove-version 57 --edition de --dry-run",
		},
		Related: []string{"sitechorus seo images", "sitechorus translate"},
	}
	cmd.AddCommand(mediaVersionsCommand(d), mediaSetVersionCommand(d), mediaRemoveVersionCommand(d))
	return cmd
}

// imageIDArg reads the one image ID a media command takes.
func imageIDArg(args []string) (int, error) {
	if len(args) != 1 {
		return 0, usageError("Name one image by its ID, such as 57. `sitechorus seo images --edition <id>` lists images that lack an alt text or a version.")
	}
	id, err := strconv.Atoi(args[0])
	if err != nil || id < 1 {
		return 0, usageError(fmt.Sprintf("%q is not an image ID. IDs are whole numbers from 1.", args[0]))
	}
	return id, nil
}

// mediaVersions is GET /media/{id}/versions: the versions of an image in
// each language, and the languages where it stands in for another image.
type mediaVersions struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Versions []struct {
		Edition string `json:"edition"`
		Image   struct {
			ID    int    `json:"id"`
			Title string `json:"title"`
		} `json:"image"`
	} `json:"versions"`
	VersionOf []struct {
		Edition string `json:"edition"`
		Image   struct {
			ID    int    `json:"id"`
			Title string `json:"title"`
		} `json:"image"`
	} `json:"version_of"`
	Sentence string `json:"sentence"`
}

func mediaVersionsCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "versions <id>",
		Short: "Show an image's versions in other languages",
		Long: "Show which image each language's pages show instead of this one, and the languages where this image stands in for another image, with the site's sentence about what each language's pages show. " +
			"It only reads; nothing changes. --json prints the site's answer: {id, title, versions: [{edition, image: {id, title, url, edit_url}}], version_of: [{edition, image: {id, title}}], sentence}. " +
			"An ID that is no media file exits 5.",
		Examples:     []string{"sitechorus media versions 57", "sitechorus media versions 57 --json"},
		Related:      []string{"sitechorus media set-version", "sitechorus media remove-version"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, err := imageIDArg(args)
			return err
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := imageIDArg(args)
			req := wpapi.Request{Method: http.MethodGet, Route: fmt.Sprintf("/media/%d/versions", id)}
			return featureRead(f, cmd, d, featureMediaVersions, req, func(body []byte) func(io.Writer) {
				return humanOf(body, renderMediaVersions)
			})
		},
	}
}

// renderMediaVersions shows an image's versions for people.
func renderMediaVersions(w io.Writer, v mediaVersions) {
	fmt.Fprintf(w, "Image %d: %s\n", v.ID, v.Title)
	for _, version := range v.Versions {
		fmt.Fprintf(w, "  %s: shows image %d, %s\n", version.Edition, version.Image.ID, version.Image.Title)
	}
	for _, of := range v.VersionOf {
		fmt.Fprintf(w, "  %s: stands in for image %d, %s\n", of.Edition, of.Image.ID, of.Image.Title)
	}
	if v.Sentence != "" {
		fmt.Fprintln(w, v.Sentence)
	}
}

func mediaSetVersionCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "set-version <id> --edition <edition> --image <id>",
		Short: "Show another image in a language wherever this image appears",
		Long: "Set the image that a language's pages show wherever this image appears, with this image's texts in that language. " +
			"The image and its version are both images of the media library, named by their IDs; the language is not the main one.\n\n" +
			"--dry-run says what would happen. Both calls print the site's sentence; a version the image already has answers changed: false. " +
			"--json prints the site's answer: {action, dry_run, changed, versions, summary}.\n\n" +
			"The site refuses with sitechorus_invalid_media_version and a reason: not_image (the image or the version is not an image, or no image has the ID given with --image), " +
			"same_image (an image cannot be its own version), chained (a version has no versions of its own, and an image with versions is nobody's version) and taken (the version already stands in for another image in that language); " +
			"sitechorus_main_edition_media_versions for the main language, which always shows the image itself; and sitechorus_media_versions_full when the versions of all languages together would pass the site's limit of 32 KB, about 500 images. " +
			"These exit 1. An image ID or language that does not exist exits 5.",
		Examples: []string{
			"sitechorus media set-version 57 --edition de --image 58 --dry-run",
			"sitechorus media set-version 57 --edition de --image 58 --json",
		},
		Related:      []string{"sitechorus media versions", "sitechorus media remove-version", "sitechorus seo images"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := imageIDArg(args); err != nil {
				return err
			}
			if _, err := requiredEdition(cmd); err != nil {
				return err
			}
			if image, _ := cmd.Flags().GetInt("image"); image < 1 {
				return usageError("Name the version with --image, the ID of another image of the media library, such as --image 58.")
			}
			return nil
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language whose pages show the version (required)")
			cmd.Flags().Int("image", 0, "The ID of the image those pages show instead (required)")
			addIdempotencyFlag(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := imageIDArg(args)
			edition, _ := cmd.Flags().GetString("edition")
			image, _ := cmd.Flags().GetInt("image")
			req := wpapi.Request{Method: http.MethodPut, Route: fmt.Sprintf("/media/%d/versions/%s", id, edition), Body: mustJSON(map[string]any{"image": image})}
			return featureWrite(f, cmd, d, featureMediaVersions, req, saidOr("Set the image's version.", "The image already has this version."))
		},
	}
}

func mediaRemoveVersionCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "remove-version <id> --edition <edition>",
		Short: "Show the image itself again in a language",
		Long: "Remove the image version a language's pages show instead of this image, so they show the image itself again. " +
			"--dry-run says what would happen. Both calls print the site's sentence; an image without a version in the language answers changed: false. " +
			"--json prints the site's answer: {action, dry_run, changed, versions, summary}. " +
			"The main language is refused with sitechorus_main_edition_media_versions (exit 1); an image ID or language that does not exist exits 5.",
		Examples: []string{
			"sitechorus media remove-version 57 --edition de --dry-run",
			"sitechorus media remove-version 57 --edition de --json",
		},
		Related:      []string{"sitechorus media versions", "sitechorus media set-version"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := imageIDArg(args); err != nil {
				return err
			}
			_, err := requiredEdition(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language whose version is removed (required)")
			addIdempotencyFlag(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := imageIDArg(args)
			edition, _ := cmd.Flags().GetString("edition")
			req := wpapi.Request{Method: http.MethodDelete, Route: fmt.Sprintf("/media/%d/versions/%s", id, edition)}
			return featureWrite(f, cmd, d, featureMediaVersions, req, saidOr("Removed the image's version.", "Nothing to remove."))
		},
	}
}
