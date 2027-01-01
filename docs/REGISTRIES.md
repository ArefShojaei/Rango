# Registry & client configuration guide

This guide shows how to point every supported package manager at Rango
(assumed to run at `http://127.0.0.1:8080`), plus registry-specific notes and
offline workflow tips. Run `rango config <slug>` to print the same snippets
from the CLI.

---

## npm / yarn / pnpm — `/npm`

```bash
# npm
npm config set registry http://127.0.0.1:8080/npm/

# yarn classic
yarn config set registry http://127.0.0.1:8080/npm/

# yarn berry
yarn config set npmRegistryServer http://127.0.0.1:8080/npm/

# pnpm (uses .npmrc)
pnpm config set registry http://127.0.0.1:8080/npm/
```

Notes:

- Packuments are rewritten so every `dist.tarball` URL points back at Rango —
  yarn and pnpm resolve through the same endpoint with zero extra config.
- Scoped packages (`@scope/name`) are handled with the escaped `%2F` form
  automatically.
- Offline: `npm install` works as long as the packuments + tarballs of every
  package in `package-lock.json` are cached. Warm them with
  `rango prefetch package-lock.json`.

## pip / uv / pipenv — `/pypi`

`pip.conf` (Linux/macOS: `~/.config/pip/pip.conf`, Windows: `%APPDATA%\pip\pip.ini`):

```ini
[global]
index-url = http://127.0.0.1:8080/pypi/simple/
trusted-host = 127.0.0.1
```

One-shot:

```bash
pip install --index-url http://127.0.0.1:8080/pypi/simple/ --trusted-host 127.0.0.1 requests
```

uv: `export UV_INDEX_URL=http://127.0.0.1:8080/pypi/simple/`

Pipenv (`Pipfile`):

```toml
[[source]]
url = "http://127.0.0.1:8080/pypi/simple"
verify_ssl = false
name = "rango"
```

Notes:

- Simple index pages are rewritten so every file link points back at Rango;
  `#sha256=...` fragments are preserved, so pip's hash verification still works.
- PEP 658 `.whl.metadata` sidecar files are cached too (pip ≥ 23 relies on them).
- **Offline:** `requirements.txt` does not pin transitive dependencies. For
  fully-offline installs use `pip freeze > requirements.txt` (or `pip-compile`)
  and then `rango prefetch requirements.txt`. Floating requirements are warmed
  with their newest release as a best effort.

## Go — `/go`

```bash
go env -w GOPROXY=http://127.0.0.1:8080/go,direct
# simplest offline setup:
go env -w GOSUMDB=off
```

Notes:

- No URL rewriting is needed — the GOPROXY protocol is purely path-based.
- Checksum database requests (`/sumdb/sum.golang.org/...`) are proxied through
  the same route, so you can keep `GOSUMDB` on while online.
- **Offline:** `go build` works from `go.sum` (each module's `.info`, `.mod`,
  `.zip` are cached). `go mod tidy` additionally needs `@v/list` and `@latest`,
  which `rango prefetch go.sum` warms as well — but the tidy of an *incomplete*
  `go.mod` can still need network for brand-new dependencies, so run `go mod
  tidy` once while online.

## Cargo — `/cargo`

`.cargo/config.toml` (project) or `~/.cargo/config.toml` (global):

```toml
[source.crates-io]
replace-with = "rango"

[source.rango]
registry = "sparse+http://127.0.0.1:8080/cargo/"
```

Notes:

- `config.json` of the sparse index is **generated locally** so its `dl`
  endpoint points back at Rango; the index tree and `.crate` archives are
  proxied from `index.crates.io` / `static.crates.io`.
- Offline: `cargo build --offline` (or just `cargo build` after the registry
  is marked cached) works when `Cargo.lock` has been prefetched:
  `rango prefetch Cargo.lock`.

## Maven / Gradle / Kotlin — `/maven`

Maven `~/.m2/settings.xml`:

```xml
<settings>
  <mirrors>
    <mirror>
      <id>rango</id>
      <mirrorOf>central</mirrorOf>
      <url>http://127.0.0.1:8080/maven</url>
    </mirror>
  </mirrors>
</settings>
```

Gradle (`build.gradle` / `build.gradle.kts`):

```groovy
repositories {
    maven {
        url = uri("http://127.0.0.1:8080/maven")
        isAllowInsecureProtocol = true
    }
}
```

Notes:

- Everything except `maven-metadata.xml` is treated as immutable
  (jar, pom, module metadata, checksums, signatures).
- Gradle/Kotlin also resolve the *plugin* portals
  (`plugins.gradle.org`, `dl.google.com`) — add those as upstream overrides or
  proxy rules if you need them mirrored (see ARCHITECTURE.md).
