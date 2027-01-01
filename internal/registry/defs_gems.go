package registry

import (
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

var immutableGem = regexp.MustCompile(`\.gem$`)

// gems mirrors rubygems.org. Bundler's mirror mechanism maps requests
// path-for-path, so a single passthrough route serves the compact
// index (/versions, /info/*), the dependencies API and the .gem files.
func gems() *domain.Registry {
	return &domain.Registry{
		Name:            "RubyGems",
		Slug:            "gems",
		Description:     "RubyGems (gem, Bundler)",
		PackageManagers: []string{"gem", "bundler"},
		Routes: []domain.Route{
			{ID: "default", Prefix: "/gems", Upstream: "https://rubygems.org", Strip: true, Class: domain.ClassMetadata},
		},
		Immutable: immutableGem,
		ConfigHint: `# Bundler — replace rubygems.org with the mirror
bundle config mirror.https://rubygems.org http://127.0.0.1:8080/gems

# gem install
gem install <name> --source http://127.0.0.1:8080/gems

# Gemfile
source "http://127.0.0.1:8080/gems"`,
	}
}
