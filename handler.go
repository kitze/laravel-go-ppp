package ppp

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/web"
)

const (
	// DefaultCacheControl prevents shared CDN/proxy caches from mixing country-specific responses.
	DefaultCacheControl = "private, no-store"
)

var devLocalOriginPattern = regexp.MustCompile(`^http://(?:localhost|127\.0\.0\.1)(?::(\d{1,5}))?$`)

// CORSConfig controls CORS response headers on the PPP endpoint.
type CORSConfig struct {
	// AllowedOrigins lists exact browser origins allowed to read PPP responses
	// (e.g. "https://sizzy.co", "https://www.sizzy.co"). Include "*" only if you
	// explicitly want public wildcard access (never paired with credentials).
	AllowedOrigins []string

	// AllowLocalhostInDev permits http://localhost[:port] and http://127.0.0.1[:port]
	// when DevMode is true.
	AllowLocalhostInDev bool

	// DevMode marks the runtime as non-production for localhost origin matching.
	DevMode bool

	// AllowCredentials sets Access-Control-Allow-Credentials: true when a non-wildcard
	// origin matches. Ignored whenever Access-Control-Allow-Origin is "*".
	AllowCredentials bool

	// AllowMethods overrides Access-Control-Allow-Methods (default: GET, HEAD, OPTIONS).
	AllowMethods []string

	// AllowHeaders overrides Access-Control-Allow-Headers (default: Content-Type, Accept).
	AllowHeaders []string

	// MaxAgeSeconds sets Access-Control-Max-Age on preflight responses when > 0.
	MaxAgeSeconds int

	// OriginMatcher optionally provides custom origin evaluation logic.
	OriginMatcher func(origin string) bool
}

// Response is the JSON payload served by the PPP endpoint.
type Response struct {
	CountryCode        string `json:"countryCode,omitempty"`
	CountryName        string `json:"countryName,omitempty"`
	Flag               string `json:"flag,omitempty"`
	Discount           int    `json:"discount"`
	RawDiscount        int    `json:"rawDiscount,omitempty"`
	DiscountID         string `json:"discountId,omitempty"`
	includeRawDiscount bool
}

// MarshalJSON encodes Response, preserving a zero-valued rawDiscount field when
// Config.IncludeRawDiscount was explicitly enabled.
func (r Response) MarshalJSON() ([]byte, error) {
	if r.includeRawDiscount || r.RawDiscount != 0 {
		type withRaw struct {
			CountryCode string `json:"countryCode,omitempty"`
			CountryName string `json:"countryName,omitempty"`
			Flag        string `json:"flag,omitempty"`
			Discount    int    `json:"discount"`
			RawDiscount int    `json:"rawDiscount"`
			DiscountID  string `json:"discountId,omitempty"`
		}
		return json.Marshal(withRaw{
			CountryCode: r.CountryCode,
			CountryName: r.CountryName,
			Flag:        r.Flag,
			Discount:    r.Discount,
			RawDiscount: r.RawDiscount,
			DiscountID:  r.DiscountID,
		})
	}
	type withoutRaw struct {
		CountryCode string `json:"countryCode,omitempty"`
		CountryName string `json:"countryName,omitempty"`
		Flag        string `json:"flag,omitempty"`
		Discount    int    `json:"discount"`
		DiscountID  string `json:"discountId,omitempty"`
	}
	return json.Marshal(withoutRaw{
		CountryCode: r.CountryCode,
		CountryName: r.CountryName,
		Flag:        r.Flag,
		Discount:    r.Discount,
		DiscountID:  r.DiscountID,
	})
}

// ResolveCORSOrigin returns the Access-Control-Allow-Origin value for origin, or "" if denied.
func (c CORSConfig) ResolveOrigin(origin string) string {
	origin = strings.TrimSpace(origin)
	hasWildcard := false
	for _, allowed := range c.AllowedOrigins {
		a := strings.TrimSpace(allowed)
		if a == "" {
			continue
		}
		if a == "*" {
			hasWildcard = true
			continue
		}
		if origin != "" && a == origin {
			return origin
		}
	}
	if origin != "" && c.OriginMatcher != nil && c.OriginMatcher(origin) {
		return origin
	}
	if origin != "" && c.DevMode && c.AllowLocalhostInDev && isValidLocalDevOrigin(origin) {
		return origin
	}
	if hasWildcard {
		return "*"
	}
	return ""
}

