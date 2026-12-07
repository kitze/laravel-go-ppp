# laravel-go-ppp

[![Go Reference](https://pkg.go.dev/badge/github.com/kitze/laravel-go-ppp.svg)](https://pkg.go.dev/github.com/kitze/laravel-go-ppp)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Purchasing Power Parity (PPP) pricing kit for Go and [Laravel for Go (`go.laravel.com`)](https://go.laravel.com): embedded 192-country PPP dataset, 261-country flag/name catalog, Polar discount tier snapping, charm-pricing math, geo-IP country resolution, and CORS-hardened `/api/ppp` handlers.

## Installation

```bash
go get github.com/kitze/laravel-go-ppp
```

## Key Features

- **Embedded datasets**: 192-country World Bank Purchasing Power Parity factors (`LookupPPP`, `AllPPPEntries`) and 261-entry country/territory flag and name catalog (`FindCountry`, `CountryFlag`, `CountryName`, `AllCountries`).
- **Discount calculation & Polar tier snapping**: Continuous PPP factor formula (`FactorToDiscount`, `DiscountForCountry`), discrete 60%/50%/40% regional tiers (`RegionalTierDiscount`), and flexible coupon/Polar bucket snapping (`SnapDiscountForPolar`, `SnapDiscount`, `ResolvePolarDiscount`, `ResolveNearestConfiguredDiscount`).
- **Charm-pricing & checkout math**: Whole-dollar charm pricing (`CalculateCharmCents`, e.g. `$50` at 60% off → `$19`), psychological `.99` rounding (`CalculateCharm99Cents`, `CharmRound99Cents`), volume seat-tier + PPP calculation (`CalculatePrice`), and non-stacking promo checkout resolution (`ResolveCheckout`).
- **Geo-IP country header resolver**: Prioritizes `CF-IPCountry`, `X-Vercel-IP-Country`, and `X-Country-Code`, skips unknown/VPN/Tor sentinels (`XX`, `T1`, `ZZ`), and supports opt-in dev/test query overrides (`?country=`, `?overrideCountry=`).
- **CORS-hardened HTTP & Laravel handlers**: Origin allowlist, `Vary: Origin, CF-IPCountry, ...`, `Cache-Control: private, no-store`, `OPTIONS` preflight (`204`), `HEAD`, and `405` enforcement on both `net/http` (`NewHTTPHandler`) and `go.laravel.com/web` (`NewWebHandler`).
- **First-class Laravel for Go package**: `ppp.New(...)`, `Register(app *laravel.Registrar)`, and `ppp.From(ctx)`.

## Quick Start

### Laravel for Go Integration

Register the package in your `bootstrap/app.go`:

```go
package bootstrap

import (
	"github.com/kitze/laravel-go-ppp"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			ppp.New(func(cfg *ppp.Config) {
				cfg.CORS.AllowedOrigins = []string{"https://example.com", "https://www.example.com"}
			}),
		},
	}
}
```

Retrieve the package inside any handler:

```go
pkg := ppp.From(r.Context())
country := pkg.ResolveCountry(r.Request)
resolved := pkg.ResolvePolarDiscount(country.Code)
```

### Standalone `net/http` & Pricing Helpers

```go
package main

import (
	"fmt"
	"net/http"

	"github.com/kitze/laravel-go-ppp"
)

func main() {
	// 1. Country discount + Polar tier snapping
	raw := ppp.DiscountForCountry("IN") // 43
	ids := ppp.ParseDiscountIDs(`{"15":"disc_15","30":"disc_30","45":"disc_45","60":"disc_60"}`)
	polar := ppp.ResolvePolarDiscount(raw, ids) // {DiscountID: "disc_45", Percent: 45}

	// 2. Charm-pricing helpers
	wholeCents := ppp.CalculateCharmCents(5000, 60)   // 1900 ($19)
	dot99Cents := ppp.CalculateCharm99Cents(5000, 60) // 1999 ($19.99)
	fmt.Println(polar.DiscountID, ppp.FormatUSD(wholeCents), ppp.FormatUSD(dot99Cents))

	// 3. CORS-hardened /api/ppp handler
	mux := http.NewServeMux()
	mux.Handle("/api/ppp", ppp.NewHTTPHandler(ppp.Config{
		PolarDiscountIDs: ids,
		CORS: ppp.CORSConfig{
			AllowedOrigins: []string{"https://example.com"},
		},
	}))
	_ = mux
}
```

## Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `PPP_ENABLED` | `true` | Enable the PPP package route |
| `PPP_MOUNT_ROUTE` | `true` | Auto-mount `GET`/`HEAD`/`OPTIONS` route on `PPP_ROUTE_PATH` |
| `PPP_ROUTE_PATH` | `/api/ppp` | Mounted endpoint path |
| `PPP_STRATEGY` | `factor` | Discount strategy: `factor` (192-country PPP) or `tiers` (60/50/40%) |
| `PPP_ALLOWED_ORIGINS` | `""` | Comma-separated CORS origin allowlist |
| `PPP_ALLOW_LOCALHOST_DEV` | `true` (non-prod) | Permit `http://localhost[:port]` / `127.0.0.1[:port]` outside production |
| `PPP_ALLOW_QUERY_OVERRIDE` | `true` (non-prod) | Permit `?country=` / `?overrideCountry=` query overrides |
| `PPP_DEFAULT_COUNTRY` | `""` | Optional ISO-3166 alpha-2 fallback when no geo header matches |
| `PPP_CACHE_CONTROL` | `private, no-store` | `Cache-Control` response header |
| `POLAR_PPP_DISCOUNT_IDS` | `""` | JSON map of bucket percent → Polar discount ID |
| `PPP_SNAP_POLAR` | `true` if IDs set | Snap discounts into Polar buckets |

## API Overview

- **Datasets**: `LookupPPP`, `FindCountry`, `CountryFlag`, `CountryCodeToFlag`, `CountryName`, `NormalizeCountryCode`, `PPPCount`, `CountryCount`, `AllPPPEntries`, `AllCountries`
- **Discounts & Snapping**: `FactorToDiscount`, `FactorToDiscountWithOptions`, `DiscountForCountry`, `RegionalTierDiscount`, `SnapDiscount`, `SnapDiscountForPolar`, `ParseDiscountIDs`, `DiscountIDTiers`, `ResolvePolarDiscount`, `ResolveNearestConfiguredDiscount`
- **Pricing & Checkout**: `CalculateCharmCents`, `CharmRoundWholeDollarCents`, `CalculateCharm99Cents`, `CharmRound99Cents`, `FormatUSD`, `SeatDiscountPercent`, `CalculatePrice`, `ResolveCheckout`
- **Geo & HTTP**: `ResolveCountry`, `DetectCountry`, `EvaluateRequest`, `NewHTTPHandler`, `NewWebHandler`
- **Laravel Package**: `New`, `(*Package).Register`, `From`, `(*Package).HTTPHandler`, `(*Package).WebHandler`

## Verification

```bash
go vet ./...
go test -race -count=1 ./...
```

## License

MIT — see [LICENSE](LICENSE).
