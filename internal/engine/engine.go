// Package engine is the heart of Rango: a caching pull-through proxy.
// It resolves incoming requests to a registry route, serves immutable
// artifacts from disk, refreshes TTL-bound metadata from upstreams and
// falls back to stale cache entries when upstreams are unreachable
// (which is exactly the offline scenario Rango is built for).
package engine

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/ArefShojaei/Rango/internal/domain"
	"github.com/ArefShojaei/Rango/internal/httpclient"
	"github.com/ArefShojaei/Rango/internal/storage"
	"github.com/ArefShojaei/Rango/internal/version"
)

// Options configures the Engine.
type Options struct {
	Registries       []*domain.Registry
	Store            *storage.Store
	Client           *httpclient.Client
	MetadataTTL      time.Duration
	MaxMetadataBytes int64
	Offline          bool
	PublicURL        string // fixed public base URL (optional)
	Logger           *slog.Logger
}

// Engine is the caching mirror HTTP handler.
type Engine struct {
	opts   Options
	routes []resolvedRoute
	sf     *singleflightGroup
	log    *slog.Logger
}

// resolvedRoute binds a route to its registry.
type resolvedRoute struct {
	registry *domain.Registry
	route    *domain.Route
}

// New builds an Engine from options. Routes are pre-flattened and
// sorted longest-prefix-first so matching is deterministic.
func New(opts Options) (*Engine, error) {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.MetadataTTL <= 0 {
		opts.MetadataTTL = 10 * time.Minute
	}
	if opts.MaxMetadataBytes <= 0 {
		opts.MaxMetadataBytes = 64 << 20
	}
	e := &Engine{opts: opts, sf: newSingleflightGroup(), log: opts.Logger}
	for i := range opts.Registries {
		reg := opts.Registries[i]
		for j := range reg.Routes {
			e.routes = append(e.routes, resolvedRoute{registry: reg, route: &reg.Routes[j]})
		}
		// Longest source strings must be replaced first so that
		// prefixes never shadow each other.
		sort.SliceStable(reg.Rewrites, func(a, b int) bool {
			return len(reg.Rewrites[a].From) > len(reg.Rewrites[b].From)
		})
	}
	sort.SliceStable(e.routes, func(a, b int) bool {
		return len(e.routes[a].route.Prefix) > len(e.routes[b].route.Prefix)
	})
	return e, nil
}

// SetPublicURL overrides the public base URL (used by the embedded
// prefetch server so cached rewrites point at the final address).
func (e *Engine) SetPublicURL(u string) { e.opts.PublicURL = u }

// Offline reports whether the engine is running in offline mode.
func (e *Engine) Offline() bool { return e.opts.Offline }

// ServeHTTP implements http.Handler.
func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	escaped := r.URL.EscapedPath()
	if escaped == "/" || escaped == "" {
		e.serveLanding(w, r)
		return
	}
	if escaped == "/rango/health" {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "offline": e.opts.Offline, "version": version.Version})
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "Rango is a read-only mirror; only GET/HEAD are supported")
		return
	}

	rr, ok := e.resolve(escaped)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Sprintf("no registry route matches %q (see `rango list`)", escaped))
		return
	}

	switch {
	case rr.route.Generated != nil:
		e.serveGenerated(w, r, rr)
	case rr.route.Asset:
		e.serveAsset(w, r, rr)
	default:
		e.serveProxy(w, r, rr)
	}
}

// resolve finds the longest matching route prefix.
func (e *Engine) resolve(escapedPath string) (resolvedRoute, bool) {
	for _, rr := range e.routes {
		p := rr.route.Prefix
		if escapedPath == p || strings.HasPrefix(escapedPath, p+"/") {
			return rr, true
		}
	}
	return resolvedRoute{}, false
}

// classify decides the cache class of a request: the registry-wide
// immutable pattern wins, otherwise the route default.
func (e *Engine) classify(reg *domain.Registry, rt *domain.Route, escapedPath string) domain.Class {
	if reg.Immutable != nil && reg.Immutable.MatchString(escapedPath) {
		return domain.ClassImmutable
	}
	return rt.Class
}

// cacheKey builds a collision-free, readable cache key: the namespace,
// the registry slug, the route ID and the path relative to the route.
func cacheKey(store *storage.Store, ns, slug string, rt *domain.Route, escapedPath, rawQuery string) string {
	rel := escapedPath
	if rt.Strip {
		rel = strings.TrimPrefix(escapedPath, rt.Prefix)
	}
	return store.Key(ns, slug, path.Join(rt.ID, rel), rawQuery)
}

