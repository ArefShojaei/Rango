// Package config loads and normalizes Rango configuration.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration wraps time.Duration so it can be expressed in YAML as "10m".
type Duration time.Duration

// UnmarshalYAML implements yaml.Unmarshaler.
func (d *Duration) UnmarshalYAML(unmarshal func(interface{}) error) error {
	var s string
	if err := unmarshal(&s); err != nil {
		return err
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", s, err)
	}
	*d = Duration(v)
	return nil
}

// D converts the value back to time.Duration.
func (d Duration) D() time.Duration { return time.Duration(d) }

// ServerConfig holds HTTP listener settings.
type ServerConfig struct {
	Host      string `yaml:"host"`
	Port      int    `yaml:"port"`
	PublicURL string `yaml:"public_url"`
}

// CacheConfig holds on-disk cache settings.
type CacheConfig struct {
	Dir               string   `yaml:"dir"`
	MetadataTTL       Duration `yaml:"metadata_ttl"`
	MaxMetadataSizeMB int      `yaml:"max_metadata_size_mb"`
}

// UpstreamConfig holds the shared upstream HTTP client settings.
type UpstreamConfig struct {
	Timeout   Duration `yaml:"timeout"`
	Retries   int      `yaml:"retries"`
	UserAgent string   `yaml:"user_agent"`
}

// RegistryConfig holds per-registry overrides.
type RegistryConfig struct {
	Enabled   *bool             `yaml:"enabled,omitempty"`
	Upstreams map[string]string `yaml:"upstreams,omitempty"`
}

// Config is the root configuration document.
type Config struct {
	Server     ServerConfig               `yaml:"server"`
	Cache      CacheConfig                `yaml:"cache"`
	Upstream   UpstreamConfig             `yaml:"upstream"`
	Offline    bool                       `yaml:"offline"`
	Registries map[string]*RegistryConfig `yaml:"registries,omitempty"`

	// Source is the file the config was loaded from ("" for defaults).
	Source string `yaml:"-"`
}

// Default returns the built-in configuration.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Host: "127.0.0.1",
			Port: 8080,
		},
		Cache: CacheConfig{
			Dir:               "",
			MetadataTTL:       Duration(10 * time.Minute),
			MaxMetadataSizeMB: 64,
		},
		Upstream: UpstreamConfig{
			Timeout:   Duration(30 * time.Second),
			Retries:   2,
			UserAgent: "",
		},
		Offline: false,
	}
}

// CacheDir resolves the cache directory (config value, or XDG default).
func (c *Config) CacheDir() string {
	if c.Cache.Dir != "" {
		return expandHome(c.Cache.Dir)
	}
	if dir := os.Getenv("XDG_CACHE_HOME"); dir != "" {
		return filepath.Join(expandHome(dir), "rango")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".rango-cache"
	}
	return filepath.Join(home, ".cache", "rango")
}

// Load reads the configuration from one of the well-known locations.
// An explicit path takes precedence, then ./rango.yaml, then the user
// config directory. Missing files fall back to defaults.
func Load(explicit string) (*Config, error) {
	candidates := []string{}
	if explicit != "" {
		candidates = append(candidates, explicit)
	} else {
		candidates = append(candidates, "rango.yaml")
		if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
			candidates = append(candidates, filepath.Join(expandHome(dir), "rango", "config.yaml"))
		} else if home, err := os.UserHomeDir(); err == nil {
			candidates = append(candidates, filepath.Join(home, ".config", "rango", "config.yaml"))
		}
	}

	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) && explicit == "" {
				continue
			}
			return nil, fmt.Errorf("read config: %w", err)
		}
		cfg := Default()
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
		normalize(cfg)
		cfg.Source = path
		return cfg, nil
	}

	cfg := Default()
	normalize(cfg)
	return cfg, nil
}

func normalize(c *Config) {
	if c.Server.Port == 0 {
		c.Server.Port = 8080
	}
	if c.Server.Host == "" {
		c.Server.Host = "127.0.0.1"
	}
	if c.Cache.MetadataTTL == 0 {
		c.Cache.MetadataTTL = Duration(10 * time.Minute)
	}
	if c.Cache.MaxMetadataSizeMB == 0 {
		c.Cache.MaxMetadataSizeMB = 64
	}
	if c.Upstream.Timeout == 0 {
		c.Upstream.Timeout = Duration(30 * time.Second)
	}
}

func expandHome(p string) string {
	if p == "~" || len(p) >= 2 && p[0] == '~' && (p[1] == '/' || p[1] == os.PathSeparator) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}
