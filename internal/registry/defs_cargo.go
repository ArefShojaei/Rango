package registry

import (
	"fmt"
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

var immutableCrate = regexp.MustCompile(`\.crate$`)

// cargo implements the sparse index protocol of crates.io. The index
// itself is a plain path tree; config.json is generated locally so its
// "dl" endpoint points back at Rango.
func cargo() *domain.Registry {
	return &domain.Registry{
		Name:            "crates.io",
		Slug:            "cargo",
		Description:     "Rust crates (Cargo sparse index)",
		PackageManagers: []string{"cargo"},
		Routes: []domain.Route{
			{
				ID:     "config",
				Prefix: "/cargo/config.json",
				Class:  domain.ClassMetadata,
				Generated: func(publicBase string) (string, []byte) {
					body := []byte(fmt.Sprintf(`{"dl":%q,"api":"https://crates.io"}`, publicBase+"/cargo/dl"))
					return "application/json", body
				},
			},
			{ID: "dl", Prefix: "/cargo/dl", Upstream: "https://static.crates.io/crates", Strip: true, Class: domain.ClassImmutable},
			{ID: "default", Prefix: "/cargo", Upstream: "https://index.crates.io", Strip: true, Class: domain.ClassMetadata},
		},
		Immutable: immutableCrate,
		ConfigHint: `# Cargo — add to .cargo/config.toml (project) or ~/.cargo/config.toml (global)
[source.crates-io]
replace-with = "rango"

[source.rango]
registry = "sparse+http://127.0.0.1:8080/cargo/"`,
	}
}
