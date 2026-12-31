package fakesite

import (
	"fmt"
	"testing"
)

// partsFor fetches the parts of an original for a language and sends them
// back with a text each, as an agent does, and returns the answer.
func partsFor(t *testing.T, site string, id int, edition string) (int, map[string]any) {
	t.Helper()
	got := get(t, site, fmt.Sprintf("/content/post/%d/segments?edition=%s", id, edition))
	parts, _ := got["segments"].([]any)
	if len(parts) == 0 {
		t.Fatalf("no parts of post %d for %s: %v", id, edition, got)
	}
	first := parts[0].(map[string]any)
	body := fmt.Sprintf(`{"segments":[{"key":%q,"hash":%q,"text":"Neu"}],"batch_id":%q,"source_fingerprint":%q}`,
		first["key"], first["hash"], got["batch_id"], got["source_fingerprint"])
	return send(t, site, "PUT", fmt.Sprintf("/content/post/%d/translations/%s/segments", id, edition), body)
}

// An adapted version in the trash keeps its language: parts sent for it
// are refused and nothing is written. A translation in the trash does not
// count: the parts make a new translation, and the post in the trash
// leaves the group.
func TestPartsAndVersionsInTheTrash(t *testing.T) {
	srv := Start(t, Options{})
	if status, v := send(t, srv.URL, "POST", "/content/post/13/role", `{"role":"adaptation"}`); status != 200 {
		t.Fatalf("role: %d %v", status, v)
	}
	srv.Site.TrashPost(13)
	status, v := partsFor(t, srv.URL, 12, "de")
	details, _ := v["data"].(map[string]any)["details"].(map[string]any)
	next, _ := v["data"].(map[string]any)["next_step"].(map[string]any)
	if status != 409 || v["code"] != "sitechorus_adapted_version_in_trash" || details["post"] != 13.0 || details["edition"] != "de" ||
		v["message"] != "The adapted version in German is in the trash, so nothing was changed. Restore it to change it, or delete it permanently to translate the page into that language." ||
		next["text"] != "Ask the person: restoring the adapted version brings it back as it was, and deleting it permanently makes the language free to translate into." {
		t.Fatalf("an adapted version in the trash: %d %v", status, v)
	}

	srv.Site.TrashPost(16)
	status, v = partsFor(t, srv.URL, 15, "de")
	if status != 200 || v["created"] != true {
		t.Fatalf("a translation in the trash: %d %v", status, v)
	}
	trashed := get(t, srv.URL, "/content/post/16")
	if trashed["group"] != nil || trashed["role"] != nil {
		t.Fatalf("the post in the trash stayed in the group: %v", trashed)
	}
	translations, _ := get(t, srv.URL, "/content/post/15")["translations"].(map[string]any)
	if de, _ := translations["de"].(map[string]any); de["id"] == 16.0 || de["id"] == nil {
		t.Fatalf("German version of post 15: %v", de)
	}
}
