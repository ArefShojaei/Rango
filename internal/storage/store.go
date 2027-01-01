// Package storage implements the on-disk response cache. Bodies are
// stored under "<root>/<registry>/<path>" and their metadata (content
// type, ETag, caching time) in a "<body>.rango.json" sidecar file.
package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// sidecarSuffix is appended to body files to build sidecar paths.
const sidecarSuffix = ".rango.json"

// Entry is the sidecar metadata of a cached response.
type Entry struct {
	ContentType  string    `json:"content_type"`
	ETag         string    `json:"etag,omitempty"`
	LastModified string    `json:"last_modified,omitempty"`
	CachedAt     time.Time `json:"cached_at"`
}

// Stats summarizes the cache of one registry.
type Stats struct {
	Files int64
	Bytes int64
}

// Store is a filesystem-backed cache.
type Store struct {
	root string
}

// New creates (if needed) and returns a Store rooted at dir.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "tmp"), 0o755); err != nil {
		return nil, err
	}
	return &Store{root: dir}, nil
}

// Root returns the cache root directory.
func (s *Store) Root() string { return s.root }

// Cache namespaces. Metadata and artifacts live in separate subtrees
// because registries like npm address both through overlapping paths
// (packument "/npm/lodash" vs tarball "/npm/lodash/-/lodash-1.0.0.tgz").
const (
	NamespaceMeta = "meta"
	NamespaceData = "data"
)

// Key builds a safe, human-readable relative cache key for a URL path.
// Query strings are folded into a short hash so that distinct queries
// never collide.
func (s *Store) Key(namespace, registry, escapedPath, rawQuery string) string {
	clean := path.Clean("/" + escapedPath)
	clean = strings.TrimPrefix(clean, "/")
	if strings.Contains(clean, "..") || strings.Contains(clean, "\x00") {
		sum := sha256.Sum256([]byte(escapedPath))
		clean = "encoded/" + hex.EncodeToString(sum[:16])
	}
	key := path.Join(namespace, registry, clean)
	if rawQuery != "" {
		sum := sha256.Sum256([]byte(rawQuery))
		key += "@" + hex.EncodeToString(sum[:6])
	}
	return key
}

// Path returns the absolute file path of a cache key.
func (s *Store) Path(key string) string {
	return filepath.Join(s.root, filepath.FromSlash(key))
}

func (s *Store) sidecarPath(key string) string {
	return s.Path(key) + sidecarSuffix
}

// Get opens a cached body and returns its entry. The caller owns the
// returned file and must close it. ok is false when nothing is cached.
func (s *Store) Get(key string) (*os.File, Entry, bool) {
	f, err := os.Open(s.Path(key))
	if err != nil {
		return nil, Entry{}, false
	}
	data, err := os.ReadFile(s.sidecarPath(key))
	entry := Entry{}
	if err == nil {
		_ = json.Unmarshal(data, &entry)
	}
	if entry.CachedAt.IsZero() {
		if st, serr := f.Stat(); serr == nil {
			entry.CachedAt = st.ModTime()
		} else {
			entry.CachedAt = time.Now()
		}
	}
	if entry.ContentType == "" {
		entry.ContentType = "application/octet-stream"
	}
	return f, entry, true
}

// Put streams r into the cache under key and writes the sidecar.
// The write is atomic: data is buffered in <root>/tmp and renamed.
func (s *Store) Put(key string, entry Entry, r io.Reader) (int64, error) {
	final := s.Path(key)
	if err := os.MkdirAll(filepath.Dir(final), 0o755); err != nil {
		return 0, err
	}

	tmp, err := os.CreateTemp(filepath.Join(s.root, "tmp"), "put-*")
	if err != nil {
		return 0, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename

	n, err := io.Copy(tmp, r)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return n, err
	}
	if err := os.Rename(tmpName, final); err != nil {
		return n, err
	}

	if entry.CachedAt.IsZero() {
		entry.CachedAt = time.Now()
	}
	side, err := json.Marshal(entry)
	if err != nil {
		return n, err
	}
	stmp, err := os.CreateTemp(filepath.Join(s.root, "tmp"), "meta-*")
	if err != nil {
		return n, err
	}
	stmpName := stmp.Name()
	defer os.Remove(stmpName)
	if _, err := stmp.Write(side); err != nil {
		_ = stmp.Close()
		return n, err
	}
	if err := stmp.Close(); err != nil {
		return n, err
	}
	return n, os.Rename(stmpName, s.sidecarPath(key))
}

// Age returns how long ago the entry was cached.
func (s *Store) Age(entry Entry) time.Duration {
	if entry.CachedAt.IsZero() {
		return 0
	}
	return time.Since(entry.CachedAt)
}

// Stats walks the cache and reports per-registry statistics (across
// the meta/data namespaces), ignoring sidecar files.
func (s *Store) Stats() (map[string]Stats, error) {
	out := map[string]Stats{}
	namespaces, err := os.ReadDir(s.root)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, ns := range namespaces {
		if !ns.IsDir() || ns.Name() == "tmp" {
			continue
		}
		regs, err := os.ReadDir(filepath.Join(s.root, ns.Name()))
		if err != nil {
			return nil, err
		}
		for _, reg := range regs {
			if !reg.IsDir() {
				continue
			}
			st, ok := out[reg.Name()]
			if !ok {
				st = Stats{}
			}
			base := filepath.Join(s.root, ns.Name(), reg.Name())
			err := filepath.WalkDir(base, func(_ string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() || strings.HasSuffix(d.Name(), sidecarSuffix) {
					return nil
				}
				info, err := d.Info()
				if err != nil {
					return err
				}
				st.Files++
				st.Bytes += info.Size()
				return nil
			})
			if err != nil {
				return nil, err
			}
			out[reg.Name()] = st
		}
	}
	return out, nil
}

// Clean removes the cache of one registry ("all" removes everything).
func (s *Store) Clean(registry string) error {
	if registry == "" || registry == "all" {
		entries, err := os.ReadDir(s.root)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		for _, e := range entries {
			if e.Name() == "tmp" {
				continue
			}
			if err := os.RemoveAll(filepath.Join(s.root, e.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if strings.Contains(registry, "..") {
		return os.ErrInvalid
	}
	clean := path.Clean("/" + registry)
	if clean == "/" {
		return os.ErrInvalid
	}
	slug := strings.TrimPrefix(clean, "/")
	for _, ns := range []string{NamespaceMeta, NamespaceData} {
		if err := os.RemoveAll(s.Path(path.Join(ns, slug))); err != nil {
			return err
		}
	}
	return nil
}

// ServeFile writes a cached file to w, handling HEAD and conditional
// GET (If-None-Match) requests.
func (s *Store) ServeFile(w http.ResponseWriter, r *http.Request, f *os.File, entry Entry, cacheState string) error {
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if entry.ContentType != "" {
		w.Header().Set("Content-Type", entry.ContentType)
	}
	if entry.ETag != "" {
		w.Header().Set("ETag", entry.ETag)
	}
	if entry.LastModified != "" {
		w.Header().Set("Last-Modified", entry.LastModified)
	}
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.Header().Set("X-Rango-Cache", cacheState)

	if entry.ETag != "" && r.Header.Get("If-None-Match") == entry.ETag {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return nil
	}
	w.WriteHeader(http.StatusOK)
	_, err = io.Copy(w, f)
	return err
}