// serveProxy implements the main cache-or-fetch flow.
func (e *Engine) serveProxy(w http.ResponseWriter, r *http.Request, rr resolvedRoute) {
	escaped := r.URL.EscapedPath()
	immutable := e.classify(rr.registry, rr.route, escaped) == domain.ClassImmutable
	ns := storage.NamespaceMeta
	if immutable {
		ns = storage.NamespaceData
	}
	key := cacheKey(e.opts.Store, ns, rr.registry.Slug, rr.route, escaped, r.URL.RawQuery)

	f, entry, hit := e.opts.Store.Get(key)
	if hit {
		if immutable || e.opts.Store.Age(entry) < e.opts.MetadataTTL {
			e.serveCached(w, r, f, entry, "HIT")
			return
		}
	}

	if e.opts.Offline {
		if hit {
			e.serveCached(w, r, f, entry, "STALE")
			return
		}
		// Immutable misses answer 404 (clients like pip use 404 to
		// gracefully skip optional side files such as PEP 658
		// .metadata documents); metadata misses answer 503 because a
		// package index being unreachable is not "not found".
		if immutable {
			writeError(w, http.StatusNotFound,
				"offline mode: "+escaped+" is not in the local cache; run `rango prefetch` while online")
			return
		}
		writeError(w, http.StatusServiceUnavailable,
			"offline mode: "+escaped+" is not in the local cache; run `rango prefetch` while online")
		return
	}

	publicBase := e.publicBase(r)
	status, err := e.sf.Do(key, func() (int, error) {
		if immutable {
			return e.fetchImmutable(r.Context(), key, rr, escaped)
		}
		return e.fetchMetadata(r.Context(), key, rr, escaped, r.URL.RawQuery, publicBase)
	})

	if err == nil {
		if hit {
			_ = f.Close() // superseded by the refreshed entry
		}
		f2, entry2, ok := e.opts.Store.Get(key)
		if !ok {
			writeError(w, http.StatusInternalServerError, "cache write failed upstream of serve")
			return
		}
		e.serveCached(w, r, f2, entry2, "MISS")
		return
	}

	// Upstream failed: fall back to stale cache when available.
	if hit {
		e.serveCached(w, r, f, entry, "STALE")
		return
	}
	code := http.StatusBadGateway
	if status > 0 {
		code = status
	}
	writeError(w, code, fmt.Sprintf("upstream %s unreachable: %v", rr.route.Upstream, err))
}

// serveCached writes a cached entry with the right cache headers.
func (e *Engine) serveCached(w http.ResponseWriter, r *http.Request, f *os.File, entry storage.Entry, state string) {
	if state == "HIT" || state == "STALE" {
		w.Header().Set("X-Rango-Upstream-State", state)
	}
	_ = e.opts.Store.ServeFile(w, r, f, entry, state)
}

// fetchImmutable downloads an artifact into the cache.
func (e *Engine) fetchImmutable(ctx context.Context, key string, rr resolvedRoute, escapedPath string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.upstreamURL(rr.route, escapedPath, ""), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := e.opts.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	entry := storage.Entry{
		ContentType:  resp.Header.Get("Content-Type"),
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
		CachedAt:     time.Now(),
	}
	_, err = e.opts.Store.Put(key, entry, resp.Body)
	return http.StatusOK, err
}

// fetchMetadata downloads a metadata document, decompresses it when
// needed, rewrites absolute upstream URLs to local ones and caches the
// rewritten form (so offline serving is correct too).
func (e *Engine) fetchMetadata(ctx context.Context, key string, rr resolvedRoute, escapedPath, rawQuery, publicBase string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.upstreamURL(rr.route, escapedPath, rawQuery), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := e.opts.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, fmt.Errorf("upstream status %d", resp.StatusCode)
	}

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, gzerr := gzip.NewReader(resp.Body)
		if gzerr != nil {
			return 0, fmt.Errorf("gunzip upstream response: %w", gzerr)
		}
		defer gz.Close()
		reader = gz
	}
	body, err := io.ReadAll(io.LimitReader(reader, e.opts.MaxMetadataBytes))
	if err != nil {
		return 0, err
	}

	if rr.registry.NeedsRewrite() && isRewritable(resp.Header.Get("Content-Type")) {
		body = e.rewriteBody(rr.registry, body, publicBase)
	}

	entry := storage.Entry{
		ContentType:  resp.Header.Get("Content-Type"),
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
		CachedAt:     time.Now(),
	}
	_, err = e.opts.Store.Put(key, entry, bytes.NewReader(body))
	return http.StatusOK, err
}

