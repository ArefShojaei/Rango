package prefetch

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// gemsWarmer handles Gemfile.lock files. Bundler's compact index needs
// /versions plus /info/<name> for every gem, and every .gem archive is
// downloaded from /gems/<name>-<version>.gem.
type gemsWarmer struct{}

func (w *gemsWarmer) Name() string { return "rubygems" }

func (w *gemsWarmer) MatchFile(filename string) bool { return filename == "Gemfile.lock" }

func (w *gemsWarmer) Warm(ctx context.Context, c *Client, path string) (Result, error) {
	res := Result{Registry: "gems", Source: path}
	data, err := os.ReadFile(path)
	if err != nil {
		return res, err
	}
	gems := parseGemfileLock(data)
	res.Packages = len(gems)

	// The compact index root (one large file, cached once).
	res.Requests++
	if _, err := c.FetchArtifact(ctx, "/gems/versions"); err != nil {
		res.Errors = append(res.Errors, "versions index: "+err.Error())
	}

	type job struct{ url string }
	var jobs []job
	for _, g := range gems {
		jobs = append(jobs, job{"/gems/info/" + g[0]})
		jobs = append(jobs, job{fmt.Sprintf("/gems/gems/%s-%s.gem", g[0], g[1])})
	}
	res.Requests += len(jobs)
	runParallel(ctx, 4, jobs, func(ctx context.Context, j job) error {
		if _, err := c.FetchArtifact(ctx, j.url); err != nil {
			res.Errors = append(res.Errors, err.Error())
		}
		return nil
	}, nil)
	return res, nil
}

var gemSpecRe = regexp.MustCompile(`^    ([A-Za-z0-9_.:-]+) \(([^)]+)\)\s*$`)

// parseGemfileLock extracts (name, version) pairs from the GEM
// section (four-space-indented spec lines cover direct and transitive
// dependencies alike).
func parseGemfileLock(data []byte) [][2]string {
	seen := map[string]bool{}
	var out [][2]string
	inGemSection := false
	for _, line := range strings.Split(string(data), "\n") {
		if len(line) > 0 && line[0] != ' ' {
			inGemSection = strings.TrimSpace(line) == "GEM"
			continue
		}
		if !inGemSection {
			continue
		}
		if m := gemSpecRe.FindStringSubmatch(line); m != nil {
			key := m[1] + "@" + m[2]
			if !seen[key] {
				seen[key] = true
				out = append(out, [2]string{m[1], m[2]})
			}
		}
	}
	return out
}
