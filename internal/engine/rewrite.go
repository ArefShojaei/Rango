package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"

	"github.com/ArefShojaei/Rango/internal/domain"
)

// rewriteBody rewrites absolute upstream URLs inside a metadata body
// so clients keep talking to Rango instead of the internet.
//
// Two kinds of rules exist:
//   - plain rules: "https://registry.npmjs.org" -> "<base>/npm"
//   - regex rules: the matched absolute URL is encoded as
//     "<base>/packagist/asset/<base64url(match)>", which lets Rango
//     mirror artifacts hosted on foreign hosts (GitHub zipballs).
func (e *Engine) rewriteBody(reg *domain.Registry, body []byte, publicBase string) []byte {
	for _, rw := range reg.Rewrites {
		body = bytes.ReplaceAll(body, []byte(rw.From), []byte(publicBase+rw.ToPrefix))
	}
	for _, rr := range reg.RegexRewrites {
		body = rr.Pattern.ReplaceAllFunc(body, func(m []byte) []byte {
			enc := base64.RawURLEncoding.EncodeToString(m)
			return []byte(publicBase + rr.ToPrefix + "/" + enc)
		})
	}
	return body
}

func hash(b []byte) []byte {
	sum := sha256.Sum256(b)
	return sum[:]
}
