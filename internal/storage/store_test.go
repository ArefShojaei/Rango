package storage

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestKeySanitization(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Key("meta", "npm", "/lodash", ""); got != "meta/npm/lodash" {
		t.Fatalf("plain key = %q", got)
	}
	if got := s.Key("data", "npm", "/@scope/pkg/-/pkg-1.0.0.tgz", ""); got != "data/npm/@scope/pkg/-/pkg-1.0.0.tgz" {
		t.Fatalf("scoped key = %q", got)
	}
	if got := s.Key("meta", "nuget", "/query", "q=x&take=5"); !strings.HasPrefix(got, "meta/nuget/query@") {
		t.Fatalf("query key = %q", got)
	}
	// traversal attempts must not escape the cache root
	if got := s.Key("meta", "npm", "/../../etc/passwd", ""); strings.Contains(got, "..") {
		t.Fatalf("traversal key = %q", got)
	}
}

func TestPutGetRoundtrip(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key := s.Key("meta", "npm", "/pkg", "")
	entry := Entry{ContentType: "application/json", ETag: `"abc"`, CachedAt: time.Now()}
	if _, err := s.Put(key, entry, strings.NewReader(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	f, got, ok := s.Get(key)
	if !ok {
		t.Fatal("expected cache hit")
	}
	defer f.Close()
	if got.ContentType != "application/json" || got.ETag != `"abc"` {
		t.Fatalf("entry = %+v", got)
	}
	if s.Age(got) < 0 {
		t.Fatalf("negative age")
	}

	// Miss for a different key
	if _, _, ok := s.Get(s.Key("meta", "npm", "/other", "")); ok {
		t.Fatal("unexpected hit")
	}
}

func TestConditionalGET(t *testing.T) {
	s, _ := New(t.TempDir())
	key := s.Key("meta", "npm", "/pkg", "")
	_, _ = s.Put(key, Entry{ETag: `"v1"`, ContentType: "text/plain"}, strings.NewReader("hello"))

	f, entry, ok := s.Get(key)
	if !ok {
		t.Fatal("expected hit")
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/npm/pkg", nil)
	req.Header.Set("If-None-Match", `"v1"`)
	if err := s.ServeFile(rec, req, f, entry, "HIT"); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusNotModified {
		t.Fatalf("conditional GET: code=%d, want 304", rec.Code)
	}

	// HEAD must not write a body but must set Content-Length.
	f2, entry2, _ := s.Get(key)
	rec2 := httptest.NewRecorder()
	if err := s.ServeFile(rec2, httptest.NewRequest(http.MethodHead, "/npm/pkg", nil), f2, entry2, "HIT"); err != nil {
		t.Fatal(err)
	}
	if rec2.Body.Len() != 0 || rec2.Header().Get("Content-Length") != "5" {
		t.Fatalf("HEAD: body=%d len=%q", rec2.Body.Len(), rec2.Header().Get("Content-Length"))
	}
}

func TestStatsAndClean(t *testing.T) {
	s, _ := New(t.TempDir())
	_, _ = s.Put(s.Key("data", "npm", "/a.tgz", ""), Entry{}, strings.NewReader("aaa"))
	_, _ = s.Put(s.Key("meta", "npm", "/pkg", ""), Entry{}, strings.NewReader("{}"))
	_, _ = s.Put(s.Key("data", "pypi", "/b.whl", ""), Entry{}, strings.NewReader("bb"))

	stats, err := s.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats["npm"].Files != 2 || stats["pypi"].Files != 1 {
		t.Fatalf("stats = %+v", stats)
	}

	if err := s.Clean("npm"); err != nil {
		t.Fatal(err)
	}
	stats, _ = s.Stats()
	if stats["npm"].Files != 0 || stats["pypi"].Files != 1 {
		t.Fatalf("after clean npm: %+v", stats)
	}

	if err := s.Clean("all"); err != nil {
		t.Fatal(err)
	}
	stats, _ = s.Stats()
	if len(stats) != 0 {
		t.Fatalf("after clean all: %+v", stats)
	}

	if err := s.Clean("../etc"); err == nil {
		t.Fatal("expected error for traversal slug")
	}
}
