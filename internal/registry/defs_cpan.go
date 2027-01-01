package registry

import (
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

var immutableCpanArtifact = regexp.MustCompile(`\.(tar\.gz|tar\.bz2|tar\.xz|tgz|zip)$`)

// cpan mirrors a CPAN repository (the 02packages index plus author
// distributions), which is all cpan/cpanm need from a mirror URL.
func cpan() *domain.Registry {
	return &domain.Registry{
		Name:            "CPAN",
		Slug:            "cpan",
		Description:     "Comprehensive Perl Archive Network (cpan, cpanm)",
		PackageManagers: []string{"cpan", "cpanm"},
		Routes: []domain.Route{
			{ID: "default", Prefix: "/cpan", Upstream: "https://www.cpan.org", Strip: true, Class: domain.ClassMetadata},
		},
		Immutable: immutableCpanArtifact,
		ConfigHint: `# cpanm
cpanm --mirror http://127.0.0.1:8080/cpan --mirror-only <Module>

# cpan (interactive shell)
o conf urllist http://127.0.0.1:8080/cpan/
o conf commit`,
	}
}
