package sites

import (
	"testing"

	"github.com/vincentsch/rungrad/config"
)

func TestNameFor(t *testing.T) {
	for in, want := range map[string]string{
		"https://example.com":             "example-com",
		"https://Example.COM/blog":        "example-com",
		"https://example.com:443":         "example-com",
		"http://example.com:80":           "example-com",
		"http://127.0.0.1:8123":           "127-0-0-1-8123",
		"https://shop.example.co.uk:8443": "shop-example-co-uk-8443",
		"http://[::1]:8080":               "1-8080",
	} {
		if got := NameFor(in); got != want {
			t.Errorf("NameFor(%q) = %q, want %q", in, got, want)
		}
		if err := CheckName(NameFor(in)); err != nil {
			t.Errorf("NameFor(%q) is not a valid name: %v", in, err)
		}
	}
	for _, bad := range []string{"", "-x", "a b", "a/b"} {
		if CheckName(bad) == nil {
			t.Errorf("CheckName(%q) accepted it", bad)
		}
	}
}

func TestPutGetRenameDelete(t *testing.T) {
	cfg := config.Config{}
	Put(&cfg, Site{Name: "a", URL: "https://a.example", RESTRoot: "https://a.example/wp-json/sitechorus/v1", AuthHeader: "x-sitechorus"})
	Put(&cfg, Site{Name: "b", URL: "https://b.example", AuthHeader: "authorization"})
	cfg.CurrentProfile = "a"
	got, ok := Get(cfg, "a")
	if !ok || got.RESTRoot != "https://a.example/wp-json/sitechorus/v1" || got.AuthHeader != "x-sitechorus" {
		t.Fatalf("get %+v", got)
	}
	if cfg.Profiles["a"].Services["rest_root"] == "" || cfg.Profiles["a"].Defaults["auth_header"] != "x-sitechorus" {
		t.Fatalf("profile %+v", cfg.Profiles["a"])
	}
	if s, ok := FindByURL(cfg, "https://b.example/"); !ok || s.Name != "b" {
		t.Fatalf("find %+v", s)
	}
	if err := Rename(&cfg, "a", "b"); err == nil {
		t.Fatal("rename onto a taken name")
	}
	if err := Rename(&cfg, "a", "c"); err != nil || cfg.CurrentProfile != "c" {
		t.Fatalf("rename: %v, current %q", err, cfg.CurrentProfile)
	}
	Delete(&cfg, "c")
	if _, ok := Get(cfg, "c"); ok || cfg.CurrentProfile != "" {
		t.Fatal("delete kept the site or the current name")
	}
	if !SameHost("https://a.example/x", "https://a.example:443/y") || SameHost("https://a.example", "https://b.example") || SameHost("http://a.example", "https://a.example") {
		t.Fatal("SameHost")
	}
}
