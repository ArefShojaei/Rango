package registry

import "github.com/ArefShojaei/Rango/internal/domain"

// catalog returns every built-in registry definition. Order matters
// only for presentation; the engine sorts routes by prefix length.
func catalog() []*domain.Registry {
	return []*domain.Registry{
		npm(),
		pypi(),
		goProxy(),
		cargo(),
		maven(),
		gems(),
		nuget(),
		packagist(),
		cran(),
		cpan(),
		pub(),
	}
}
