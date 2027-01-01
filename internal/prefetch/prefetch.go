// Package prefetch warms the mirror cache from dependency lockfiles.
// It works by spinning up an embedded mirror (loopback) and issuing
// the same requests the real package manager would issue — so the
// cache is populated through the exact same routing, rewriting and
// storage pipeline used at serving time.
package prefetch

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Client issues HTTP requests against a running mirror base URL.
type Client struct {
	Base    string
	HC      *http.Client
	Log     *slog.Logger
	MaxMeta int64

	mu       sync.Mutex
	requests int
	failures int
}

// NewClient builds a loopback client.
func NewClient(base string, log *slog.Logger) *Client {
	return &Client{
		Base:    strings.TrimSuffix(base, "/"),
		HC:      &http.Client{Timeout: 0},
		Log:     log,
		MaxMeta: 128 << 20,
	}
}

// Fetch retrieves a metadata document (bounded size) from the mirror.
func (c *Client) Fetch(ctx context.Context, path string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+path, nil)
	if err != nil {
		return 0, nil, err
	}
	resp, err := c.HC.Do(req)
	if err != nil {
		c.record(false)
		return 0, nil, err
	}
	defer resp.Body.Close()
	c.record(resp.StatusCode == http.StatusOK)
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil, fmt.Errorf("GET %s: status %d", path, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.MaxMeta))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

// FetchArtifact streams an artifact through the mirror (the mirror
// caches it; the bytes are discarded).
func (c *Client) FetchArtifact(ctx context.Context, path string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+path, nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.HC.Do(req)
	if err != nil {
		c.record(false)
		return 0, err
	}
	defer resp.Body.Close()
	c.record(resp.StatusCode == http.StatusOK)
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("GET %s: status %d", path, resp.StatusCode)
	}
	return io.Copy(io.Discard, resp.Body)
}

// Stats returns the number of requests issued and failures seen.
func (c *Client) Stats() (requests, failures int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.requests, c.failures
}

func (c *Client) record(ok bool) {
	c.mu.Lock()
	c.requests++
	if !ok {
		c.failures++
	}
	c.mu.Unlock()
}

// Result summarizes one warm run.
type Result struct {
	Registry string
	Source   string
	Packages int
	Requests int
	Errors   []string
}

// HasErrors reports whether any request failed.
func (r Result) HasErrors() bool { return len(r.Errors) > 0 }

// Warmer knows how to turn one kind of lockfile into mirror requests.
type Warmer interface {
	// Name is the warmer label used in logs and output.
	Name() string
	// MatchFile reports whether the warmer handles a file.
	MatchFile(filename string) bool
	// Warm fetches everything needed to install offline later.
	Warm(ctx context.Context, c *Client, path string) (Result, error)
}

// Warmers lists every built-in warmer, in detection order.
var Warmers = []Warmer{
	&npmWarmer{},
	&pipWarmer{},
	&goWarmer{},
	&cargoWarmer{},
	&gemsWarmer{},
	&composerWarmer{},
	&nugetWarmer{},
}

// Detect returns the warmer for a filename (nil when unknown).
func Detect(filename string) Warmer {
	base := filepath.Base(filename)
	for _, w := range Warmers {
		if w.MatchFile(base) {
			return w
		}
	}
	return nil
}

// LockfileNames are the file names recognized while scanning dirs.
var LockfileNames = []string{
	"package-lock.json",
	"npm-shrinkwrap.json",
	"yarn.lock",
	"requirements.txt",
	"go.sum",
	"Cargo.lock",
	"Gemfile.lock",
	"composer.lock",
	"packages.lock.json",
}

// Collect expands paths (files or directories) into lockfile lists.
func Collect(paths []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			out = append(out, p)
			continue
		}
		err = filepath.WalkDir(p, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				for _, name := range LockfileNames {
					if d.Name() == name && !seen[path] {
						seen[path] = true
						out = append(out, path)
					}
				}
				return nil
			}
			switch d.Name() {
			case "node_modules", "vendor", ".git", ".venv", "venv", "target", "build":
				return filepath.SkipDir
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// runParallel executes fn over items with a bounded worker pool and
// collects first-error-per-item diagnostics into result errors.
func runParallel[T any](ctx context.Context, workers int, items []T, fn func(ctx context.Context, item T) error, onErr func(item T, err error)) {
	if workers <= 0 {
		workers = 4
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, it := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func(item T) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := fn(ctx, item); err != nil {
				if onErr != nil {
					onErr(item, err)
				}
			}
		}(it)
	}
	wg.Wait()
}
