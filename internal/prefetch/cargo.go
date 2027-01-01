package prefetch

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// cargoWarmer handles Cargo.lock files: the sparse index entry plus
// the .crate archive for every registry dependency.
type cargoWarmer struct{}

func (w *cargoWarmer) Name() string { return "cargo" }

func (w *cargoWarmer) MatchFile(filename string) bool { return filename == "Cargo.lock" }

func (w *cargoWarmer) Warm(ctx context.Context, c *Client, path string) (Result, error) {
	res := Result{Registry: "cargo", Source: path}
	data, err := os.ReadFile(path)
	if err != nil {
		return res, err
	}
	crates := parseCargoLock(data)
	res.Packages = len(crates)
	type job struct{ url string }
	var jobs []job
	for _, c0 := range crates {
		jobs = append(jobs, job{"/cargo/" + crateIndexPath(c0[0])})
		jobs = append(jobs, job{fmt.Sprintf("/cargo/dl/%s/%s-%s.crate", c0[0], c0[0], c0[1])})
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

var (
	cargoNameRe    = regexp.MustCompile(`^name\s*=\s*"([^"]+)"`)
	cargoVersionRe = regexp.MustCompile(`^version\s*=\s*"([^"]+)"`)
	cargoSourceRe  = regexp.MustCompile(`^source\s*=\s*"([^"]+)"`)
)

// parseCargoLock extracts (name, version) pairs of registry deps.
func parseCargoLock(data []byte) [][2]string {
	var out [][2]string
	seen := map[string]bool{}
	var name, version, source string
	flush := func() {
		if name != "" && version != "" && strings.Contains(source, "crates.io") {
			key := name + "@" + version
			if !seen[key] {
				seen[key] = true
				out = append(out, [2]string{name, version})
			}
		}
		name, version, source = "", "", ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "[[package]]":
			flush()
		case cargoNameRe.MatchString(trimmed):
			if name != "" {
				flush()
			}
			name = cargoNameRe.FindStringSubmatch(trimmed)[1]
		case cargoVersionRe.MatchString(trimmed) && name != "":
			version = cargoVersionRe.FindStringSubmatch(trimmed)[1]
		case cargoSourceRe.MatchString(trimmed) && name != "":
			source = cargoSourceRe.FindStringSubmatch(trimmed)[1]
		}
	}
	flush()
	return out
}
