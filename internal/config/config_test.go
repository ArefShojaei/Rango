package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port != 8080 || cfg.Server.Host != "127.0.0.1" {
		t.Fatalf("server defaults: %+v", cfg.Server)
	}
	if cfg.Cache.MetadataTTL.D() != 10*time.Minute {
		t.Fatalf("ttl = %v", cfg.Cache.MetadataTTL.D())
	}
}

func TestLoadYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rango.yaml")
	yaml := `server:
  host: 0.0.0.0
  port: 9000
  public_url: http://mirror.lan:9000
cache:
  dir: /tmp/the-cache
  metadata_ttl: 5m
upstream:
  retries: 3
offline: true
registries:
  npm:
    enabled: false
  pypi:
    upstreams:
      simple: https://mirror.example/simple
`
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port != 9000 || cfg.Server.Host != "0.0.0.0" {
		t.Fatalf("server: %+v", cfg.Server)
	}
	if cfg.Server.PublicURL != "http://mirror.lan:9000" {
		t.Fatalf("public_url = %q", cfg.Server.PublicURL)
	}
	if cfg.Cache.MetadataTTL.D() != 5*time.Minute {
		t.Fatalf("ttl = %v", cfg.Cache.MetadataTTL.D())
	}
	if !cfg.Offline {
		t.Fatal("offline not loaded")
	}
	if cfg.CacheDir() != "/tmp/the-cache" {
		t.Fatalf("cache dir = %q", cfg.CacheDir())
	}
	if *cfg.Registries["npm"].Enabled != false {
		t.Fatal("npm should be disabled")
	}
	if cfg.Registries["pypi"].Upstreams["simple"] != "https://mirror.example/simple" {
		t.Fatalf("upstream override: %+v", cfg.Registries["pypi"])
	}
}

func TestBadDurationFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rango.yaml")
	if err := os.WriteFile(path, []byte("cache:\n  metadata_ttl: 5 bananas\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected duration parse error")
	}
}
