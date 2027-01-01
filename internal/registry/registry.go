// Package registry holds the built-in catalog of supported package
// registries. Every ecosystem contributes a data-driven *domain.Registry
// definition (strategy objects); the engine consumes them uniformly.
package registry

import (
	"fmt"
	"log/slog"
	"sort"

	"github.com/ArefShojaei/Rango/internal/config"
	"github.com/ArefShojaei/Rango/internal/domain"
)

// Build returns the enabled registries with config overrides applied.
// Order is stable (catalog order) so route resolution and the landing
// page stay deterministic.
func Build(overrides map[string]*config.RegistryConfig, log *slog.Logger) []*domain.Registry {
	all := catalog()
	out := make([]*domain.Registry, 0, len(all))
	for _, reg := range all {
		ov := overrides[reg.Slug]
		if ov != nil {
			if ov.Enabled != nil && !*ov.Enabled {
				log.Info("registry disabled by config", "registry", reg.Slug)
				continue
			}
			applyUpstreamOverrides(reg, ov.Upstreams, log)
		}
		out = append(out, reg)
	}
	return out
}

// applyUpstreamOverrides replaces route upstreams by route ID.
func applyUpstreamOverrides(reg *domain.Registry, ups map[string]string, log *slog.Logger) {
	for id, target := range ups {
		idx := -1
		for i := range reg.Routes {
			if reg.Routes[i].ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			log.Warn("unknown route id in upstream override; ignoring",
				"registry", reg.Slug, "route", id)
			continue
		}
		if reg.Routes[idx].Generated != nil || reg.Routes[idx].Asset {
			log.Warn("cannot override generated/asset route; ignoring",
				"registry", reg.Slug, "route", id)
			continue
		}
		log.Info("upstream override applied", "registry", reg.Slug, "route", id, "upstream", target)
		reg.Routes[idx].Upstream = target
	}
}

// Find returns the registry definition with the given slug.
func Find(slug string) (*domain.Registry, bool) {
	for _, reg := range catalog() {
		if reg.Slug == slug {
			return reg, true
		}
	}
	return nil, false
}

// Slugs returns the sorted list of supported registry slugs.
func Slugs() []string {
	all := catalog()
	names := make([]string, 0, len(all))
	for _, reg := range all {
		names = append(names, reg.Slug)
	}
	sort.Strings(names)
	return names
}

// ValidateSlug returns a friendly error listing valid slugs.
func ValidateSlug(slug string) error {
	if _, ok := Find(slug); ok {
		return nil
	}
	return fmt.Errorf("unknown registry %q (supported: %v)", slug, Slugs())
}
