package registry

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/ArefShojaei/Rango/internal/config"
)

func TestCatalogSanity(t *testing.T) {
	seenPrefix := map[string]string{}
	for _, reg := range catalog() {
		if reg.Slug == "" || reg.Name == "" {
			t.Fatalf("registry missing slug/name: %+v", reg)
		}
		if reg.ConfigHint == "" {
			t.Fatalf("%s missing ConfigHint", reg.Slug)
		}
		for _, rt := range reg.Routes {
			if rt.Generated == nil && !rt.Asset && rt.Upstream == "" {
				t.Fatalf("%s route %q has no upstream", reg.Slug, rt.ID)
			}
			if rt.Prefix == "" || !strings.HasPrefix(rt.Prefix, "/") {
				t.Fatalf("%s route %q bad prefix", reg.Slug, rt.ID)
			}
			if other, dup := seenPrefix[rt.Prefix]; dup {
				t.Fatalf("duplicate prefix %s between %s and %s", rt.Prefix, other, reg.Slug)
			}
			seenPrefix[rt.Prefix] = reg.Slug
		}
	}
}

func TestEnabledAndOverrides(t *testing.T) {
	off := false
	overrides := map[string]*config.RegistryConfig{
		"npm":  {Enabled: &off},
		"pypi": {Upstreams: map[string]string{"simple": "https://mirror.example/simple"}},
	}
	regs := Build(overrides, slog.New(slog.NewTextHandler(&discard{}, nil)))
	for _, reg := range regs {
		if reg.Slug == "npm" {
			t.Fatal("npm should be disabled")
		}
		if reg.Slug == "pypi" {
			rt, ok := reg.FindRoute("simple")
			if !ok || rt.Upstream != "https://mirror.example/simple" {
				t.Fatalf("override not applied: %+v", rt)
			}
		}
	}
}

func TestFindAndSlugs(t *testing.T) {
	if _, ok := Find("npm"); !ok {
		t.Fatal("npm not found")
	}
	if _, ok := Find("nope"); ok {
		t.Fatal("nope should not exist")
	}
	if err := ValidateSlug("pypi"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSlug("nope"); err == nil {
		t.Fatal("expected error")
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