- Maven Central rate-limits abusive IPs with HTTP 429; the error is relayed
  as-is. Warming the cache once avoids the problem entirely.
- Single artifact warming: `rango add maven org.apache.commons:commons-lang3:3.14.0`.

## RubyGems / Bundler — `/gems`

```bash
# Bundler (path-for-path mirror of rubygems.org)
bundle config mirror.https://rubygems.org http://127.0.0.1:8080/gems

# or in a Gemfile:
source "http://127.0.0.1:8080/gems"

# gem CLI
gem install rake --source http://127.0.0.1:8080/gems
```

Notes:

- Modern Bundler uses the compact index (`/versions`, `/info/<gem>`) — both are
  plain text and cache perfectly. The legacy `dependencies` API was removed
  upstream and returns 404 (relayed faithfully).
- Offline: `bundle install` works after `rango prefetch Gemfile.lock`
  (it warms `/versions`, every `/info/<gem>` and the `.gem` archives —
  platform-specific gems included).

## NuGet / dotnet — `/nuget`

`nuget.config`:

```xml
<?xml version="1.0" encoding="utf-8"?>
<configuration>
  <packageSources>
    <clear />
    <add key="rango" value="http://127.0.0.1:8080/nuget/index.json" />
  </packageSources>
</configuration>
```

or:

```bash
dotnet nuget add source http://127.0.0.1:8080/nuget/index.json -n rango
```

Notes:

- The v3 service index and registration blobs embed absolute `api.nuget.org`
  URLs — they are rewritten to the mirror (search endpoints included).
- Offline: warm packages with `rango prefetch packages.lock.json` (enable
  `RestorePackagesWithLockFile` in your project), or simply run `dotnet
  restore` once while online — the cache fills automatically.

## Composer / Packagist — `/packagist`

```bash
# globally replace packagist.org
composer config -g repositories.packagist composer http://127.0.0.1:8080/packagist

# or per-project in composer.json:
{
  "repositories": [
    { "type": "composer", "url": "http://127.0.0.1:8080/packagist" }
  ]
}
```

Notes:

- Package metadata (`p2/*.json`) embeds GitHub zipball dist URLs; they are
  rewritten to `http://…/packagist/asset/<base64url>` and the archives are
  mirrored through that endpoint (api.github.com / codeload.github.com /
  gitlab.com are allow-listed; other VCS hosts stay online-only).
- The metadata-changes and search URLs point at the packagist.org website and
  are intentionally not rewritten; with an existing `composer.lock` they are
  not needed.
- **Offline:** `rango prefetch composer.lock` warms `packages.json`, the p2
  blobs of every locked package and all GitHub dist archives. Then
  `COMPOSER_DISABLE_NETWORK=1 composer install` (Composer 2.4+) performs a
  fully-offline install.

## R / CRAN — `/cran`

```r
# session
options(repos = c(CRAN = "http://127.0.0.1:8080/cran"))

# or per-call
install.packages("ggplot2", repos = "http://127.0.0.1:8080/cran")
```

Notes: CRAN is a plain file tree (`PACKAGES` indexes + source/binary
  tarballs) — R needs nothing else. Binary packages for your specific platform
  are cached whenever they are requested once while online.

## Perl / CPAN — `/cpan`

```bash
# cpanm
cpanm --mirror http://127.0.0.1:8080/cpan --mirror-only Some::Module

# cpan shell
o conf urllist http://127.0.0.1:8080/cpan/
o conf commit
```

Notes: the `02packages.details.txt.gz` index and `authors/id/...`
  distributions are all path-based; a single passthrough route covers them.

## Dart / Flutter — `/pub`

```bash
export PUB_HOSTED_URL=http://127.0.0.1:8080/pub
dart pub get   # or: flutter pub get
```

Notes: package JSON embeds absolute `pub.dev/api/archives/...` URLs which are
rewritten to the mirror. Offline installs work after `dart pub get` has run
once through Rango (or warm explicitly with `rango add pub <package>`).

---

## Troubleshooting

| Symptom | Cause / fix |
|---|---|
| `X-Rango-Cache: MISS` on every request but cache stays empty | Check `cache.dir` writability; run `rango status`. |
| 503 `offline mode: … not in the local cache` | The file was never cached — run the online flow once or `rango prefetch`. |
| HTTP 429 from `/maven` | Upstream rate limit (Maven Central) — retry later or override `registries.maven.upstreams.default` with another mirror. |
| Metadata contains wrong host:port | Set `server.public_url` and clear the cache once (`rango clean --all --yes`). |
| `pip` warns about `--trusted-host` | Expected for plain-HTTP local mirrors; keep it, or front Rango with TLS. |
