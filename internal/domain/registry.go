// Package domain defines the core model of Rango: registries, routes,
// rewrite rules and cache classes. It has no dependencies on other
// internal packages, which keeps the business rules decoupled from
// infrastructure (ports and adapters style).
package domain

import "regexp"

// Class describes how a request is cached.
type Class int

const (
	// ClassMetadata responses are cacheable but short-lived (TTL) and
	// may be served stale when the upstream is unreachable.
	ClassMetadata Class = iota
	// ClassImmutable responses are content-addressed artifacts
	// (tarballs, wheels, jars, ...) and are cached forever.
	ClassImmutable
)

// Route maps a local URL prefix to an upstream base URL.
type Route struct {
	// ID identifies the route inside its registry, e.g. "default".
	// It is the key used by config upstream overrides.
	ID string

	// Prefix is the local route prefix, e.g. "/npm" or "/pypi/simple".
	Prefix string

	// Upstream is the base URL requests are forwarded to.
	Upstream string

	// Strip removes Prefix from the incoming path before it is
	// appended to Upstream.
	Strip bool

	// Class is the default cache class of the route. It can be
	// overridden by the registry's Immutable pattern.
	Class Class

	// Asset marks a synthetic route whose path carries a
	// base64url-encoded upstream URL (used for dist mirrors).
	Asset bool

	// Generated, when set, produces the response body locally
	// instead of proxying (e.g. the Cargo sparse config.json).
	Generated func(publicBase string) (contentType string, body []byte)
}

// RewriteRule is a plain string replacement applied to metadata bodies.
// From is an absolute upstream base, ToPrefix is the local prefix.
type RewriteRule struct {
	From     string
	ToPrefix string
}

// RegexRewriteRule rewrites every regex match (an absolute upstream URL)
// into "<publicBase><ToPrefix>/<base64url(match)>". It is used for dist
// URLs that live on foreign hosts (e.g. GitHub zipballs for Packagist).
type RegexRewriteRule struct {
	Pattern  *regexp.Regexp
	ToPrefix string
}

// Registry describes one supported package registry.
type Registry struct {
	Name            string
	Slug            string
	Description     string
	PackageManagers []string
	Routes          []Route
	Rewrites        []RewriteRule
	RegexRewrites   []RegexRewriteRule
	Immutable       *regexp.Regexp
	AssetHosts      []string
	// ConfigHint is the client-side setup snippet printed by
	// "rango config <slug>".
	ConfigHint string
}

// FindRoute returns the route with the given ID.
func (r *Registry) FindRoute(id string) (Route, bool) {
	for _, rt := range r.Routes {
		if rt.ID == id {
			return rt, true
		}
	}
	return Route{}, false
}

// BaseRoute returns the canonical route of the registry: the one with
// ID "default", else the first proxied route. It is what UIs should
// present as "the" local endpoint.
func (r *Registry) BaseRoute() (Route, bool) {
	for _, rt := range r.Routes {
		if rt.ID == "default" {
			return rt, true
		}
	}
	for _, rt := range r.Routes {
		if rt.Upstream != "" {
			return rt, true
		}
	}
	if len(r.Routes) > 0 {
		return r.Routes[0], true
	}
	return Route{}, false
}

// Match reports whether the registry has any rewrite rules.
func (r *Registry) NeedsRewrite() bool {
	return len(r.Rewrites) > 0 || len(r.RegexRewrites) > 0
}
