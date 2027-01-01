package engine

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ArefShojaei/Rango/internal/domain"
	"github.com/ArefShojaei/Rango/internal/httpclient"
	"github.com/ArefShojaei/Rango/internal/storage"
)

const upstreamBase = "http://upstream.test"

// testRegistry builds a small registry definition for the tests.
func testRegistry(upstream, prefix string, withAsset bool) *domain.Registry {
	routes := []domain.Route{
		{ID: "default", Prefix: prefix, Upstream: upstream, Strip: true, Class: domain.ClassMetadata},
	}
	if withAsset {
		routes = append(routes, domain.Route{ID: "asset", Prefix: prefix + "/asset", Asset: true, Class: domain.ClassImmutable})
	}
	return &domain.Registry{
		Name:   "Test",
		Slug:   "test",
		Routes: routes,
		Rewrites: []domain.RewriteRule{
			{From: upstream, ToPrefix: prefix},
		},
		Immutable:  regexp.MustCompile(`\.tgz$`),
		AssetHosts: []string{"allowed.example"},
	}
}

// testUpstream serves metadata at /meta and a tarball for *.tgz; it
// counts upstream hits.
func testUpstream(t *testing.T, hits *int32) *httptest.Server {
	t.Helper()
	var serverURL string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		switch {
		case strings.HasSuffix(r.URL.Path, ".tgz"):
			w.Header().Set("Content-Type", "application/octet-stream")
			fmt.Fprint(w, "TARBALL-BYTES")
		case r.URL.Path == "/meta":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"url":%q}`, serverURL+"/artifact.tgz")
		default:
			http.NotFound(w, r)
		}
	}))
	serverURL = up.URL
	t.Cleanup(up.Close)
	return up
}

type engineFixture struct {
	eng   *Engine
	store *storage.Store
	hits  *int32
	up    *httptest.Server
}

func newEngine(t *testing.T, offline bool, ttl time.Duration, reg *domain.Registry, up *httptest.Server, hits *int32) *engineFixture {
	t.Helper()
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := New(Options{
		Registries:       []*domain.Registry{reg},
		Store:            store,
		Client:           httpclient.New(httpclient.Options{Retries: 0}),
		MetadataTTL:      ttl,
		MaxMetadataBytes: 1 << 20,
		Offline:          offline,
		PublicURL:        "http://mirror.local",
	})
	if err != nil {
		t.Fatal(err)
	}
	return &engineFixture{eng: eng, store: store, hits: hits, up: up}
}

func TestMetadataRewrittenAndCached(t *testing.T) {
	var hits int32
	up := testUpstream(t, &hits)
	f := newEngine(t, false, time.Minute, testRegistry(up.URL, "/test", false), up, &hits)

	rec := httptest.NewRecorder()
	f.eng.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/test/meta", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if want := `{"url":"http://mirror.local/test/artifact.tgz"}`; rec.Body.String() != want {
		t.Fatalf("body = %q, want %q", rec.Body.String(), want)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("upstream hits = %d, want 1", got)
	}

	rec2 := httptest.NewRecorder()
	f.eng.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/test/meta", nil))
	if rec2.Header().Get("X-Rango-Cache") != "HIT" {
		t.Fatalf("cache header = %q, want HIT", rec2.Header().Get("X-Rango-Cache"))
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("upstream hits = %d, want 1 (cached)", got)
	}
}

func TestImmutableArtifactCached(t *testing.T) {
	var hits int32
	up := testUpstream(t, &hits)
	f := newEngine(t, false, time.Minute, testRegistry(up.URL, "/test", false), up, &hits)

	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		f.eng.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/test/pkg-1.0.0.tgz", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "TARBALL-BYTES" {
			t.Fatalf("attempt %d: status=%d body=%q", i, rec.Code, rec.Body.String())
		}
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("upstream hits = %d, want 1 (immutable cached)", got)
	}
}

func TestOfflineServesStaleAndCached(t *testing.T) {
	dir := t.TempDir()
	run := func(offline bool, path string) *httptest.ResponseRecorder {
		var hits int32
		up := testUpstream(t, &hits)
		store, err := storage.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		eng, err := New(Options{
			Registries:       []*domain.Registry{testRegistry(up.URL, "/test", false)},
			Store:            store,
			Client:           httpclient.New(httpclient.Options{Retries: 0}),
			MetadataTTL:      time.Nanosecond, // expires immediately
			MaxMetadataBytes: 1 << 20,
			Offline:          offline,
			PublicURL:        "http://mirror.local",
		})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		eng.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	if rec := run(false, "/test/pkg-1.0.0.tgz"); rec.Code != 200 {
		t.Fatalf("warm artifact failed: %d", rec.Code)
	}
	if rec := run(false, "/test/meta"); rec.Code != 200 {
		t.Fatalf("warm metadata failed: %d", rec.Code)
	}

	// Offline + TTL expired: metadata is served stale, artifact from cache.
	if rec := run(true, "/test/meta"); rec.Code != 200 || rec.Header().Get("X-Rango-Cache") != "STALE" {
		t.Fatalf("offline stale metadata: code=%d cache=%v", rec.Code, rec.Header().Get("X-Rango-Cache"))
	}
	if rec := run(true, "/test/pkg-1.0.0.tgz"); rec.Code != 200 || rec.Header().Get("X-Rango-Cache") != "HIT" {
		t.Fatalf("offline cached artifact: code=%d cache=%v", rec.Code, rec.Header().Get("X-Rango-Cache"))
	}
	// Offline + not cached: metadata -> 503, artifact -> 404.
	if rec := run(true, "/test/missing-meta"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("offline missing metadata: code=%d, want 503", rec.Code)
	}
	if rec := run(true, "/test/missing-2.0.0.tgz"); rec.Code != http.StatusNotFound {
		t.Fatalf("offline missing artifact: code=%d, want 404", rec.Code)
	}
}

func TestGeneratedRoute(t *testing.T) {
	dir := t.TempDir()
	store, _ := storage.New(dir)
	eng, err := New(Options{
		Registries: []*domain.Registry{{
			Name: "Cargo", Slug: "cargo",
			Routes: []domain.Route{{
				ID:     "config",
				Prefix: "/cargo/config.json",
				Generated: func(publicBase string) (string, []byte) {
					return "application/json", []byte(`{"dl":"` + publicBase + `/dl"}`)
				},
			}},
		}},
		Store:            store,
		Client:           httpclient.New(httpclient.Options{}),
		PublicURL:        "http://mirror.local",
		MaxMetadataBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	eng.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/cargo/config.json", nil))
	if rec.Body.String() != `{"dl":"http://mirror.local/dl"}` {
		t.Fatalf("generated body = %q", rec.Body.String())
	}
}

func TestAssetEndpointHostPolicy(t *testing.T) {
	var hits int32
	up := testUpstream(t, &hits)
	// The upstream itself is an allowed host, so assets can be fetched.
	reg := testRegistry(up.URL, "/test", true)
	upURL, _ := url.Parse(up.URL)
	reg.AssetHosts = []string{upURL.Hostname()}

	f := newEngine(t, false, time.Minute, reg, up, &hits)
	enc := base64.RawURLEncoding.EncodeToString([]byte(up.URL + "/artifact.tgz"))
	rec := httptest.NewRecorder()
	f.eng.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/test/asset/"+enc, nil))
	if rec.Code != 200 || rec.Body.String() != "TARBALL-BYTES" {
		t.Fatalf("allowed asset fetch: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// A host outside the allow list must be rejected with 403.
	evil := base64.RawURLEncoding.EncodeToString([]byte("http://evil.example/file"))
	rec2 := httptest.NewRecorder()
	f.eng.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/test/asset/"+evil, nil))
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("forbidden host: code=%d, want 403", rec2.Code)
	}
}

func TestRouteResolutionLongestPrefix(t *testing.T) {
	dir := t.TempDir()
	store, _ := storage.New(dir)
	eng, err := New(Options{
		Registries: []*domain.Registry{{
			Name: "Test", Slug: "test",
			Routes: []domain.Route{
				{ID: "default", Prefix: "/test", Upstream: "http://a.example", Strip: true},
				{ID: "deep", Prefix: "/test/deep", Upstream: "http://b.example", Strip: true},
			},
		}},
		Store:            store,
		Client:           httpclient.New(httpclient.Options{}),
		MaxMetadataBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	rr, ok := eng.resolve("/test/deep/file")
	if !ok || rr.route.ID != "deep" {
		t.Fatalf("resolve = %v %v, want deep route", ok, rr.route.ID)
	}
	rr2, ok := eng.resolve("/test/file")
	if !ok || rr2.route.ID != "default" {
		t.Fatalf("resolve = %v %v, want default route", ok, rr2.route.ID)
	}
	if _, ok := eng.resolve("/other"); ok {
		t.Fatal("unexpected match for /other")
	}
	// Prefix must not match partially (e.g. /tests).
	if _, ok := eng.resolve("/tests"); ok {
		t.Fatal("unexpected match for /tests")
	}
}

func TestCacheLayoutUsesSlugAndNamespaces(t *testing.T) {
	var hits int32
	up := testUpstream(t, &hits)
	f := newEngine(t, false, time.Minute, testRegistry(up.URL, "/test", false), up, &hits)
	f.eng.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/test/pkg-1.0.0.tgz", nil))
	f.eng.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/test/meta", nil))

	foundData, foundMeta := false, false
	_ = filepath.Walk(f.store.Root(), func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(p, filepath.Join("data", "test", "default", "pkg-1.0.0.tgz")) {
			foundData = true
		}
		if strings.HasSuffix(p, filepath.Join("meta", "test", "default", "meta")) {
			foundMeta = true
		}
		return nil
	})
	if !foundData || !foundMeta {
		t.Fatalf("cache layout wrong: data=%v meta=%v", foundData, foundMeta)
	}
}
