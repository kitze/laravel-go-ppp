// Package ppp provides Purchasing Power Parity (PPP) country datasets,
// discount calculation, Polar discount tier snapping, charm-pricing helpers,
// geo-IP country resolution, CORS-hardened HTTP and Laravel web handlers, and
// Laravel for Go package integration.
package ppp

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// DefaultRoutePath is the default path mounted when MountRoute is enabled.
const DefaultRoutePath = "/api/ppp"

// Config configures the PPP package, discount strategy, Polar snapping,
// geo-IP header resolution, and HTTP/CORS endpoint behavior.
type Config struct {
	// Enabled controls whether the auto-mounted Laravel route is active. Defaults to true.
	Enabled bool

	// MountRoute mounts GET/HEAD/OPTIONS on RoutePath when Enabled is true. Defaults to true.
	MountRoute bool

	// RoutePath is the HTTP route path mounted by Register (default "/api/ppp").
	RoutePath string

	// Strategy chooses StrategyFactor (192-country PPP formula, default) or StrategyRegionalTiers.
	Strategy Strategy

	// FormulaOptions optionally overrides FactorToDiscount parameters when Strategy is StrategyFactor.
	FormulaOptions *FormulaOptions

	// DiscountFunc optionally overrides raw country discount calculation completely.
	DiscountFunc func(countryCode string) int

	// SnapPolar enables discount tier snapping (defaults to true whenever PolarDiscountIDs is non-empty).
	SnapPolar bool

	// DisableSnapPolar explicitly disables Polar discount tier snapping even when
	// PolarDiscountIDs or SnapOptions are configured (set automatically when PPP_SNAP_POLAR=false).
	DisableSnapPolar bool

	// SnapOptions configures bucket step, explicit tiers, min/max clamps, and rounding mode.
	SnapOptions *SnapOptions

	// PolarDiscountIDs maps discount percent strings (e.g. "15", "30", "60") to Polar discount IDs.
	PolarDiscountIDs map[string]string

	// SnapToConfiguredTiers snaps directly onto the numeric keys in PolarDiscountIDs
	// instead of requiring an exact match with the default 5% bucket grid.
	SnapToConfiguredTiers bool

	// ExposeDiscountID includes matched DiscountID in the public JSON response when true.
	ExposeDiscountID bool

	// IncludeRawDiscount includes the pre-snap rawDiscount in the JSON response when true.
	IncludeRawDiscount bool

	// CacheControl sets the Cache-Control header on HTTP responses (default "private, no-store").
	CacheControl string

	// Geo configures country header/query extraction.
	Geo GeoConfig

	// CORS configures origin allowlisting and preflight headers.
	CORS CORSConfig
}

// NormalizedRoutePath validates and normalizes Config.RoutePath.
func (c Config) NormalizedRoutePath() (string, error) {
	p := strings.TrimSpace(c.RoutePath)
	if p == "" {
		p = DefaultRoutePath
	}
	if !strings.HasPrefix(p, "/") || strings.Contains(p, "//") || len(p) < 2 {
		return "", fmt.Errorf("ppp: invalid PPP_ROUTE_PATH %q; must start with '/'", p)
	}
	return strings.TrimRight(p, "/"), nil
}

func (c Config) rawDiscountForCountry(countryCode string) int {
	if c.DiscountFunc != nil {
		return c.DiscountFunc(countryCode)
	}
	switch c.Strategy {
	case StrategyRegionalTiers:
		return RegionalTierDiscount(countryCode)
	default:
		if c.FormulaOptions != nil {
			e, ok := LookupPPP(countryCode)
			if !ok {
				return 0
			}
			return FactorToDiscountWithOptions(e.PPPFactor, *c.FormulaOptions)
		}
		return DiscountForCountry(countryCode)
	}
}

func (c Config) shouldSnapPolar() bool {
	if c.DisableSnapPolar {
		return false
	}
	return c.SnapPolar || len(c.PolarDiscountIDs) > 0 || c.SnapOptions != nil
}

func cloneConfig(c Config) Config {
	out := c
	out.PolarDiscountIDs = maps.Clone(c.PolarDiscountIDs)
	if c.FormulaOptions != nil {
		fo := *c.FormulaOptions
		out.FormulaOptions = &fo
	}
	if c.SnapOptions != nil {
		so := *c.SnapOptions
		so.Tiers = slices.Clone(c.SnapOptions.Tiers)
		out.SnapOptions = &so
	}
	out.Geo.Headers = slices.Clone(c.Geo.Headers)
	out.Geo.QueryParams = slices.Clone(c.Geo.QueryParams)
	out.CORS.AllowedOrigins = slices.Clone(c.CORS.AllowedOrigins)
	out.CORS.AllowMethods = slices.Clone(c.CORS.AllowMethods)
	out.CORS.AllowHeaders = slices.Clone(c.CORS.AllowHeaders)
	return out
}

func (c Config) effectiveSnapOptions() SnapOptions {
	if c.SnapOptions != nil {
		return *c.SnapOptions
	}
	return DefaultPolarSnapOptions()
}

// Package is the Laravel for Go package wrapper for PPP pricing.
type Package struct {
	configure []func(*Config)
	cfg       Config
}

