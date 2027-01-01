package prefetch

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// composerWarmer handles composer.lock. For every locked package it
// warms the p2 metadata blob plus the dist archive (GitHub zipball
// mirrored through Rango's asset endpoint).
type composerWarmer struct{}

func (w *composerWarmer) Name() string { return "composer" }

func (w *composerWarmer) MatchFile(filename string) bool { return filename == "composer.lock" }

func (w *composerWarmer) Warm(ctx context.Context, c *Client, path string) (Result, error) {
	res := Result{Registry: "packagist", Source: path}
	data, err := os.ReadFile(path)
	if err != nil {
		return res, err
	}
	var lock struct {
		Packages    []composerLockPkg `json:"packages"`
		PackagesDev []composerLockPkg `json:"packages-dev"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return res, fmt.Errorf("parse composer.lock: %w", err)
	}
	pkgs := append(lock.Packages, lock.PackagesDev...)
	res.Packages = len(pkgs)

	// Root metadata (Composer's entry point).
	res.Requests++
	if _, _, err := c.Fetch(ctx, "/packagist/packages.json"); err != nil {
		res.Errors = append(res.Errors, "packages.json: "+err.Error())
	}

	type job struct{ url, label string }
	var jobs []job
	for _, p := range pkgs {
		jobs = append(jobs, job{"/packagist/p2/" + strings.ToLower(p.Name) + ".json", p.Name})
		if u := p.Dist.URL; u != "" && githubZipball(u) {
			enc := base64.RawURLEncoding.EncodeToString([]byte(u))
			jobs = append(jobs, job{"/packagist/asset/" + enc, p.Name + " dist"})
		} else if u != "" {
			res.Errors = append(res.Errors,
				fmt.Sprintf("%s: dist on unsupported host %q will not be mirrored", p.Name, hostOf(u)))
		}
	}
	res.Requests += len(jobs)
	runParallel(ctx, 4, jobs, func(ctx context.Context, j job) error {
		if _, err := c.FetchArtifact(ctx, j.url); err != nil {
			res.Errors = append(res.Errors, j.label+": "+err.Error())
		}
		return nil
	}, nil)
	return res, nil
}

type composerLockPkg struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Dist    struct {
		URL       string `json:"url"`
		Reference string `json:"reference"`
		Shasum    string `json:"shasum"`
	} `json:"dist"`
}

func githubZipball(u string) bool {
	return strings.HasPrefix(u, "https://api.github.com/repos/")
}

func hostOf(u string) string {
	s := strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	if i := strings.IndexByte(s, '/'); i >= 0 {
		return s[:i]
	}
	return s
}
