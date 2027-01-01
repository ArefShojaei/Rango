# Architecture

Rango is a small, deliberate codebase. This document explains the layout, the
core request flow, and the design patterns applied, and finishes with a
walkthrough for adding a new registry.

## Folder structure

```
cmd/rango/            main() — only wires the CLI
internal/
  cli/                cobra commands (serve, prefetch, add, config, list, status, clean)
  app/                composition root: config + store + client + engine; runs the
                      persistent server or an embedded ephemeral one
  config/             YAML loading, defaults, duration parsing
  domain/             pure model: Registry, Route, RewriteRule, Class — no dependencies
  engine/             the caching pull-through proxy (HTTP handler), rewriter,
                      route resolution, singleflight
  registry/           data-driven catalog of registry definitions (one file per
                      ecosystem) + config-override application
  storage/            filesystem cache: bodies + ".rango.json" sidecars, atomic writes
  httpclient/         shared upstream HTTP client with retries
  prefetch/           lockfile parsers + warmers; replays real client traffic
                      against an embedded mirror
  version/            version constants
docs/                 this guide + per-registry client configuration
```

## Request flow

```
client
  │ GET /npm/lodash
  ▼
Engine.ServeHTTP
  ├── landing page & /rango/health short-circuits
  ├── resolve longest matching route prefix ──▶ (registry, route)
  ├── route kinds:
  │     ├── Generated   (cargo config.json)      → rendered locally
  │     ├── Asset       (packagist zipballs)     → decode b64 URL, host allow-list,
  │     │                                           fetch upstream, cache forever
  │     └── Proxy       (everything else)
  ▼
serveProxy
  ├── classify: registry immutable-pattern (\.tgz$ …) else route default
  ├── cache key = <meta|data>/<registry-slug>/<route-id>/<relative-path>[?query-hash]
  ├── store.Get(key)
  │     ├── artifact + hit            → serve HIT
  │     └── metadata + hit + fresh    → serve HIT
  ├── offline?
  │     ├── hit                        → serve STALE (metadata) / HIT (artifact)
  │     └── miss                       → 503 (metadata) / 404 (artifact, lets pip
  │                                       skip optional files gracefully)
  ├── singleflight fetch (concurrent identical requests collapse into one)
  │     ├── immutable: stream upstream body → atomic Put
  │     └── metadata:  read (gzip-aware) → rewrite upstream URLs to local
  │                    → cache the *rewritten* form
  ├── upstream failed? → serve stale if cached, else relay status
  └── serve from cache with X-Rango-Cache: HIT|MISS|STALE
```

Cache layout on disk:

```
<cache-dir>/
  meta/<slug>/<route-id>/<path>[…].rango.json   metadata (TTL, stale-serve)
  data/<slug>/<route-id>/<path>                 immutable artifacts
  data/<slug>/asset/<sha256-of-url>             mirrored dist assets
  tmp/                                          atomic-write scratch
```

## Design patterns

- **Strategy** — every registry is a `*domain.Registry` value: a bundle of
  routes, rewrite rules, an immutable pattern and a config hint. The engine
  treats them uniformly and never contains ecosystem-specific `if`s.
- **Factory / composition root** — `app.New` is the only place that knows how
  to build the object graph (config → store → client → engine).
- **Ports & adapters** — `domain` is pure model; `storage` and `httpclient`
  are infrastructure behind small interfaces, so the engine can be unit-tested
  with `httptest` upstreams (see `engine_test.go`).
- **Decorator** — the logging middleware wraps the handler; rewriting is a
  body transformation step in the metadata pipeline.
- **Singleflight** — hand-rolled (~40 lines, no external dependency) to
  deduplicate concurrent downloads of the same artifact.
- **Template method-ish warmers** — `prefetch.Warmer` defines the
  shape (detect → parse → replay); each lockfile parser implements it.

## Key decisions

- **Rewrite before caching.** Metadata is cached in its *rewritten* form so a
  cold cache hit serves byte-identical content offline. The public base URL
  comes from `server.public_url` or the request `Host`; that is why a fixed
  address should be configured for LAN mirrors.
- **Two cache namespaces (meta/data).** Registries like npm address packuments
  and tarballs through overlapping paths (`/npm/lodash` vs
  `/npm/lodash/-/lodash-1.0.0.tgz`); separate namespaces remove the
  file-vs-directory collision.
- **Immutable vs TTL classification.** Artifacts (versioned tarballs) never
  change → cache forever, serve offline. Indexes (packuments, simple pages,
  maven-metadata.xml) change → TTL + stale-when-error.
- **Offline misses: 404 for artifacts, 503 for metadata.** pip treats a 404 on
  PEP 658 `.whl.metadata` as “no sidecar, use the wheel”, which makes offline
  installs of older packages work; metadata misses stay 503 because an
  unreachable index is not “not found”.
- **Prefetch through the mirror itself.** Warmers replay *client* traffic
  against an embedded ephemeral server. This guarantees the cache is populated
  through the exact same routing/rewriting pipeline used at serving time —
  no duplicate download logic anywhere.
- **`Accept-Encoding: identity` for artifacts, gzip for metadata.** Metadata
  may arrive gzip-compressed (NuGet registrations); the engine decompresses
  before rewriting and serves plain bytes. Artifacts are streamed untouched.
- **Asset endpoint with host allow-list.** Packagist dists live on foreign
  hosts (GitHub). Their URLs are encoded into
  `/<reg>/asset/<base64url>` and only allow-listed hosts may be fetched,
  which prevents the mirror from becoming an open proxy (SSRF guard).

## Adding a registry

A definition is pure data. Example (see `internal/registry/defs_*.go`):

```go
func widgets() *domain.Registry {
    return &domain.Registry{
        Name:        "Widgets",
        Slug:        "widgets",
        Description: "Example registry (widgetpm)",
        PackageManagers: []string{"widgetpm"},
        Routes: []domain.Route{
            // longest-prefix match; "default" is the canonical entry point
            {ID: "default", Prefix: "/widgets", Upstream: "https://registry.widgets.dev",
             Strip: true, Class: domain.ClassMetadata},
        },
        // only if metadata embeds absolute upstream URLs:
        Rewrites: []domain.RewriteRule{
            {From: "https://registry.widgets.dev", ToPrefix: "/widgets"},
        },
        // files that never change once published:
        Immutable: regexp.MustCompile(`\.wtar$`),
        // only if artifacts live on foreign hosts:
        // AssetHosts: []string{"cdn.widgets.dev"},
        ConfigHint: "# widgetpm\nwidgetpm config set registry http://127.0.0.1:8080/widgets",
    }
}
```

Then register it in `catalog()` (`internal/registry/catalog.go`), add a
`ConfigHint`, and (optionally) a warmer in `internal/prefetch/` plus tests in
`internal/registry/registry_test.go` (prefix uniqueness and sanity are already
asserted automatically).

## Testing strategy

- `internal/engine` — httptest upstreams verify: rewriting, HIT/MISS/STALE
  transitions, offline fallback codes, generated routes, asset host policy,
  longest-prefix resolution and cache layout.
- `internal/storage` — key sanitization, atomic round-trips, conditional GET,
  stats and clean.
- `internal/prefetch` — every lockfile parser against fixture content.
- `internal/config` — YAML parsing, defaults, override application.
- `internal/registry` — catalog sanity (unique prefixes, upstreams present).

The live end-to-end flows validated during development (real clients):
`npm install`, `pip install`, `go build` through the mirror, plus offline
reinstalls of the same dependency trees served purely from cache.
