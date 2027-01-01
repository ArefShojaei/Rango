package registry

import (
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

var immutableTGZ = regexp.MustCompile(`\.tgz$`)

// npm serves npm, yarn and pnpm clients. Packuments carry absolute
// tarball URLs pointing at registry.npmjs.org, which are rewritten to
// the local mirror.
func npm() *domain.Registry {
	return &domain.Registry{
		Name:            "npm",
		Slug:            "npm",
		Description:     "npm registry (npm, yarn, pnpm)",
		PackageManagers: []string{"npm", "yarn", "pnpm"},
		Routes: []domain.Route{
			{ID: "default", Prefix: "/npm", Upstream: "https://registry.npmjs.org", Strip: true, Class: domain.ClassMetadata},
		},
		Rewrites: []domain.RewriteRule{
			{From: "https://registry.npmjs.org", ToPrefix: "/npm"},
		},
		Immutable: immutableTGZ,
		ConfigHint: `# npm
npm config set registry http://127.0.0.1:8080/npm/

# yarn (classic)
yarn config set registry http://127.0.0.1:8080/npm/

# yarn (berry)
yarn config set npmRegistryServer http://127.0.0.1:8080/npm/

# pnpm (add to .npmrc or pnpm-workspace.yaml)
pnpm config set registry http://127.0.0.1:8080/npm/`,
	}
}
