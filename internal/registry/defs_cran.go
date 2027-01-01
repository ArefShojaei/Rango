package registry

import (
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

var immutableCranArtifact = regexp.MustCompile(`\.(tar\.gz|tgz|zip)$`)

// cran mirrors CRAN as a plain file tree (PACKAGES indexes plus source
// and binary packages), which is exactly what R's install.packages
// expects from a repository URL.
func cran() *domain.Registry {
	return &domain.Registry{
		Name:            "CRAN",
		Slug:            "cran",
		Description:     "Comprehensive R Archive Network (R)",
		PackageManagers: []string{"R"},
		Routes: []domain.Route{
			{ID: "default", Prefix: "/cran", Upstream: "https://cloud.r-project.org", Strip: true, Class: domain.ClassMetadata},
		},
		Immutable: immutableCranArtifact,
		ConfigHint: `# R — session-wide
options(repos = c(CRAN = "http://127.0.0.1:8080/cran"))

# R — one shot
install.packages("ggplot2", repos = "http://127.0.0.1:8080/cran")

# R — startup default (~/.Rprofile)
options(repos = c(CRAN = "http://127.0.0.1:8080/cran"))`,
	}
}
