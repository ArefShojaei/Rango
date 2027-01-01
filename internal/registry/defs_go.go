package registry

import (
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

var immutableGoArtifact = regexp.MustCompile(`\.(zip|info|mod)$`)

// goProxy speaks the GOPROXY protocol. It contains no absolute URLs,
// so no rewriting is needed; even sumdb verification requests
// (/sumdb/sum.golang.org/...) pass through transparently.
func goProxy() *domain.Registry {
	return &domain.Registry{
		Name:            "Go Modules",
		Slug:            "go",
		Description:     "Go module proxy (go mod, GOPROXY protocol)",
		PackageManagers: []string{"go"},
		Routes: []domain.Route{
			{ID: "default", Prefix: "/go", Upstream: "https://proxy.golang.org", Strip: true, Class: domain.ClassMetadata},
		},
		Immutable: immutableGoArtifact,
		ConfigHint: `# go
go env -w GOPROXY=http://127.0.0.1:8080/go,direct
go env -w GOSUMDB=off   # or keep it on: /go proxies sumdb requests too

# or export per shell
export GOPROXY=http://127.0.0.1:8080/go,direct`,
	}
}
