package registry

import (
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

var immutableNupkg = regexp.MustCompile(`\.(nupkg|snupkg|zip)$`)

// nuget mirrors the NuGet v3 protocol. The service index and
// registration blobs embed absolute api.nuget.org URLs which are
// rewritten to the local mirror; search traffic goes to the azuresearch
// endpoints of nuget.org.
func nuget() *domain.Registry {
	return &domain.Registry{
		Name:            "NuGet",
		Slug:            "nuget",
		Description:     "NuGet Gallery (dotnet, Visual Studio, Paket)",
		PackageManagers: []string{"dotnet", "nuget", "paket"},
		Routes: []domain.Route{
			// NuGet clients request {source}/index.json; upstream the
			// service index lives at /v3/index.json.
			{ID: "index", Prefix: "/nuget/index.json", Upstream: "https://api.nuget.org/v3/index.json", Strip: true, Class: domain.ClassMetadata},
			{ID: "search", Prefix: "/nuget/query", Upstream: "https://azuresearch-usnc.nuget.org", Strip: true, Class: domain.ClassMetadata},
			{ID: "autocomplete", Prefix: "/nuget/autocomplete", Upstream: "https://azuresearch-usnc.nuget.org", Strip: true, Class: domain.ClassMetadata},
			{ID: "default", Prefix: "/nuget", Upstream: "https://api.nuget.org", Strip: true, Class: domain.ClassMetadata},
		},
		Rewrites: []domain.RewriteRule{
			{From: "https://azuresearch-usnc.nuget.org", ToPrefix: "/nuget"},
			{From: "https://azuresearch-ussc.nuget.org", ToPrefix: "/nuget"},
			{From: "https://api.nuget.org", ToPrefix: "/nuget"},
		},
		Immutable: immutableNupkg,
		ConfigHint: `# .NET — nuget.config (project, solution or %APPDATA%\NuGet\NuGet.Config)
<?xml version="1.0" encoding="utf-8"?>
<configuration>
  <packageSources>
    <clear />
    <add key="rango" value="http://127.0.0.1:8080/nuget/index.json" />
  </packageSources>
</configuration>

# dotnet CLI (creates/updates nuget.config)
dotnet nuget add source http://127.0.0.1:8080/nuget/index.json -n rango`,
	}
}
