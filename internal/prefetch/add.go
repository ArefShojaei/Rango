package prefetch

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// Add resolves a single package spec against a registry and warms it.
// Supported spec formats:
//
//	npm        name | name@version
//	pypi       name | name==version
//	go         module | module@version
//	cargo      name | name@version
//	gems       name | name@version
//	maven      groupId:artifactId:version
//	nuget      Name | Name:Version
//	packagist  vendor/name | vendor/name:version
//	pub        name
func Add(ctx context.Context, c *Client, registrySlug, spec string) (Result, error) {
	res := Result{Registry: registrySlug, Source: "add " + spec}
	var err error
	switch registrySlug {
	case "npm":
		err = addNPM(ctx, c, &res, spec)
	case "pypi":
		err = addPip(ctx, c, &res, spec)
	case "go":
		err = addGo(ctx, c, &res, spec)
	case "cargo":
		err = addCargo(ctx, c, &res, spec)
	case "gems":
		err = addGems(ctx, c, &res, spec)
	case "maven":
		err = addMaven(ctx, c, &res, spec)
	case "nuget":
		err = addNuget(ctx, c, &res, spec)
	case "packagist":
		err = addPackagist(ctx, c, &res, spec)
	case "pub":
		err = addPub(ctx, c, &res, spec)
	default:
		return res, fmt.Errorf("`add` does not support %q yet; warm it by installing once while Rango is running online", registrySlug)
	}
	if err == nil {
		res.Packages = 1
	}
	return res, err
}

func addNPM(ctx context.Context, c *Client, res *Result, spec string) error {
	name, version, _ := splitLast(spec, "@")
	_, body, err := c.Fetch(ctx, npmPackumentPath(name))
	if err != nil {
		return err
	}
	res.Requests++
	var packument struct {
		DistTags map[string]string `json:"dist-tags"`
	}
	if err := json.Unmarshal(body, &packument); err != nil {
		return err
	}
	if version == "" {
		version = packument.DistTags["latest"]
	}
	if version == "" {
		return fmt.Errorf("cannot resolve a version for %s", name)
	}
	res.Requests++
	_, err = c.FetchArtifact(ctx, npmTarballPath(name, version))
	return err
}

func addPip(ctx context.Context, c *Client, res *Result, spec string) error {
	name, version := spec, ""
	if parts := strings.SplitN(spec, "==", 2); len(parts) == 2 {
		name, version = parts[0], parts[1]
	}
	w := &pipWarmer{}
	w.warmOne(ctx, c, res, pipRequirement{name: name, version: version})
	if !res.HasErrors() {
		return nil
	}
	return fmt.Errorf(strings.Join(res.Errors, "; "))
}

func addGo(ctx context.Context, c *Client, res *Result, spec string) error {
	module, version, _ := splitLast(spec, "@")
	if version == "" {
		_, body, err := c.Fetch(ctx, "/go/"+escapeModule(module)+"/@latest")
		if err != nil {
			return err
		}
		res.Requests++
		var latest struct {
			Version string `json:"Version"`
		}
		if err := json.Unmarshal(body, &latest); err != nil {
			return err
		}
		version = latest.Version
	}
	if version == "" {
		return fmt.Errorf("cannot resolve a version for %s", module)
	}
	base := fmt.Sprintf("/go/%s/@v/%s.", escapeModule(module), version)
	for _, suffix := range []string{"info", "mod", "zip"} {
		if _, err := c.FetchArtifact(ctx, base+suffix); err != nil {
			return err
		}
		res.Requests++
	}
	return nil
}

func addCargo(ctx context.Context, c *Client, res *Result, spec string) error {
	name, version, _ := splitLast(spec, "@")
	_, body, err := c.Fetch(ctx, "/cargo/"+crateIndexPath(name))
	if err != nil {
		return err
	}
	res.Requests++
	if version == "" {
		// Index entries are appended in ascending version order, so
		// the last JSON line is the newest release.
		lines := strings.Split(strings.TrimSpace(string(body)), "\n")
		if len(lines) == 0 {
			return fmt.Errorf("empty index entry for %s", name)
		}
		var entry struct {
			Vers string `json:"vers"`
		}
		if err := json.Unmarshal([]byte(lines[len(lines)-1]), &entry); err != nil {
			return err
		}
		version = entry.Vers
	}
	if version == "" {
		return fmt.Errorf("cannot resolve a version for %s", name)
	}
	res.Requests++
	_, err = c.FetchArtifact(ctx, fmt.Sprintf("/cargo/dl/%s/%s-%s.crate", name, name, version))
	return err
}

func addGems(ctx context.Context, c *Client, res *Result, spec string) error {
	name, version, _ := splitLast(spec, "@")
	_, body, err := c.Fetch(ctx, "/gems/info/"+name)
	if err != nil {
		return err
	}
	res.Requests++
	if version == "" {
		lines := strings.Split(strings.TrimSpace(string(body)), "\n")
		if len(lines) == 0 {
			return fmt.Errorf("empty info entry for %s", name)
		}
		fields := strings.Fields(lines[len(lines)-1])
		if len(fields) < 2 {
			return fmt.Errorf("cannot parse latest version for %s", name)
		}
		version = fields[1]
	}
	res.Requests++
	_, err = c.FetchArtifact(ctx, fmt.Sprintf("/gems/gems/%s-%s.gem", name, version))
	return err
}