// serveAsset handles the "/<reg>/asset/<base64url>" dist endpoint used
// to mirror artifacts that live on foreign hosts (GitHub zipballs).
func (e *Engine) serveAsset(w http.ResponseWriter, r *http.Request, rr resolvedRoute) {
	escaped := r.URL.EscapedPath()
	rest := strings.TrimPrefix(escaped, rr.route.Prefix+"/")
	if rest == "" {
		writeError(w, http.StatusBadRequest, "missing encoded asset URL")
		return
	}
	raw, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid encoded asset URL")
		return
	}
	target, err := url.Parse(string(raw))
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") {
		writeError(w, http.StatusBadRequest, "invalid asset URL")
		return
	}
	if !hostAllowed(rr.registry.AssetHosts, target.Hostname()) {
		writeError(w, http.StatusForbidden, "host not allowed for asset mirroring: "+target.Hostname())
		return
	}

	key := e.opts.Store.Key(storage.NamespaceData, rr.registry.Slug, path.Join("asset", hex.EncodeToString(hash(raw))), "")

	f, entry, hit := e.opts.Store.Get(key)
	if hit {
		e.serveCached(w, r, f, entry, "HIT")
		return
	}
	if e.opts.Offline {
		writeError(w, http.StatusServiceUnavailable, "offline mode: asset not cached")
		return
	}

	status, err := e.sf.Do(key, func() (int, error) {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target.String(), nil)
		if err != nil {
			return 0, err
		}
		req.Header.Set("Accept-Encoding", "identity")
		resp, err := e.opts.Client.Do(req)
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return resp.StatusCode, fmt.Errorf("asset upstream status %d", resp.StatusCode)
		}
		entry := storage.Entry{
			ContentType:  resp.Header.Get("Content-Type"),
			ETag:         resp.Header.Get("ETag"),
			LastModified: resp.Header.Get("Last-Modified"),
			CachedAt:     time.Now(),
		}
		_, err = e.opts.Store.Put(key, entry, resp.Body)
		return http.StatusOK, err
	})

	if err == nil {
		f2, entry2, ok := e.opts.Store.Get(key)
		if !ok {
			writeError(w, http.StatusInternalServerError, "cache write failed upstream of serve")
			return
		}
		e.serveCached(w, r, f2, entry2, "MISS")
		return
	}
	if hit {
		e.serveCached(w, r, f, entry, "STALE")
		return
	}
	code := http.StatusBadGateway
	if status > 0 {
		code = status
	}
	writeError(w, code, "asset fetch failed: "+err.Error())
}

// serveGenerated renders a locally produced route (Cargo config.json).
func (e *Engine) serveGenerated(w http.ResponseWriter, r *http.Request, rr resolvedRoute) {
	ct, body := rr.route.Generated(e.publicBase(r))
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Length", fmt.Sprint(len(body)))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (e *Engine) serveLanding(w http.ResponseWriter, r *http.Request) {
	registries := map[string]string{}
	base := e.publicBase(r)
	for _, reg := range e.opts.Registries {
		if rt, ok := reg.BaseRoute(); ok {
			registries[reg.Slug] = base + rt.Prefix
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service":    "rango",
		"version":    version.Version,
		"offline":    e.opts.Offline,
		"registries": registries,
	})
}

// upstreamURL joins the route upstream with the incoming path.
func (e *Engine) upstreamURL(rt *domain.Route, escapedPath, rawQuery string) string {
	p := escapedPath
	if rt.Strip {
		p = strings.TrimPrefix(p, rt.Prefix)
	}
	u := rt.Upstream
	if p == "" {
		return u
	}
	if !strings.HasSuffix(u, "/") && !strings.HasPrefix(p, "/") {
		u += "/"
	}
	full := u + p
	if rawQuery != "" {
		full += "?" + rawQuery
	}
	return full
}

// publicBase returns the absolute base URL clients should use: the
// configured public URL when set, otherwise the request host.
func (e *Engine) publicBase(r *http.Request) string {
	if e.opts.PublicURL != "" {
		return strings.TrimSuffix(e.opts.PublicURL, "/")
	}
	host := r.Host
	if host == "" {
		host = "127.0.0.1"
	}
	return "http://" + host
}

func isRewritable(contentType string) bool {
	ct := strings.ToLower(contentType)
	return strings.Contains(ct, "json") ||
		strings.Contains(ct, "html") ||
		strings.Contains(ct, "xml") ||
		strings.HasPrefix(ct, "text/")
}

func hostAllowed(allowed []string, host string) bool {
	for _, a := range allowed {
		if strings.EqualFold(a, host) {
			return true
		}
	}
	return false
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
