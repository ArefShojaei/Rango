package registry

import (
	"regexp"

	"github.com/ArefShojaei/Rango/internal/domain"
)

var immutableMavenArtifact = regexp.MustCompile(`\.(jar|war|ear|aar|pom|module|sha1|sha256|sha512|md5|asc|zip|tar\.gz)$`)

// maven mirrors Maven Central path-for-path; Gradle and Kotlin builds
// resolve through the same endpoint. maven-metadata.xml stays a TTL
// document, everything else is treated as immutable.
func maven() *domain.Registry {
	return &domain.Registry{
		Name:            "Maven Central",
		Slug:            "maven",
		Description:     "Maven Central (Maven, Gradle, Kotlin, sbt, C/C++ via Maven artifacts)",
		PackageManagers: []string{"maven", "gradle", "kotlin"},
		Routes: []domain.Route{
			{ID: "default", Prefix: "/maven", Upstream: "https://repo1.maven.org/maven2", Strip: true, Class: domain.ClassMetadata},
		},
		Immutable: immutableMavenArtifact,
		ConfigHint: `# Maven — ~/.m2/settings.xml
<mirrors>
  <mirror>
    <id>rango</id>
    <mirrorOf>central</mirrorOf>
    <url>http://127.0.0.1:8080/maven</url>
  </mirror>
</mirrors>

# Gradle — build.gradle(.kts)
repositories {
    maven {
        url = uri("http://127.0.0.1:8080/maven")
        isAllowInsecureProtocol = true
    }
}`,
	}
}
