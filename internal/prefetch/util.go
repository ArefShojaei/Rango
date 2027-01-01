package prefetch

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// pathOf extracts the request URI (path + query) from an absolute URL
// that points at the mirror, so warmers can re-issue it through the
// ephemeral loopback base.
func pathOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Path == "" {
		return rawURL
	}
	if u.RawQuery != "" {
		return u.Path + "?" + u.RawQuery
	}
	return u.Path
}

// escapeModule implements GOPROXY module path case-escaping: every
// uppercase rune is written as "!" + lowercase.
func escapeModule(module string) string {
	var b strings.Builder
	for _, r := range module {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte('!')
			b.WriteRune(r + ('a' - 'A'))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// crateIndexPath implements the crates.io sparse index layout:
// 1-char names -> "1/<n>", 2 -> "2/<n>", 3 -> "3/<first>/<n>",
// otherwise "<first2>/<next2>/<name>".
func crateIndexPath(name string) string {
	switch len(name) {
	case 1:
		return "1/" + name
	case 2:
		return "2/" + name
	case 3:
		return "3/" + name[:1] + "/" + name
	default:
		return name[:2] + "/" + name[2:4] + "/" + name
	}
}

// normalizePypiName applies PEP 503 name normalization.
func normalizePypiName(name string) string {
	lower := strings.ToLower(name)
	re := regexp.MustCompile(`[-_.]+`)
	return re.ReplaceAllString(lower, "-")
}

// compareVersions compares dotted version strings numerically where
// possible (best effort, enough for "pick the newest release" in the
// pip warmer). Segments with a non-numeric tail are treated as
// pre-release markers and sort below their plain release.
func compareVersions(a, b string) int {
	pa := splitVersion(a)
	pb := splitVersion(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		sa, sb := "", ""
		if i < len(pa) {
			sa = pa[i]
		}
		if i < len(pb) {
			sb = pb[i]
		}
		na, ea := strconv.Atoi(sa)
		nb, eb := strconv.Atoi(sb)
		switch {
		case ea == nil && eb == nil:
			if na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
		case ea == nil:
			return 1 // "1" > "1rc1"
		case eb == nil:
			return -1
		default:
			if c := strings.Compare(sa, sb); c != 0 {
				return c
			}
		}
	}
	return 0
}

func splitVersion(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool {
		return r == '.' || r == '-' || r == '_' || r == '+'
	})
}