// New creates a new PPP Laravel package with optional functional configurators.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register installs PPP into a Laravel for Go application, reading defaults from
// environment variables, registering *Package as a service, and optionally mounting
// the CORS-hardened /api/ppp endpoint.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	appEnv := strings.ToLower(strings.TrimSpace(env.String("APP_ENV", "local")))
	isDev := appEnv != "production" && appEnv != "prod"

	var allowedOrigins []string
	if raw := strings.TrimSpace(env.String("PPP_ALLOWED_ORIGINS", "")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if o := strings.TrimSpace(part); o != "" {
				allowedOrigins = append(allowedOrigins, o)
			}
		}
	}

	polarIDs, err := ParseDiscountIDsStrict(env.String("POLAR_PPP_DISCOUNT_IDS", ""))
	if err != nil {
		return fmt.Errorf("ppp: invalid POLAR_PPP_DISCOUNT_IDS: %w", err)
	}
	strategyRaw := strings.ToLower(strings.TrimSpace(env.String("PPP_STRATEGY", string(StrategyFactor))))
	strategy := Strategy(strategyRaw)
	if strategy == "" {
		strategy = StrategyFactor
	}

	rawSnapPolar := strings.TrimSpace(env.String("PPP_SNAP_POLAR", ""))
	snapPolar := len(polarIDs) > 0
	disableSnapPolar := false
	if rawSnapPolar != "" {
		snapPolar = env.Bool("PPP_SNAP_POLAR", len(polarIDs) > 0)
		disableSnapPolar = !snapPolar
	}

	cfg := Config{
		Enabled:          env.Bool("PPP_ENABLED", true),
		MountRoute:       env.Bool("PPP_MOUNT_ROUTE", true),
		RoutePath:        env.String("PPP_ROUTE_PATH", DefaultRoutePath),
		Strategy:         strategy,
		SnapPolar:        snapPolar,
		DisableSnapPolar: disableSnapPolar,
		PolarDiscountIDs: polarIDs,
		CacheControl:     env.String("PPP_CACHE_CONTROL", DefaultCacheControl),
		Geo: GeoConfig{
			Headers:            append([]string(nil), DefaultGeoHeaders...),
			AllowQueryOverride: env.Bool("PPP_ALLOW_QUERY_OVERRIDE", isDev),
			DefaultCountry:     env.String("PPP_DEFAULT_COUNTRY", ""),
		},
		CORS: CORSConfig{
			AllowedOrigins:      allowedOrigins,
			AllowLocalhostInDev: env.Bool("PPP_ALLOW_LOCALHOST_DEV", isDev),
			DevMode:             isDev,
		},
	}

	snapBefore := cfg.SnapPolar
	disableBefore := cfg.DisableSnapPolar
	for _, fn := range p.configure {
		if fn != nil {
			fn(&cfg)
		}
	}
	if cfg.DisableSnapPolar == disableBefore && cfg.SnapPolar != snapBefore {
		cfg.DisableSnapPolar = !cfg.SnapPolar
	}

	if cfg.Strategy != "" && cfg.Strategy != StrategyFactor && cfg.Strategy != StrategyRegionalTiers {
		return fmt.Errorf("ppp: invalid PPP_STRATEGY %q; expected %q or %q", cfg.Strategy, StrategyFactor, StrategyRegionalTiers)
	}
	routePath, err := cfg.NormalizedRoutePath()
	if err != nil {
		return err
	}
	cfg.RoutePath = routePath
	p.cfg = cloneConfig(cfg)

	app.Services(p)

	if cfg.Enabled && cfg.MountRoute {
		handler := p.WebHandler()
		app.Bare(func(route *routing.Router, _ *config.Config) {
			route.Match([]string{http.MethodGet, http.MethodHead, http.MethodOptions}, routePath, handler).Name("ppp.show")
		})
	}
	return nil
}

// From returns the registered PPP *Package from ctx.
func From(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}

// Config returns a deep-copied snapshot of the active PPP configuration.
func (p *Package) Config() Config { return cloneConfig(p.cfg) }

// ResolveCountry resolves the visitor's country code from r using the package GeoConfig.
func (p *Package) ResolveCountry(r *http.Request) GeoResult {
	return ResolveCountry(r, p.cfg.Geo)
}

// DiscountForCountry returns the effective discount percentage for countryCode
// using the package's strategy and snapping configuration.
func (p *Package) DiscountForCountry(countryCode string) int {
	raw := p.cfg.rawDiscountForCountry(countryCode)
	if !p.cfg.shouldSnapPolar() {
		return raw
	}
	if len(p.cfg.PolarDiscountIDs) > 0 {
		if p.cfg.SnapToConfiguredTiers {
			return ResolveNearestConfiguredDiscount(raw, p.cfg.PolarDiscountIDs, p.cfg.effectiveSnapOptions()).Percent
		}
		return ResolvePolarDiscount(raw, p.cfg.PolarDiscountIDs, p.cfg.effectiveSnapOptions()).Percent
	}
	return SnapDiscount(raw, p.cfg.effectiveSnapOptions())
}

// ResolvePolarDiscount resolves the Polar discount ID and effective percent for countryCode.
func (p *Package) ResolvePolarDiscount(countryCode string) ResolvedDiscount {
	raw := p.cfg.rawDiscountForCountry(countryCode)
	if p.cfg.SnapToConfiguredTiers {
		return ResolveNearestConfiguredDiscount(raw, p.cfg.PolarDiscountIDs, p.cfg.effectiveSnapOptions())
	}
	return ResolvePolarDiscount(raw, p.cfg.PolarDiscountIDs, p.cfg.effectiveSnapOptions())
}

// EvaluateRequest evaluates r and returns the PPP Response payload.
func (p *Package) EvaluateRequest(r *http.Request) Response {
	return EvaluateRequest(p.cfg, r)
}

// HTTPHandler returns a CORS-hardened net/http handler backed by the package configuration.
func (p *Package) HTTPHandler() http.Handler {
	return NewHTTPHandler(p.cfg)
}

// WebHandler returns a CORS-hardened Laravel web.Handler backed by the package configuration.
func (p *Package) WebHandler() web.Handler {
	return NewWebHandler(p.cfg)
}
