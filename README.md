# Rango 🦎

**A local package registry mirror for offline-first development — written in Go.**

[![Go](https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go)](./go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](./LICENSE)
[![Persian docs](https://img.shields.io/badge/docs-فارسی-green)](./README.fa.md)

Rango turns one machine into a **local mirror** for the package registries you use
every day. Point your package managers at it and:

- **While online** — every request is transparently proxied and cached on disk.
- **When the internet goes away** — Rango keeps serving from its cache: metadata
  is served stale, artifacts (tarballs, wheels, jars, crates, …) are immutable
  and always served as-is.
- **Before a planned outage / trip** — `rango prefetch` reads your lockfiles and
  pre-downloads everything your project needs, so installs keep working with no
  network at all.

```bash
# 1. Run the mirror
rango serve

# 2. Point a package manager at it (once)
npm config set registry http://127.0.0.1:8080/npm/

# 3. Before going offline, warm the cache from your lockfiles
rango prefetch .

# 4. Disconnect. Keep installing.
npm install      # works, served from the local cache
```

---

## Supported registries

| Ecosystem | Registry | Local route | Package managers | Status |
|---|---|---|---|---|
| JavaScript | npm Registry | `/npm` | npm, yarn, pnpm | ✅ |
| Python | PyPI | `/pypi` | pip, uv, pipenv | ✅ |
| Go | Go Modules | `/go` | go mod | ✅ |
| Rust | crates.io | `/cargo` | cargo | ✅ |
| Java / Kotlin | Maven Central | `/maven` | maven, gradle, kotlin | ✅ |
| Ruby | RubyGems | `/gems` | gem, bundler | ✅ |
| .NET | NuGet Gallery | `/nuget` | dotnet, nuget, paket | ✅ |
| PHP | Packagist | `/packagist` | composer | ✅ |
| R | CRAN | `/cran` | install.packages | ✅ |
| Perl | CPAN | `/cpan` | cpan, cpanm | ✅ |
| Dart / Flutter | pub.dev | `/pub` | pub, flutter | ✅ |
| C/C++ | Conan, SwiftPM, vcpkg | — | — | 🚧 planned |

One binary, one cache directory, eleven registries. See
[docs/REGISTRIES.md](./docs/REGISTRIES.md) for the exact client configuration of
each package manager.

## How it works

Rango is a **pull-through caching proxy** with response rewriting:

```
npm ─┐                                                                   disk
pip ─┼─▶ Rango ──▶ route table ──▶ upstream (registry.npmjs.org, …)     cache
go  ─┤        │                                      │                    ▲
     └─◀──────┴──── rewritten response ◀──── rewrite ◀────────────────────┘
              (tarball/artifact URLs point back at Rango)
```

1. **Routing** — each registry is defined as data: a set of `Route`s mapping a
   local URL prefix to an upstream base URL (longest prefix wins).
2. **Classification** — every request is classified as *metadata* (TTL-bound,
   revalidated while online) or *artifact* (immutable, cached forever).
3. **Rewriting** — metadata bodies that embed absolute upstream URLs (npm
   tarball links, PyPI file links, NuGet service index, Packagist GitHub
   zipballs, …) are rewritten to point back at Rango, then **cached in the
   rewritten form** so offline serving is byte-accurate.
4. **Fallback** — if an upstream is unreachable, cached metadata is served
   *stale* instead of failing. In `--offline` mode Rango never contacts an
   upstream at all.
5. **Prefetch** — `rango prefetch` spins up an embedded mirror and replays the
   requests a real package manager would make for every entry in your
   lockfiles, populating the exact same cache.

## Install

**From source** (Go 1.23+):

```bash
git clone https://github.com/ArefShojaei/rango
cd rango
make build          # produces ./bin/rango
# or install into $GOPATH/bin
make install
```

**With go install** (module path is case-sensitive):

```bash
go install github.com/ArefShojaei/Rango/cmd/rango@latest
```

No build-time configuration is required — everything is configured at runtime
with a YAML file and/or CLI flags.

## Quickstart

```bash
# start the mirror on 127.0.0.1:8080 (default cache: ~/.cache/rango)
rango serve

# in another terminal — pick your package manager
npm config set registry http://127.0.0.1:8080/npm/
pip config set global.index-url http://127.0.0.1:8080/pypi/simple/
go env -w GOPROXY=http://127.0.0.1:8080/go,direct

# check what is cached
rango status
```

`rango config <registry>` prints ready-to-paste client snippets, e.g.
`rango config pip` or `rango config cargo`.

### Preparing for offline work

```bash
# in your project directory (supports files or whole directories)
rango prefetch .                       # scans for lockfiles recursively
rango prefetch package-lock.json go.sum

# mirror a single package without a lockfile
rango add npm lodash@4.17.21
rango add pypi requests==2.31.0
rango add maven org.apache.commons:commons-lang3:3.14.0

# when you know the network is gone (or you want to enforce cache-only)
rango serve --offline
```

Supported lockfiles:

| Tool | Lockfile | Notes |
|---|---|---|
| npm | `package-lock.json`, `npm-shrinkwrap.json` | lockfile v1–v3 |
| yarn | `yarn.lock` | v1 format |
| pip | `requirements.txt` | pin transitive deps too (see below) |
| go | `go.sum` | fetches `.info`/`.mod`/`.zip` + `@v/list` per module |
| cargo | `Cargo.lock` | registry deps only |
| bundler | `Gemfile.lock` | `GEM` section specs |
| composer | `composer.lock` | metadata + GitHub dist archives |
| nuget | `packages.lock.json` | dotnet lock mode |

> **pip tip:** `requirements.txt` alone does not pin transitive dependencies.
> For fully-offline installs, generate the file with `pip freeze > requirements.txt`
> or use a resolver such as `pip-compile`, then `rango prefetch` it.

## CLI reference

| Command | Purpose |
|---|---|
| `rango serve` | Run the mirror server (`--host`, `--port`, `--offline`, `--cache-dir`) |
| `rango prefetch <paths...>` | Warm the cache from lockfiles (embedded mirror, no server needed) |
| `rango add <registry> <spec>` | Mirror a single package, e.g. `rango add cargo serde` |
| `rango config [registry]` | Print client configuration snippets |
| `rango list` | List supported registries and their routes |
| `rango status` | Cache statistics per registry |
| `rango clean --registry npm --yes` | Drop one registry's cache (`--all` for everything) |
| `rango version` | Print the version |

Global flags: `-c/--config <file>` and `-v/--verbose`.

## Configuration

Rango looks for a config file at `./rango.yaml`, then
`~/.config/rango/config.yaml`, then falls back to built-in defaults. Pass
`--config` to override. A fully-commented example lives at
[rango.example.yaml](./rango.example.yaml):

```yaml
server:
  host: 127.0.0.1        # use 0.0.0.0 to serve your LAN
  port: 8080
  # public_url: http://mirror.lan:8080   # fixed base URL baked into cached metadata

cache:
  dir: ""                # default ~/.cache/rango
  metadata_ttl: 10m      # metadata freshness window (stale-serve after)
  max_metadata_size_mb: 64

upstream:
  timeout: 30s
  retries: 2
  user_agent: ""         # defaults to "Rango/<version>"

offline: false           # cache-only mode

registries:
  npm:
    enabled: true
    upstreams:
      default: https://registry.npmjs.org   # override with a closer mirror
```

Notes:

- **`server.public_url`** — rewritten URLs are cached with the address clients
  will use. Set it when Rango is reachable under a fixed address (e.g. LAN
  mirror), otherwise the request `Host` header is used.
- **Upstream overrides** let you chain Rango behind another mirror (e.g. a
  country-local registry) while keeping one consistent local cache.
- **Upstream rate limits** (HTTP 429 from Maven Central, for example) are
  relayed transparently — another good reason to warm the cache once and serve
  everything locally afterwards.

## Serving a team / LAN

```bash
rango serve --host 0.0.0.0 --port 8080
```

Then every machine in the network points its tools at `http://<host>:8080` and
shares nothing but the mirror. Set `public_url: http://<host>:8080` in
`rango.yaml` so cached metadata contains the right absolute URLs.

## Development

```bash
make test     # unit tests (engine, storage, parsers, config, catalog)
make fmt      # gofmt
make vet      # go vet
make build    # ./bin/rango
```

Project layout and design decisions are documented in
[docs/ARCHITECTURE.md](./docs/ARCHITECTURE.md). Contributions of new registry
definitions are welcome — see “Adding a registry” there; a typical definition
is ~60 lines of data.

## Roadmap

- [ ] Swift Package Manager (registry API v1)
- [ ] Conan v2 remote
- [ ] vcpkg binary caching (NuGet protocol write support)
- [ ] Yarn Berry lockfile parsing
- [ ] Prometheus metrics endpoint
- [ ] Content-addressed deduplication between registries

## License

[MIT](./LICENSE) © ArefShojaei
