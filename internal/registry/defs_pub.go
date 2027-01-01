package registry

import (
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

var immutablePubArtifact = regexp.MustCompile(`\.(tar\.gz|tgz)$`)

// pub mirrors pub.dev. The package JSON embeds absolute archive URLs
// (https://pub.dev/api/archives/...) which are rewritten to the local
// mirror.
func pub() *domain.Registry {
	return &domain.Registry{
		Name:            "Pub",
		Slug:            "pub",
		Description:     "Dart/Flutter packages (pub.dev)",
		PackageManagers: []string{"pub", "flutter"},
		Routes: []domain.Route{
			{ID: "default", Prefix: "/pub", Upstream: "https://pub.dev", Strip: true, Class: domain.ClassMetadata},
		},
		Rewrites: []domain.RewriteRule{
			{From: "https://pub.dev", ToPrefix: "/pub"},
		},
		Immutable: immutablePubArtifact,
		ConfigHint: `# pub / flutter — add to ~/.bashrc, ~/.zshrc or shell env
export PUB_HOSTED_URL=http://127.0.0.1:8080/pub

# then verify
dart pub get`,
	}
}
