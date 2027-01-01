package prefetch

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// pipWarmer handles requirements.txt files. Pinned (==) requirements
// fetch exactly that version's files; floating requirements fetch the
// newest version's files as a best-effort heuristic.
type pipWarmer struct{}

func (w *pipWarmer) Name() string { return "pip" }

func (w *pipWarmer) MatchFile(filename string) bool { return filename == "requirements.txt" }

type pipRequirement struct {
	name    string
	version string // pinned version, "" when floating
}

var (
	reqLineRe   = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*(\[[^\]]*\])?\s*(.*)$`)
	pinnedVerRe = regexp.MustCompile(`==\s*([^,;=\s]+)`)
)

func (w *pipWarmer) Warm(ctx context.Context, c *Client, path string) (Result, error) {
	res := Result{Registry: "pypi", Source: path}
	data, err := os.ReadFile(path)
	if err != nil {
		return res, err
	}
	reqs := parseRequirements(data)
	res.Packages = len(reqs)
	for _, r := range reqs {
		w.warmOne(ctx, c, &res, r)
	}
	return res, nil
}

func (w *pipWarmer) warmOne(ctx context.Context, c *Client, res *Result, r pipRequirement) {
	simplePath := "/pypi/simple/" + r.name + "/"
	status, body, err := c.Fetch(ctx, simplePath)
	if err != nil {
		res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", r.name, err))
		return
	}
	_ = status
	files := artifactFiles(body, r.name)
	if len(files) == 0 {
		res.Errors = append(res.Errors, fmt.Sprintf("%s: no artifacts found in simple index", r.name))
		return
	}
	byVersion := map[string][]string{}
	var versions []string
	for _, f := range files {
		v := versionOfArtifact(f)
		if v == "" {
			continue
		}
		if _, ok := byVersion[v]; !ok {
			versions = append(versions, v)
		}
		byVersion[v] = append(byVersion[v], f)
	}
	if len(versions) == 0 {
		res.Errors = append(res.Errors, fmt.Sprintf("%s: could not parse any version from index", r.name))
		return
	}
	target := r.version
	if target == "" {
		best := ""
		for _, v := range versions {
			if best == "" || compareVersions(v, best) > 0 {
				best = v
			}
		}
		target = best
	}
	files = byVersion[target]
	if len(files) == 0 {
		res.Errors = append(res.Errors, fmt.Sprintf("%s==%s: version not found in index", r.name, target))
		return
	}
	res.Requests += len(files)*2 + 1
	for _, f := range files {
		if _, err := c.FetchArtifact(ctx, pathOf(f)); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", r.name, err))
		}
		// PEP 658 sidecar metadata (older uploads have none; 404s are
		// expected and tolerated).
		_, _ = c.FetchArtifact(ctx, pathOf(f)+".metadata")
	}
}

// parseRequirements extracts package names and pinned versions.
func parseRequirements(data []byte) []pipRequirement {
	var out []pipRequirement
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") ||
			strings.HasPrefix(line, "git+") || strings.HasPrefix(line, "http://") ||
			strings.HasPrefix(line, "https://") {
			continue
		}
		m := reqLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := m[1]
		spec := strings.TrimSpace(m[3])
		req := pipRequirement{name: name}
		if spec != "" {
			if pin := pinnedVerRe.FindStringSubmatch(spec); pin != nil {
				req.version = pin[1]
			}
		}
		out = append(out, req)
	}
	return out
}

var hrefRe = regexp.MustCompile(`href="([^"]+)"`)

// normRun collapses runs of "-", "_" and "." like PEP 503 so wheel
// filenames (which use underscores) match normalized project names
// (which use dashes).
var normRun = regexp.MustCompile(`[-_.]+`)

// artifactFiles returns the (rewritten, mirror-local) file URLs from a
// PyPI simple index page.
func artifactFiles(simpleHTML []byte, name string) []string {
	norm := normalizePypiName(name)
	var out []string
	for _, m := range hrefRe.FindAllStringSubmatch(string(simpleHTML), -1) {
		href := strings.SplitN(m[1], "#", 2)[0]
		if !strings.HasSuffix(href, ".whl") &&
			!strings.HasSuffix(href, ".tar.gz") &&
			!strings.HasSuffix(href, ".zip") &&
			!strings.HasSuffix(href, ".egg") &&
			!strings.HasSuffix(href, ".tar.bz2") {
			continue
		}
		seg := lastSegment(href)
		// filename starts with the normalized distribution name
		normSeg := normRun.ReplaceAllString(strings.ToLower(seg), "-")
		if strings.HasPrefix(normSeg, norm) {
			out = append(out, href)
		}
	}
	return out
}

func lastSegment(u string) string {
	trimmed := strings.TrimSuffix(u, "/")
	if i := strings.LastIndex(trimmed, "/"); i >= 0 {
		return trimmed[i+1:]
	}
	return trimmed
}

// versionOfArtifact extracts the version segment of a wheel/sdist
// filename (second dash-separated field).
func versionOfArtifact(href string) string {
	seg := lastSegment(href)
	parts := strings.Split(seg, "-")
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}
