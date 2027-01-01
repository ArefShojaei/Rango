package registry

import (
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

// distPattern matches GitHub zipball dist URLs embedded in Packagist
// metadata. Those archives live on api.github.com, so they are
// re-linked to Rango's asset endpoint and mirrored on demand.
var distPattern = regexp.MustCompile(`https://api\.github\.com/repos/[^/]+/[^/]+/zipball/[0-9a-f]{40}`)

// packagist mirrors Composer metadata. Package metadata embeds dist
// URLs on foreign hosts (api.github.com zipballs) which are rewritten
// to the /packagist/asset endpoint and fetched through Rango.
func packagist() *domain.Registry {
	return &domain.Registry{
		Name:            "Packagist",
		Slug:            "packagist",
		Description:     "Packagist (Composer)",
		PackageManagers: []string{"composer"},
		Routes: []domain.Route{
			{ID: "asset", Prefix: "/packagist/asset", Asset: true, Class: domain.ClassImmutable},
			{ID: "default", Prefix: "/packagist", Upstream: "https://repo.packagist.org", Strip: true, Class: domain.ClassMetadata},
		},
		RegexRewrites: []domain.RegexRewriteRule{
			{Pattern: distPattern, ToPrefix: "/packagist/asset"},
		},
		Rewrites: []domain.RewriteRule{
			{From: "https://repo.packagist.org", ToPrefix: "/packagist"},
		},
		AssetHosts: []string{
			"api.github.com",
			"codeload.github.com",
			"github.com",
			"gitlab.com",
		},
		ConfigHint: `# Composer — replace packagist.org globally
composer config -g repositories.packagist composer http://127.0.0.1:8080/packagist

# Composer — per project (composer.json)
{
  "repositories": [
    { "type": "composer", "url": "http://127.0.0.1:8080/packagist" }
  ]
}

# Fully offline install with an existing composer.lock
COMPOSER_DISABLE_NETWORK=1 composer install   # Composer 2.4+`,
	}
}