func isValidLocalDevOrigin(origin string) bool {
	m := devLocalOriginPattern.FindStringSubmatch(origin)
	if m == nil {
		return false
	}
	if m[1] != "" {
		port, err := strconv.Atoi(m[1])
		if err != nil || port < 1 || port > 65535 {
			return false
		}
	}
	return true
}

func (c CORSConfig) allowMethodsHeader() string {
	if len(c.AllowMethods) == 0 {
		return "GET, HEAD, OPTIONS"
	}
	cleaned := make([]string, 0, len(c.AllowMethods))
	for _, m := range c.AllowMethods {
		if t := strings.TrimSpace(strings.ToUpper(m)); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	if len(cleaned) == 0 {
		return "GET, HEAD, OPTIONS"
	}
	return strings.Join(cleaned, ", ")
}

func (c CORSConfig) allowHeadersHeader() string {
	if len(c.AllowHeaders) == 0 {
		return "Content-Type, Accept"
	}
	cleaned := make([]string, 0, len(c.AllowHeaders))
	for _, h := range c.AllowHeaders {
		if t := strings.TrimSpace(h); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	if len(cleaned) == 0 {
		return "Content-Type, Accept"
	}
	return strings.Join(cleaned, ", ")
}

func appendVary(h http.Header, tokens ...string) {
	seen := make(map[string]struct{})
	var existing []string
	for _, raw := range h.Values("Vary") {
		for _, part := range strings.Split(raw, ",") {
			t := strings.TrimSpace(part)
			if t == "" {
				continue
			}
			lower := strings.ToLower(t)
			if _, ok := seen[lower]; !ok {
				seen[lower] = struct{}{}
				existing = append(existing, t)
			}
		}
	}
	for _, tok := range tokens {
		t := strings.TrimSpace(tok)
		if t == "" {
			continue
		}
		lower := strings.ToLower(t)
		if _, ok := seen[lower]; !ok {
			seen[lower] = struct{}{}
			existing = append(existing, t)
		}
	}
	if len(existing) > 0 {
		h.Set("Vary", strings.Join(existing, ", "))
	}
}

func buildPPPHeaders(cfg Config, r *http.Request, preflight bool) http.Header {
	h := make(http.Header)
	varyTokens := []string{"Origin"}
	geoHeaders := cfg.Geo.Headers
	if len(geoHeaders) == 0 {
		geoHeaders = DefaultGeoHeaders
	}
	varyTokens = append(varyTokens, geoHeaders...)
	if preflight {
		varyTokens = append(varyTokens, "Access-Control-Request-Method", "Access-Control-Request-Headers")
	}
	appendVary(h, varyTokens...)

	cacheControl := strings.TrimSpace(cfg.CacheControl)
	if cacheControl == "" {
		cacheControl = DefaultCacheControl
	}
	h.Set("Cache-Control", cacheControl)
	h.Set("X-Content-Type-Options", "nosniff")

	origin := ""
	if r != nil {
		origin = r.Header.Get("Origin")
	}
	allowed := cfg.CORS.ResolveOrigin(origin)
	if allowed != "" {
		h.Set("Access-Control-Allow-Origin", allowed)
		h.Set("Access-Control-Allow-Methods", cfg.CORS.allowMethodsHeader())
		h.Set("Access-Control-Allow-Headers", cfg.CORS.allowHeadersHeader())
		if cfg.CORS.AllowCredentials && allowed != "*" {
			h.Set("Access-Control-Allow-Credentials", "true")
		}
		if preflight && cfg.CORS.MaxAgeSeconds > 0 {
			h.Set("Access-Control-Max-Age", strconv.Itoa(cfg.CORS.MaxAgeSeconds))
		}
	}
	return h
}

// EvaluateRequest resolves the visitor's country and computes the PPP Response payload.
func EvaluateRequest(cfg Config, r *http.Request) Response {
	geo := ResolveCountry(r, cfg.Geo)
	code := geo.Code

	rawDiscount := cfg.rawDiscountForCountry(code)
	discount := rawDiscount
	var discountID string

	if cfg.shouldSnapPolar() {
		if len(cfg.PolarDiscountIDs) > 0 {
			var resolved ResolvedDiscount
			if cfg.SnapToConfiguredTiers {
				resolved = ResolveNearestConfiguredDiscount(rawDiscount, cfg.PolarDiscountIDs, cfg.effectiveSnapOptions())
			} else {
				resolved = ResolvePolarDiscount(rawDiscount, cfg.PolarDiscountIDs, cfg.effectiveSnapOptions())
			}
			discount = resolved.Percent
			if cfg.ExposeDiscountID {
				discountID = resolved.DiscountID
			}
		} else {
			discount = SnapDiscount(rawDiscount, cfg.effectiveSnapOptions())
		}
	}

	resp := Response{
		CountryCode: code,
		CountryName: CountryName(code),
		Flag:        CountryFlag(code),
		Discount:    discount,
		DiscountID:  discountID,
	}
	if cfg.IncludeRawDiscount {
		resp.RawDiscount = rawDiscount
		resp.includeRawDiscount = true
	}
	return resp
}

// NewHTTPHandler returns a CORS-hardened net/http handler serving GET/HEAD/OPTIONS
// PPP discount lookups.
func NewHTTPHandler(cfg Config) http.Handler {
	cfg = cloneConfig(cfg)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		preflight := strings.EqualFold(r.Method, http.MethodOptions)
		hdrs := buildPPPHeaders(cfg, r, preflight)
		for k, vals := range hdrs {
			w.Header()[k] = append([]string(nil), vals...)
		}

		switch r.Method {
		case http.MethodOptions:
			w.WriteHeader(http.StatusNoContent)
			return
		case http.MethodGet, http.MethodHead:
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			payload := EvaluateRequest(cfg, r)
			body, err := json.Marshal(payload)
			if err != nil {
				http.Error(w, `{"error":"failed to encode response"}`, http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
			if r.Method == http.MethodHead {
				return
			}
			_, _ = w.Write(body)
		default:
			w.Header().Set("Allow", "GET, HEAD, OPTIONS")
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write([]byte(`{"error":"method not allowed"}`))
		}
	})
}

// NewWebHandler returns a CORS-hardened Laravel for Go web.Handler serving
// GET/HEAD/OPTIONS PPP discount lookups.
func NewWebHandler(cfg Config) web.Handler {
	cfg = cloneConfig(cfg)
	return func(r *web.Request) *web.Response {
		var httpReq *http.Request
		if r != nil {
			httpReq = r.Request
		}
		method := http.MethodGet
		if httpReq != nil && httpReq.Method != "" {
			method = httpReq.Method
		}

		preflight := strings.EqualFold(method, http.MethodOptions)
		hdrs := buildPPPHeaders(cfg, httpReq, preflight)

		applyHeaders := func(resp *web.Response) *web.Response {
			for k, vals := range hdrs {
				if len(vals) > 0 {
					resp = resp.WithHeader(k, strings.Join(vals, ", "))
				}
			}
			return resp
		}

		switch method {
		case http.MethodOptions:
			return applyHeaders(web.NoContent())
		case http.MethodHead:
			resp := web.Text("").WithStatus(http.StatusOK).WithHeader("Content-Type", "application/json; charset=utf-8")
			return applyHeaders(resp)
		case http.MethodGet:
			payload := EvaluateRequest(cfg, httpReq)
			return applyHeaders(web.JSON(payload).WithStatus(http.StatusOK))
		default:
			resp := web.JSON(map[string]string{"error": "method not allowed"}).
				WithStatus(http.StatusMethodNotAllowed).
				WithHeader("Allow", "GET, HEAD, OPTIONS")
			return applyHeaders(resp)
		}
	}
}
