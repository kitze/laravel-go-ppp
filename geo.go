package ppp

import (
	"net/http"
	"strings"
)

// DefaultGeoHeaders is the ordered list of edge/CDN country headers inspected
// when resolving a visitor's country from an HTTP request.
var DefaultGeoHeaders = []string{
	"CF-IPCountry",
	"X-Vercel-IP-Country",
	"X-Country-Code",
}

// DefaultQueryOverrideParams are the URL query keys honored when query overrides
// are explicitly enabled (typically in local development or testing).
var DefaultQueryOverrideParams = []string{
	"country",
	"overrideCountry",
}

// GeoConfig configures request country detection.
type GeoConfig struct {
	// Headers is the prioritized list of HTTP headers to inspect.
	// Defaults to DefaultGeoHeaders (CF-IPCountry, X-Vercel-IP-Country, X-Country-Code).
	Headers []string

	// AllowQueryOverride permits explicit ?country= / ?overrideCountry= overrides
	// (recommended for dev/testing; keep false in strict production deployments).
	AllowQueryOverride bool

	// QueryParams overrides the query parameter names checked when AllowQueryOverride is true.
	// Defaults to DefaultQueryOverrideParams.
	QueryParams []string

	// DefaultCountry is an optional fallback ISO-3166 alpha-2 code (e.g. "US")
	// returned when no valid header or query override is present.
	DefaultCountry string
}

// GeoResult describes the resolved country code and where it came from.
type GeoResult struct {
	Code   string `json:"code"`
	Source string `json:"source"`
	Valid  bool   `json:"valid"`
}

// ResolveCountry extracts and validates a 2-letter ISO-3166 country code from r.
// Unknown/VPN/Tor sentinels (XX, T1, ZZ, A1, A2, O1) and malformed values are
// rejected and skipped so later headers or DefaultCountry can still apply.
func ResolveCountry(r *http.Request, cfg GeoConfig) GeoResult {
	if r != nil {
		if cfg.AllowQueryOverride && r.URL != nil {
			params := cfg.QueryParams
			if len(params) == 0 {
				params = DefaultQueryOverrideParams
			}
			q := r.URL.Query()
			for _, key := range params {
				if code := NormalizeCountryCode(q.Get(key)); code != "" {
					return GeoResult{
						Code:   code,
						Source: "query:" + key,
						Valid:  true,
					}
				}
			}
		}

		headers := cfg.Headers
		if len(headers) == 0 {
			headers = DefaultGeoHeaders
		}
		for _, hdr := range headers {
			raw := r.Header.Get(hdr)
			if raw == "" {
				continue
			}
			// Some proxies emit comma-separated values; inspect first non-empty token.
			var first string
			for token := range strings.SplitSeq(raw, ",") {
				if token = strings.TrimSpace(token); token != "" {
					first = token
					break
				}
			}
			if code := NormalizeCountryCode(first); code != "" {
				return GeoResult{
					Code:   code,
					Source: "header:" + hdr,
					Valid:  true,
				}
			}
		}
	}

	if fallback := NormalizeCountryCode(cfg.DefaultCountry); fallback != "" {
		return GeoResult{
			Code:   fallback,
			Source: "default",
			Valid:  true,
		}
	}

	return GeoResult{}
}

// DetectCountry is a convenience wrapper returning only the normalized ISO code.
func DetectCountry(r *http.Request, cfg GeoConfig) string {
	return ResolveCountry(r, cfg).Code
}
