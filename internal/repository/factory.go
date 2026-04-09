package repository

import (
	"github.com/ArefShojaei/Rango/internal/repository/registries"
)


func Create(registry string, pkg string, version string) Repository {
	return &registries.NPM{
		Package: pkg,
		Version: version,
	}
}