func addMaven(ctx context.Context, c *Client, res *Result, spec string) error {
	parts := strings.Split(spec, ":")
	if len(parts) != 3 {
		return fmt.Errorf("maven spec must be groupId:artifactId:version, got %q", spec)
	}
	group, artifact, version := parts[0], parts[1], parts[2]
	groupPath := strings.ReplaceAll(group, ".", "/")
	base := fmt.Sprintf("/maven/%s/%s/%s/%s-%s", groupPath, artifact, version, artifact, version)
	for _, suffix := range []string{".pom", ".pom.sha1", ".jar", ".jar.sha1"} {
		if _, err := c.FetchArtifact(ctx, base+suffix); err != nil {
			// checksums of poms without jar (packaging pom) are tolerable
			if strings.HasSuffix(suffix, ".sha1") {
				continue
			}
			return err
		}
		res.Requests++
	}
	return nil
}

func addNuget(ctx context.Context, c *Client, res *Result, spec string) error {
	id, version := spec, ""
	if parts := strings.SplitN(spec, ":", 2); len(parts) == 2 {
		id, version = parts[0], parts[1]
	}
	idLower := strings.ToLower(id)
	if version == "" {
		_, body, err := c.Fetch(ctx, "/nuget/v3-flatcontainer/"+idLower+"/index.json")
		if err != nil {
			return err
		}
		res.Requests++
		var versions struct {
			Versions []string `json:"versions"`
		}
		if err := json.Unmarshal(body, &versions); err != nil {
			return err
		}
		if len(versions.Versions) == 0 {
			return fmt.Errorf("no versions published for %s", id)
		}
		version = versions.Versions[len(versions.Versions)-1]
	}
	verLower := strings.ToLower(version)
	res.Requests++
	if _, err := c.FetchArtifact(ctx, fmt.Sprintf("/nuget/v3-flatcontainer/%s/%s/%s.%s.nupkg", idLower, verLower, idLower, verLower)); err != nil {
		return err
	}
	res.Requests++
	_, err := c.FetchArtifact(ctx, fmt.Sprintf("/nuget/v3-flatcontainer/%s/%s/%s.nuspec", idLower, verLower, idLower))
	return err
}

func addPackagist(ctx context.Context, c *Client, res *Result, spec string) error {
	name, version := spec, ""
	if parts := strings.SplitN(spec, ":", 2); len(parts) == 2 {
		name, version = parts[0], parts[1]
	}
	_, body, err := c.Fetch(ctx, "/packagist/p2/"+strings.ToLower(name)+".json")
	if err != nil {
		return err
	}
	res.Requests++
	if version == "" {
		var p2 struct {
			Packages map[string][]struct {
				Version string `json:"version"`
			} `json:"packages"`
		}
		if err := json.Unmarshal(body, &p2); err != nil {
			return err
		}
		versions := p2.Packages[strings.ToLower(name)]
		if len(versions) == 0 {
			for _, v := range p2.Packages {
				versions = v
				break
			}
		}
		if len(versions) == 0 {
			return fmt.Errorf("no versions found for %s", name)
		}
		version = versions[len(versions)-1].Version
	}
	// Find the dist URL for the chosen version.
	var p2 struct {
		Packages map[string][]struct {
			Version string `json:"version"`
			Dist    struct {
				URL string `json:"url"`
			} `json:"dist"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(body, &p2); err != nil {
		return err
	}
	for _, versions := range p2.Packages {
		for _, v := range versions {
			if v.Version == version && v.Dist.URL != "" {
				if !githubZipball(v.Dist.URL) {
					return fmt.Errorf("dist for %s:%s is hosted on %s which is not mirrored yet", name, version, hostOf(v.Dist.URL))
				}
				enc := base64.RawURLEncoding.EncodeToString([]byte(v.Dist.URL))
				res.Requests++
				_, err := c.FetchArtifact(ctx, "/packagist/asset/"+enc)
				return err
			}
		}
	}
	return fmt.Errorf("version %s not found for %s", version, name)
}

func addPub(ctx context.Context, c *Client, res *Result, spec string) error {
	_, body, err := c.Fetch(ctx, "/pub/api/packages/"+spec)
	if err != nil {
		return err
	}
	res.Requests++
	var pkg struct {
		Latest struct {
			ArchiveURL string `json:"archive_url"`
		} `json:"latest"`
	}
	if err := json.Unmarshal(body, &pkg); err != nil {
		return err
	}
	if pkg.Latest.ArchiveURL == "" {
		return fmt.Errorf("no archive found for %s", spec)
	}
	res.Requests++
	_, err = c.FetchArtifact(ctx, pathOf(pkg.Latest.ArchiveURL))
	return err
}

// splitLast splits "name@version" at the last "@" (scoped npm names
// keep their leading "@").
func splitLast(spec, sep string) (string, string, bool) {
	i := strings.LastIndex(spec, sep)
	if i <= 0 || i == len(spec)-1 {
		return spec, "", false
	}
	return spec[:i], spec[i+1:], true
}
