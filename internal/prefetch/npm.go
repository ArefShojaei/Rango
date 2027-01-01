package prefetch

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

// ---- shared path helpers for the npm registry ----

// npmPackumentPath builds the packument URL path for a package name,
// percent-encoding the slash of scoped names the way npm does.
func npmPackumentPath(name string) string {
	if strings.HasPrefix(name, "@") {
		return "/npm/" + strings.Replace(name, "/", "%2F", 1)
	}
	return "/npm/" + name
}

// npmTarballPath builds the standard tarball path for name@version.
func npmTarballPath(name, version string) string {
	base := name[strings.LastIndex(name, "/")+1:] // bare name, even when scoped
	return fmt.Sprintf("/npm/%s/-/%s-%s.tgz", name, base, version)
}

// npmWarmer handles package-lock.json, npm-shrinkwrap.json and yarn v1
// lockfiles.
type npmWarmer struct{}

func (w *npmWarmer) Name() string { return "npm" }

func (w *npmWarmer) MatchFile(filename string) bool {
	return filename == "package-lock.json" ||
		filename == "npm-shrinkwrap.json" ||
		filename == "yarn.lock"
}

func (w *npmWarmer) Warm(ctx context.Context, c *Client, path string) (Result, error) {
	res := Result{Registry: "npm", Source: path}
	data, err := os.ReadFile(path)
	if err != nil {
		return res, err
	}
	var pkgs [][2]string
	if strings.HasSuffix(path, ".lock") && !strings.Contains(path, "package") {
		pkgs, err = parseYarnV1Lock(data)
	} else {
		pkgs, err = parsePackageLock(data)
	}
	if err != nil {
		return res, err
	}
	res.Packages = len(pkgs)
	w.warmPackages(ctx, c, &res, pkgs)
	return res, nil
}

func (w *npmWarmer) warmPackages(ctx context.Context, c *Client, res *Result, pkgs [][2]string) {
	seenPackument := map[string]bool{}
	type req struct{ url string }
	var requests []req
	for _, p := range pkgs {
		name, version := p[0], p[1]
		if !seenPackument[name] {
			seenPackument[name] = true
			requests = append(requests, req{npmPackumentPath(name)})
		}
		if version != "" {
			requests = append(requests, req{npmTarballPath(name, version)})
		}
	}
	sort.Slice(requests, func(i, j int) bool { return requests[i].url < requests[j].url })
	res.Requests = len(requests)
	runParallel(ctx, 6, requests, func(ctx context.Context, r req) error {
		if _, err := c.FetchArtifact(ctx, r.url); err != nil {
			res.Errors = append(res.Errors, err.Error())
		}
		return nil
	}, nil)
}

// parsePackageLock extracts (name, version) pairs from npm lockfiles
// (lockfileVersion 1, 2 and 3).
func parsePackageLock(data []byte) ([][2]string, error) {
	var lock struct {
		LockfileVersion int `json:"lockfileVersion"`
		Packages        map[string]struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"packages"`
		Dependencies map[string]struct {
			Version string `json:"version"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, fmt.Errorf("parse package-lock.json: %w", err)
	}
	seen := map[string]bool{}
	var out [][2]string
	if len(lock.Packages) > 0 {
		// v2/v3: keys are "node_modules/<name>" paths (nested allowed).
		for key, pkg := range lock.Packages {
			if key == "" {
				continue
			}
			idx := strings.LastIndex(key, "node_modules/")
			name := key[idx+len("node_modules/"):]
			if idx < 0 {
				if pkg.Name != "" {
					name = pkg.Name
				} else {
					continue
				}
			}
			if pkg.Version == "" {
				continue
			}
			pair := [2]string{name, pkg.Version}
			k := name + "@" + pkg.Version
			if !seen[k] {
				seen[k] = true
				out = append(out, pair)
			}
		}
		sortPairs(out)
		return out, nil
	}
	for name, dep := range lock.Dependencies {
		if dep.Version == "" {
			continue
		}
		k := name + "@" + dep.Version
		if !seen[k] {
			seen[k] = true
			out = append(out, [2]string{name, dep.Version})
		}
	}
	sortPairs(out)
	return out, nil
}

// sortPairs makes parser output deterministic (Go map iteration order
// is randomized, and tests/warming order should not be).
func sortPairs(pairs [][2]string) {
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i][0] != pairs[j][0] {
			return pairs[i][0] < pairs[j][0]
		}
		return pairs[i][1] < pairs[j][1]
	})
}

var (
	yarnHeaderRe  = regexp.MustCompile(`^"?([^":]+)"?:`)
	yarnVersionRe = regexp.MustCompile(`^\s+version\s+"([^"]+)"`)
)

// parseYarnV1Lock extracts (name, version) pairs from a Yarn v1 lock.
func parseYarnV1Lock(data []byte) ([][2]string, error) {
	seen := map[string]bool{}
	var out [][2]string
	lines := strings.Split(string(data), "\n")
	var name string
	for _, line := range lines {
		if line == "" {
			name = ""
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "#") {
			if m := yarnHeaderRe.FindStringSubmatch(line); m != nil {
				// Headers can hold several comma-separated specs
				// ("a@^1, a@^2:"); the name precedes the last
				// "@range" of the last spec.
				specs := strings.Split(m[1], ",")
				spec := strings.TrimSpace(specs[len(specs)-1])
				spec = strings.Trim(spec, `"`)
				if i := strings.LastIndex(spec, "@"); i > 0 {
					name = strings.TrimSpace(spec[:i])
				} else {
					name = spec
				}
			}
			continue
		}
		if name != "" {
			if m := yarnVersionRe.FindStringSubmatch(line); m != nil {
				k := name + "@" + m[1]
				if !seen[k] {
					seen[k] = true
					out = append(out, [2]string{name, m[1]})
				}
				name = ""
			}
		}
	}
	if len(out) == 0 && strings.Contains(string(data), "__metadata") {
		return nil, fmt.Errorf("yarn berry lockfiles are not supported yet; generate a package-lock.json or use yarn v1 format")
	}
	return out, nil
}
