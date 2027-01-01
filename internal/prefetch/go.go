package prefetch

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// goWarmer handles go.sum files. Every module@version needs three
// artifacts from the GOPROXY protocol: .info, .mod and .zip.
type goWarmer struct{}

func (w *goWarmer) Name() string { return "go" }

func (w *goWarmer) MatchFile(filename string) bool { return filename == "go.sum" }

func (w *goWarmer) Warm(ctx context.Context, c *Client, path string) (Result, error) {
	res := Result{Registry: "go", Source: path}
	data, err := os.ReadFile(path)
	if err != nil {
		return res, err
	}
	mods := parseGoSum(data)
	res.Packages = len(mods)
	type job struct {
		url      string
		optional bool
	}
	var jobs []job
	for _, mv := range mods {
		base := fmt.Sprintf("/go/%s/@v/%s.", escapeModule(mv[0]), mv[1])
		jobs = append(jobs, job{url: base + "info"}, job{url: base + "mod"}, job{url: base + "zip"})
		// @v/list and @latest help tooling resolve without the
		// network; proxies may legitimately 404 on them.
		jobs = append(jobs, job{url: fmt.Sprintf("/go/%s/@v/list", escapeModule(mv[0])), optional: true})
		jobs = append(jobs, job{url: fmt.Sprintf("/go/%s/@latest", escapeModule(mv[0])), optional: true})
	}
	res.Requests = len(jobs)
	runParallel(ctx, 4, jobs, func(ctx context.Context, j job) error {
		if _, err := c.FetchArtifact(ctx, j.url); err != nil {
			if !j.optional {
				res.Errors = append(res.Errors, err.Error())
			}
		}
		return nil
	}, nil)
	return res, nil
}

// parseGoSum extracts unique (module, version) pairs from a go.sum.
func parseGoSum(data []byte) [][2]string {
	seen := map[string]bool{}
	var out [][2]string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		mod, ver := fields[0], fields[1]
		if strings.HasSuffix(ver, "/go.mod") {
			continue
		}
		key := mod + " " + ver
		if !seen[key] {
			seen[key] = true
			out = append(out, [2]string{mod, ver})
		}
	}
	return out
}
