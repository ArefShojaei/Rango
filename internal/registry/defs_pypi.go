package registry

import (
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

var immutablePythonArtifact = regexp.MustCompile(`\.(whl|tar\.gz|tar\.bz2|zip|egg|metadata)$`)

// pypi serves pip (and any PEP 503 client such as uv or pipenv) via
// the simple index. The simple pages reference files.pythonhosted.org,
// which is mirrored under /pypi/packages.
func pypi() *domain.Registry {
	return &domain.Registry{
		Name:            "PyPI",
		Slug:            "pypi",
		Description:     "Python Package Index (pip, uv, pipenv)",
		PackageManagers: []string{"pip", "uv", "pipenv"},
		Routes: []domain.Route{
			{ID: "simple", Prefix: "/pypi/simple", Upstream: "https://pypi.org/simple", Strip: true, Class: domain.ClassMetadata},
			{ID: "files", Prefix: "/pypi/packages", Upstream: "https://files.pythonhosted.org/packages", Strip: true, Class: domain.ClassImmutable},
			{ID: "default", Prefix: "/pypi", Upstream: "https://pypi.org", Strip: true, Class: domain.ClassMetadata},
		},
		Rewrites: []domain.RewriteRule{
			{From: "https://files.pythonhosted.org/packages", ToPrefix: "/pypi/packages"},
			{From: "https://pypi.org/simple", ToPrefix: "/pypi/simple"},
		},
		Immutable: immutablePythonArtifact,
		ConfigHint: `# pip — permanent (pip.conf / pip.ini)
#   Linux/macOS: ~/.config/pip/pip.conf   Windows: %APPDATA%\pip\pip.ini
[global]
index-url = http://127.0.0.1:8080/pypi/simple/
trusted-host = 127.0.0.1

# pip — one-shot
pip install --index-url http://127.0.0.1:8080/pypi/simple/ <package>

# uv
UV_INDEX_URL=http://127.0.0.1:8080/pypi/simple/

# pipenv (Pipfile)
[[source]]
url = "http://127.0.0.1:8080/pypi/simple"
verify_ssl = false
name = "rango"`,
	}
}
