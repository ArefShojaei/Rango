package prefetch

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// nugetWarmer handles packages.lock.json (dotnet lock mode). It warms
// the registration blob plus the nupkg/nuspec of every package.
type nugetWarmer struct{}

func (w *nugetWarmer) Name() string { return "nuget" }

func (w *nugetWarmer) MatchFile(filename string) bool { return filename == "packages.lock.json" }

func (w *nugetWarmer) Warm(ctx context.Context, c *Client, path string) (Result, error) {
	res := Result{Registry: "nuget", Source: path}
	data, err := os.ReadFile(path)
	if err != nil {
		return res, err
	}
	var lock struct {
		Dependencies map[string]map[string]struct {
			Resolved string `json:"resolved"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return res, fmt.Errorf("parse packages.lock.json: %w", err)
	}
	seen := map[string]bool{}
	type pkg struct{ id, version string }
	var pkgs []pkg
	for _, framework := range lock.Dependencies {
		for id, entry := range framework {
			if entry.Resolved == "" {
				continue
			}
			key := strings.ToLower(id) + "@" + strings.ToLower(entry.Resolved)
			if !seen[key] {
				seen[key] = true
				pkgs = append(pkgs, pkg{id: id, version: entry.Resolved})
			}
		}
	}
	res.Packages = len(pkgs)

	type job struct{ url string }
	var jobs []job
	for _, p := range pkgs {
		idLower := strings.ToLower(p.id)
		verLower := strings.ToLower(p.version)
		jobs = append(jobs, job{"/nuget/v3/registration5-gz-semver2/" + idLower + "/index.json"})
		jobs = append(jobs, job{fmt.Sprintf("/nuget/v3-flatcontainer/%s/%s/%s.%s.nupkg", idLower, verLower, idLower, verLower)})
		jobs = append(jobs, job{fmt.Sprintf("/nuget/v3-flatcontainer/%s/%s/%s.nuspec", idLower, verLower, idLower)})
	}
	res.Requests = len(jobs)
	runParallel(ctx, 4, jobs, func(ctx context.Context, j job) error {
		if _, err := c.FetchArtifact(ctx, j.url); err != nil {
			res.Errors = append(res.Errors, err.Error())
		}
		return nil
	}, nil)
	return res, nil
}
