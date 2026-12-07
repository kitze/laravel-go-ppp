package ppp_test

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/kitze/laravel-go-ppp"
)

func TestEmbeddedDatasetsExactCountsAndIntegrity(t *testing.T) {
	t.Parallel()

	if got := ppp.PPPCount(); got != 192 {
		t.Fatalf("PPPCount() = %d, want 192", got)
	}
	if got := ppp.CountryCount(); got != 261 {
		t.Fatalf("CountryCount() = %d, want 261", got)
	}

	entries := ppp.AllPPPEntries()
	if len(entries) != 192 {
		t.Fatalf("len(AllPPPEntries()) = %d, want 192", len(entries))
	}
	for i, e := range entries {
		if len(e.Code) != 2 {
			t.Errorf("PPP entry %d has invalid code %q", i, e.Code)
		}
		if e.Name == "" || e.Flag == "" {
			t.Errorf("PPP entry %q missing name=%q or flag=%q", e.Code, e.Name, e.Flag)
		}
		if e.PPPFactor <= 0 || math.IsNaN(e.PPPFactor) || math.IsInf(e.PPPFactor, 0) {
			t.Errorf("PPP entry %q has invalid PPPFactor=%v", e.Code, e.PPPFactor)
		}
		if i > 0 && entries[i-1].Code >= e.Code {
			t.Errorf("AllPPPEntries not strictly sorted at %d: %q >= %q", i, entries[i-1].Code, e.Code)
		}
	}

	// Mutating returned slices must not corrupt internal datasets.
	entries[0].Name = "CORRUPTED"
	if e, ok := ppp.LookupPPP(entries[0].Code); !ok || e.Name == "CORRUPTED" {
		t.Fatalf("AllPPPEntries mutation leaked into internal table")
	}

	countries := ppp.AllCountries()
	if len(countries) != 261 {
		t.Fatalf("len(AllCountries()) = %d, want 261", len(countries))
	}
	seen := make(map[string]bool, len(countries))
	for _, c := range countries {
		if c.Code == "" || c.Name == "" || c.Emoji == "" {
			t.Errorf("invalid country entry: %+v", c)
		}
		if seen[c.Code] {
			t.Errorf("duplicate country code %q", c.Code)
		}
		seen[c.Code] = true
	}
	countries[0].Name = "CORRUPTED"
	if c, ok := ppp.FindCountry(countries[0].Code); !ok || c.Name == "CORRUPTED" {
		t.Fatalf("AllCountries mutation leaked into internal catalog")
	}

	// Subdivisions in 261 catalog + standard ISO entries
	if c, ok := ppp.FindCountry("england"); !ok || c.Name != "England" || c.Emoji == "" {
		t.Fatalf("FindCountry(england) = (%+v, %v)", c, ok)
	}
	if c, ok := ppp.FindCountry("IN"); !ok || c.Name != "India" || c.Emoji != "🇮🇳" {
		t.Fatalf("FindCountry(IN) = (%+v, %v)", c, ok)
	}
	if e, ok := ppp.LookupPPP("in"); !ok || e.Code != "IN" || e.Name != "India" || e.Flag != "🇮🇳" {
		t.Fatalf("LookupPPP(in) = (%+v, %v)", e, ok)
	}
	if got := ppp.CountryFlag("US"); got != "🇺🇸" {
		t.Fatalf("CountryFlag(US) = %q, want 🇺🇸", got)
	}
	if got := ppp.CountryName("PL"); got != "Poland" {
		t.Fatalf("CountryName(PL) = %q, want Poland", got)
	}

	// Sentinels and malformed codes rejected
	for _, bad := range []string{"", " ", "X", "USA", "12", "XX", "xx", "T1", "ZZ", "A1", "A2", "O1", "IN;"} {
		if got := ppp.NormalizeCountryCode(bad); got != "" {
			t.Errorf("NormalizeCountryCode(%q) = %q, want empty", bad, got)
		}
		if got := ppp.CountryCodeToFlag(bad); got != "" {
			t.Errorf("CountryCodeToFlag(%q) = %q, want empty", bad, got)
		}
	}
}

func TestFactorAndRegionalDiscountCalculation(t *testing.T) {
	t.Parallel()

	// Exact sizzy-portal formula vectors
	cases := []struct {
		factor float64
		want   int
	}{
		{1.0, 0},
		{0.8, 0},
		{0.75, 0},
		{0.5, 29},
		{0.0, 57},
		{-0.5, 0},
		{math.NaN(), 0},
		{math.Inf(1), 0},
		{math.Inf(-1), 0},
	}
	for _, tc := range cases {
		if got := ppp.FactorToDiscount(tc.factor); got != tc.want {
			t.Errorf("FactorToDiscount(%v) = %d, want %d", tc.factor, got, tc.want)
		}
	}

	if got := ppp.DiscountForCountry("US"); got != 0 {
		t.Fatalf("US discount = %d, want 0", got)
	}
	if got := ppp.DiscountForCountry("CH"); got != 0 {
		t.Fatalf("CH discount = %d, want 0", got)
	}
	if got := ppp.DiscountForCountry(""); got != 0 {
		t.Fatalf("empty country discount = %d, want 0", got)
	}
	// India factor ~0.2476 -> (100 - 25)/1.75 = 42.857 -> 43
	if got := ppp.DiscountForCountry("IN"); got != 43 {
		t.Fatalf("IN factor discount = %d, want 43", got)
	}
	// Brazil factor ~0.3681 -> (100 - 37)/1.75 = 36
	if got := ppp.DiscountForCountry("BR"); got != 36 {
		t.Fatalf("BR factor discount = %d, want 36", got)
	}
	// Poland factor ~0.4691 -> (100 - 47)/1.75 = 30.285 -> 30
	if got := ppp.DiscountForCountry("PL"); got != 30 {
		t.Fatalf("PL factor discount = %d, want 30", got)
	}

	// Custom formula options
	custom := ppp.FactorToDiscountWithOptions(0.2, ppp.FormulaOptions{
		MaxDiscount:      40,
		MinDiscount:      10,
		NoDiscountFactor: 0.8,
		Divisor:          1.5,
	})
	if custom != 40 {
		t.Fatalf("custom capped discount = %d, want 40", custom)
	}
	belowMin := ppp.FactorToDiscountWithOptions(0.72, ppp.FormulaOptions{
		MinDiscount:      20,
		NoDiscountFactor: 0.8,
		Divisor:          1.75,
	})
	if belowMin != 0 {
		t.Fatalf("below MinDiscount = %d, want 0", belowMin)
	}

	// Regional discrete tiers (from releaseflow)
	regionalCases := map[string]int{
		"IN": 60, "TR": 60, "EG": 60, "PK": 60,
		"PL": 50, "RO": 50, "UA": 50, "VN": 50, "ZA": 50,
		"BR": 40, "MX": 40, "AR": 40, "CN": 40, "PT": 40, "GR": 40,
		"US": 0, "GB": 0, "DE": 0, "CH": 0, "XX": 0, "": 0,
	}
	for code, want := range regionalCases {
		if got := ppp.RegionalTierDiscount(code); got != want {
			t.Errorf("RegionalTierDiscount(%q) = %d, want %d", code, got, want)
		}
	}
}

func TestPolarDiscountSnappingAndResolution(t *testing.T) {
	t.Parallel()

	// Default Polar 5% buckets (15..60; <15 -> 0)
	polarCases := []struct {
		raw  int
		want int
	}{
		{-10, 0},
		{0, 0},
		{10, 0},
		{12, 0},
		{13, 15},
		{15, 15},
		{17, 15},
		{18, 20},
		{29, 30},
		{43, 45},
		{58, 60},
		{60, 60},
		{65, 60},
		{99, 60},
	}
	for _, tc := range polarCases {
		if got := ppp.SnapDiscountForPolar(tc.raw); got != tc.want {
			t.Errorf("SnapDiscountForPolar(%d) = %d, want %d", tc.raw, got, tc.want)
		}
	}

	// Explicit custom tiers with Nearest / Floor / Ceil and Min/Max clamps
	tiers := []int{60, 10, 40, 20, 30, 50, 20} // unsorted + duplicate
	if got := ppp.SnapDiscount(4, ppp.SnapOptions{Tiers: tiers}); got != 0 {
		t.Fatalf("SnapDiscount(4, 10..60) = %d, want 0", got)
	}
	if got := ppp.SnapDiscount(5, ppp.SnapOptions{Tiers: tiers}); got != 10 {
		t.Fatalf("SnapDiscount(5, 10..60) = %d, want 10 (tie rounds up)", got)
	}
	if got := ppp.SnapDiscount(25, ppp.SnapOptions{Tiers: tiers}); got != 30 {
		t.Fatalf("SnapDiscount(25, 10..60) = %d, want 30 (tie rounds up)", got)
	}
	if got := ppp.SnapDiscount(25, ppp.SnapOptions{Tiers: tiers, Mode: ppp.SnapFloor}); got != 20 {
		t.Fatalf("SnapFloor(25, 10..60) = %d, want 20", got)
	}
	if got := ppp.SnapDiscount(21, ppp.SnapOptions{Tiers: tiers, Mode: ppp.SnapCeil}); got != 30 {
		t.Fatalf("SnapCeil(21, 10..60) = %d, want 30", got)
	}
	if got := ppp.SnapDiscount(12, ppp.SnapOptions{Tiers: tiers, Min: 20}); got != 0 {
		t.Fatalf("SnapDiscount(12, min=20) = %d, want 0", got)
	}
	if got := ppp.SnapDiscount(58, ppp.SnapOptions{Tiers: tiers, Max: 45}); got != 40 {
		t.Fatalf("SnapDiscount(58, max=45) = %d, want 40 (highest tier <= max)", got)
	}

	// Step modes (Floor / Ceil)
	if got := ppp.SnapDiscount(29, ppp.SnapOptions{Step: 10, Mode: ppp.SnapFloor}); got != 20 {
		t.Fatalf("step floor 29 -> %d, want 20", got)
	}
	if got := ppp.SnapDiscount(21, ppp.SnapOptions{Step: 10, Mode: ppp.SnapCeil}); got != 30 {
		t.Fatalf("step ceil 21 -> %d, want 30", got)
	}

	// ParseDiscountIDs & ResolvePolarDiscount
	ids := ppp.ParseDiscountIDs(`{"15":" disc_15 ","30":"disc_30","45":"disc_45","60":"disc_60","bad":"  "}`)
	if len(ids) != 4 || ids["15"] != "disc_15" {
		t.Fatalf("ParseDiscountIDs = %+v", ids)
	}
	if empty := ppp.ParseDiscountIDs("{invalid"); len(empty) != 0 {
		t.Fatalf("invalid JSON should yield empty map, got %+v", empty)
	}

	// Exact Polar bucket hit (43 -> 45 -> disc_45)
	res := ppp.ResolvePolarDiscount(43, ids)
	if res.DiscountID != "disc_45" || res.Percent != 45 || res.RawPercent != 43 {
		t.Fatalf("ResolvePolarDiscount(43) = %+v", res)
	}
	// Unconfigured bucket (36 -> 35 -> not in map -> zero)
	miss := ppp.ResolvePolarDiscount(36, ids)
	if miss.DiscountID != "" || miss.Percent != 0 {
		t.Fatalf("expected unmapped bucket 35 to yield zero, got %+v", miss)
	}
	// ResolveNearestConfiguredDiscount snaps 36 -> nearest available key (30 vs 45 -> 30)
	near := ppp.ResolveNearestConfiguredDiscount(36, ids)
	if near.DiscountID != "disc_30" || near.Percent != 30 {
		t.Fatalf("ResolveNearestConfiguredDiscount(36) = %+v", near)
	}
}

func TestCharmPricingVolumeAndCheckoutResolution(t *testing.T) {
	t.Parallel()

	// Whole-dollar charm pricing (exact releaseflow vectors)
	charmCases := []struct {
		base int
		disc int
		want int
	}{
		{2900, 60, 1100},  // floor(29 * 0.40) = 11 -> $11
		{5000, 50, 2500},  // $25
		{5000, 60, 1900},  // $20 -> charm $19
		{10000, 50, 4900}, // $50 -> charm $49
		{2000, 50, 900},   // $10 -> charm $9
		{800, 60, 500},    // $3.20 -> $5 floor
		{400, 50, 400},    // already <= floor -> unchanged
		{2900, 0, 2900},   // 0% -> unchanged
		{2900, 100, 500},  // 100% -> floor
		{-100, 50, 0},     // negative -> 0
	}
	for _, tc := range charmCases {
		if got := ppp.CalculateCharmCents(tc.base, tc.disc); got != tc.want {
			t.Errorf("CalculateCharmCents(%d, %d) = %d, want %d", tc.base, tc.disc, got, tc.want)
		}
	}

	// Custom floor
	if got := ppp.CalculateCharmCents(1500, 60, 900); got != 900 {
		t.Fatalf("CalculateCharmCents with $9 floor = %d, want 900", got)
	}

	// .99 psychological rounding vectors
	dot99Round := []struct {
		raw  int
		want int
	}{
		{2000, 1999},
		{1999, 1999},
		{1950, 1999},
		{1948, 1899},
		{1420, 1399},
		{1480, 1499},
		{500, 499},
		{100, 99},
		{50, 99},
	}
	for _, tc := range dot99Round {
		if got := ppp.CharmRound99Cents(tc.raw); got != tc.want {
			t.Errorf("CharmRound99Cents(%d) = %d, want %d", tc.raw, got, tc.want)
		}
	}

	if got := ppp.CalculateCharm99Cents(5000, 60); got != 1999 {
		t.Fatalf("CalculateCharm99Cents(5000, 60) = %d, want 1999", got)
	}
	if got := ppp.CalculateCharm99Cents(10000, 50); got != 4999 {
		t.Fatalf("CalculateCharm99Cents(10000, 50) = %d, want 4999", got)
	}
	if got := ppp.CalculateCharm99Cents(800, 60); got != 500 {
		t.Fatalf("CalculateCharm99Cents(800, 60) = %d, want 500 floor", got)
	}
	if got := ppp.CharmRoundWholeDollarCents(2099); got != 1900 {
		t.Fatalf("CharmRoundWholeDollarCents(2099) = %d, want 1900", got)
	}

	// USD formatting
	if ppp.FormatUSD(1900) != "$19" || ppp.FormatUSD(1999) != "$19.99" || ppp.FormatUSD(-500) != "-$5" {
		t.Fatalf("unexpected FormatUSD outputs: %q %q %q", ppp.FormatUSD(1900), ppp.FormatUSD(1999), ppp.FormatUSD(-500))
	}

	// Volume seat-tier + PPP pricing (exact sizzy-portal vector)
	price := ppp.CalculatePrice(ppp.PriceInput{
		BaseUnitAmount:  15.0,
		Cadence:         "monthly",
		CadenceLabel:    "per month",
		Seats:           10,
		CountryDiscount: 30,
	})
	if price.SeatDiscount != 10 || price.Amount != 94.5 || price.UnitAmount != 9.45 || price.PriceWithoutDiscount != 150 {
		t.Fatalf("unexpected CalculatePrice: %+v", price)
	}

	// Checkout resolution (non-stacking promos, recurring guard, charm styles)
	base := 5000
	res := ppp.ResolveCheckout(ppp.CheckoutRequest{
		CountryCode:     "in",
		BaseAmountCents: &base,
		Currency:        "usd",
		Strategy:        ppp.StrategyRegionalTiers,
	})
	if !res.PPPApplied || res.DiscountPercent != 60 || res.PPPAmountCents == nil || *res.PPPAmountCents != 1900 || res.AllowDiscountCodes {
		t.Fatalf("unexpected ResolveCheckout(IN): %+v", res)
	}

	res99 := ppp.ResolveCheckout(ppp.CheckoutRequest{
		CountryCode:     "IN",
		BaseAmountCents: &base,
		Currency:        "USD",
		Strategy:        ppp.StrategyRegionalTiers,
		CharmStyle:      ppp.CharmDot99,
	})
	if !res99.PPPApplied || res99.PPPAmountCents == nil || *res99.PPPAmountCents != 1999 {
		t.Fatalf("unexpected ResolveCheckout(IN, dot99): %+v", res99)
	}

	// Promo code disables PPP completely
	resPromo := ppp.ResolveCheckout(ppp.CheckoutRequest{
		CountryCode:         "IN",
		BaseAmountCents:     &base,
		Currency:            "usd",
		Strategy:            ppp.StrategyRegionalTiers,
		RequestedDiscountID: "disc_bf2026",
	})
	if resPromo.PPPApplied || !resPromo.AllowDiscountCodes || resPromo.EffectiveDiscountID == nil || *resPromo.EffectiveDiscountID != "disc_bf2026" {
		t.Fatalf("promo discount must disable PPP: %+v", resPromo)
	}

	// Recurring blocked by default
	resRec := ppp.ResolveCheckout(ppp.CheckoutRequest{
		CountryCode:     "IN",
		BaseAmountCents: &base,
		Currency:        "usd",
		IsRecurring:     true,
		Strategy:        ppp.StrategyRegionalTiers,
	})
	if resRec.PPPApplied {
		t.Fatalf("expected recurring blocked by default: %+v", resRec)
	}
}

func TestGeoHeaderResolutionAndQueryOverride(t *testing.T) {
	t.Parallel()

	// Priority: CF-IPCountry > X-Vercel-IP-Country > X-Country-Code
	req := httptest.NewRequest(http.MethodGet, "/api/ppp?country=BR", nil)
	req.Header.Set("CF-IPCountry", "in")
	req.Header.Set("X-Vercel-IP-Country", "PL")
	req.Header.Set("X-Country-Code", "MX")

	// Query override disabled -> CF-IPCountry wins
	res := ppp.ResolveCountry(req, ppp.GeoConfig{AllowQueryOverride: false})
	if !res.Valid || res.Code != "IN" || res.Source != "header:CF-IPCountry" {
		t.Fatalf("expected CF-IPCountry IN, got %+v", res)
	}

	// Query override enabled -> ?country=BR wins
	resOverride := ppp.ResolveCountry(req, ppp.GeoConfig{AllowQueryOverride: true})
	if !resOverride.Valid || resOverride.Code != "BR" || resOverride.Source != "query:country" {
		t.Fatalf("expected query:country BR, got %+v", resOverride)
	}

	// ?overrideCountry= works too
	reqAlt := httptest.NewRequest(http.MethodGet, "/api/ppp?overrideCountry=pl", nil)
	if got := ppp.DetectCountry(reqAlt, ppp.GeoConfig{AllowQueryOverride: true}); got != "PL" {
		t.Fatalf("expected overrideCountry PL, got %q", got)
	}

	// Unknown/VPN/Tor sentinels fall through to next valid header
	reqSentinel := httptest.NewRequest(http.MethodGet, "/api/ppp", nil)
	reqSentinel.Header.Set("CF-IPCountry", "XX")
	reqSentinel.Header.Set("X-Vercel-IP-Country", "T1")
	reqSentinel.Header.Set("X-Country-Code", "tr, us")
	resFallthrough := ppp.ResolveCountry(reqSentinel, ppp.GeoConfig{})
	if !resFallthrough.Valid || resFallthrough.Code != "TR" || resFallthrough.Source != "header:X-Country-Code" {
		t.Fatalf("expected sentinel fallthrough to TR, got %+v", resFallthrough)
	}

	// All invalid -> DefaultCountry fallback
	reqBad := httptest.NewRequest(http.MethodGet, "/api/ppp?country=XX", nil)
	reqBad.Header.Set("CF-IPCountry", "T1")
	resDef := ppp.ResolveCountry(reqBad, ppp.GeoConfig{AllowQueryOverride: true, DefaultCountry: "us"})
	if !resDef.Valid || resDef.Code != "US" || resDef.Source != "default" {
		t.Fatalf("expected default US, got %+v", resDef)
	}
}

func TestCORSHTTPHandlerAndWebHandler(t *testing.T) {
	t.Parallel()

	cfg := ppp.Config{
		Enabled:          true,
		Strategy:         ppp.StrategyFactor,
		SnapPolar:        true,
		PolarDiscountIDs: ppp.ParseDiscountIDs(`{"30":"disc_30","45":"disc_45","60":"disc_60"}`),
		ExposeDiscountID: false,
		Geo: ppp.GeoConfig{
			AllowQueryOverride: true,
		},
		CORS: ppp.CORSConfig{
			AllowedOrigins:      []string{"https://sizzy.co", "https://www.sizzy.co"},
			AllowLocalhostInDev: true,
			DevMode:             false, // strict production
			MaxAgeSeconds:       600,
		},
	}

	httpHandler := ppp.NewHTTPHandler(cfg)
	webHandler := ppp.NewWebHandler(cfg)

	runBoth := func(req *http.Request) (*httptest.ResponseRecorder, *httptest.ResponseRecorder) {
		recHTTP := httptest.NewRecorder()
		httpHandler.ServeHTTP(recHTTP, req.Clone(req.Context()))

		// Execute web.Handler through a real Laravel Router
		rtr := routing.New()
		rtr.Match([]string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPost}, "/api/ppp", webHandler)
		h, err := rtr.Handler()
		if err != nil {
			t.Fatalf("router.Handler: %v", err)
		}
		webResp := h(web.NewRequest(req.Clone(req.Context())))
		recWeb := httptest.NewRecorder()
		for k, vals := range webResp.Header {
			for _, v := range vals {
				recWeb.Header().Add(k, v)
			}
		}
		status := webResp.Status
		if status == 0 {
			status = http.StatusOK
		}
		recWeb.WriteHeader(status)
		_, _ = recWeb.Write(webResp.Body)
		return recHTTP, recWeb
	}

	// 1. Allowlisted origin + CF-IPCountry: IN (raw 43 -> snapped 45 -> disc_45, discountId NOT exposed)
	reqAllowed := httptest.NewRequest(http.MethodGet, "/api/ppp", nil)
	reqAllowed.Header.Set("Origin", "https://sizzy.co")
	reqAllowed.Header.Set("CF-IPCountry", "IN")
	recHTTP, recWeb := runBoth(reqAllowed)
	for label, rec := range map[string]*httptest.ResponseRecorder{"http": recHTTP, "web": recWeb} {
		if rec.Code != http.StatusOK {
			t.Fatalf("[%s] status = %d, want 200", label, rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://sizzy.co" {
			t.Fatalf("[%s] ACAO = %q, want https://sizzy.co", label, got)
		}
		vary := strings.ToLower(rec.Header().Get("Vary"))
		if !strings.Contains(vary, "origin") || !strings.Contains(vary, "cf-ipcountry") {
			t.Fatalf("[%s] Vary = %q missing Origin/CF-IPCountry", label, vary)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "private, no-store" {
			t.Fatalf("[%s] Cache-Control = %q", label, cc)
		}
		var body ppp.Response
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("[%s] invalid JSON: %v (%s)", label, err, rec.Body.String())
		}
		if body.CountryCode != "IN" || body.CountryName != "India" || body.Flag != "🇮🇳" || body.Discount != 45 || body.DiscountID != "" {
			t.Fatalf("[%s] unexpected payload: %+v", label, body)
		}
	}

	// 2. Blocked / untrusted origin & localhost in prod -> NO ACAO
	for _, origin := range []string{"https://evil.example", "http://localhost:3000", "https://sizzy.co.evil.example"} {
		reqBlocked := httptest.NewRequest(http.MethodGet, "/api/ppp?country=PL", nil)
		reqBlocked.Header.Set("Origin", origin)
		rH, rW := runBoth(reqBlocked)
		for label, rec := range map[string]*httptest.ResponseRecorder{"http": rH, "web": rW} {
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("[%s] blocked origin %q leaked ACAO=%q", label, origin, got)
			}
			if !strings.Contains(strings.ToLower(rec.Header().Get("Vary")), "origin") {
				t.Errorf("[%s] blocked origin %q missing Vary: Origin", label, origin)
			}
		}
	}

	// 3. OPTIONS preflight -> 204 No Content + CORS headers for allowed origin, no ACAO for blocked
	reqOpt := httptest.NewRequest(http.MethodOptions, "/api/ppp", nil)
	reqOpt.Header.Set("Origin", "https://www.sizzy.co")
	rOH, rOW := runBoth(reqOpt)
	for label, rec := range map[string]*httptest.ResponseRecorder{"http": rOH, "web": rOW} {
		if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Fatalf("[%s] OPTIONS status=%d body=%q", label, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "https://www.sizzy.co" {
			t.Fatalf("[%s] OPTIONS ACAO=%q", label, rec.Header().Get("Access-Control-Allow-Origin"))
		}
		if !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "OPTIONS") {
			t.Fatalf("[%s] OPTIONS methods=%q", label, rec.Header().Get("Access-Control-Allow-Methods"))
		}
		if rec.Header().Get("Access-Control-Max-Age") != "600" {
			t.Fatalf("[%s] OPTIONS max-age=%q", label, rec.Header().Get("Access-Control-Max-Age"))
		}
	}

	// 4. HEAD returns 200 with empty body
	reqHead := httptest.NewRequest(http.MethodHead, "/api/ppp", nil)
	reqHead.Header.Set("CF-IPCountry", "IN")
	rHH, rHW := runBoth(reqHead)
	for label, rec := range map[string]*httptest.ResponseRecorder{"http": rHH, "web": rHW} {
		if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
			t.Fatalf("[%s] HEAD status=%d len=%d", label, rec.Code, rec.Body.Len())
		}
	}

	// 5. POST returns 405 Method Not Allowed
	reqPost := httptest.NewRequest(http.MethodPost, "/api/ppp", nil)
	rPH, rPW := runBoth(reqPost)
	for label, rec := range map[string]*httptest.ResponseRecorder{"http": rPH, "web": rPW} {
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") == "" {
			t.Fatalf("[%s] POST status=%d allow=%q", label, rec.Code, rec.Header().Get("Allow"))
		}
	}

	// 6. Wildcard "*" must NEVER emit Access-Control-Allow-Credentials
	wildHandler := ppp.NewHTTPHandler(ppp.Config{
		CORS: ppp.CORSConfig{
			AllowedOrigins:   []string{"*"},
			AllowCredentials: true,
		},
	})
	recWild := httptest.NewRecorder()
	reqWild := httptest.NewRequest(http.MethodGet, "/api/ppp", nil)
	reqWild.Header.Set("Origin", "https://anywhere.example")
	wildHandler.ServeHTTP(recWild, reqWild)
	if recWild.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("expected wildcard ACAO, got %q", recWild.Header().Get("Access-Control-Allow-Origin"))
	}
	if recWild.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("wildcard ACAO must never send Access-Control-Allow-Credentials")
	}

	// 7. Localhost allowed in DevMode, invalid ports rejected
	devCORS := ppp.CORSConfig{AllowLocalhostInDev: true, DevMode: true}
	if devCORS.ResolveOrigin("http://localhost:3000") != "http://localhost:3000" {
		t.Fatal("expected localhost:3000 allowed in dev")
	}
	if devCORS.ResolveOrigin("http://127.0.0.1:5173") != "http://127.0.0.1:5173" {
		t.Fatal("expected 127.0.0.1:5173 allowed in dev")
	}
	if devCORS.ResolveOrigin("http://localhost:0") != "" || devCORS.ResolveOrigin("http://localhost:99999") != "" {
		t.Fatal("invalid localhost ports must be rejected")
	}
}

func TestLaravelPackageRegistrationAndFromContext(t *testing.T) {
	t.Parallel()

	env := config.NewEnv(map[string]string{
		"APP_ENV":                "production",
		"APP_KEY":                "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"SESSION_DRIVER":         "memory",
		"CACHE_STORE":            "memory",
		"PPP_ALLOWED_ORIGINS":    "https://sizzy.co,https://portal.sizzy.co",
		"POLAR_PPP_DISCOUNT_IDS": `{"30":"disc_30","45":"disc_45","60":"disc_60"}`,
	})

	app, err := laravel.New(laravel.Options{
		Env:    env,
		Config: config.FromEnv(env),
		Packages: []laravel.Package{
			ppp.New(func(cfg *ppp.Config) {
				cfg.ExposeDiscountID = true
				cfg.IncludeRawDiscount = true
			}),
		},
		Routes: laravel.Routes{
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Get("/internal/ppp-check", func(r *web.Request) *web.Response {
					pkg := ppp.From(r.Context())
					if pkg == nil {
						return web.Abort(http.StatusInternalServerError)
					}
					resolved := pkg.ResolvePolarDiscount("IN")
					return web.JSON(map[string]any{
						"discount":   pkg.DiscountForCountry("IN"),
						"discountId": resolved.DiscountID,
					})
				})
			},
		},
	})
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	defer app.Close()

	// Auto-mounted GET /api/ppp
	req := httptest.NewRequest(http.MethodGet, "http://localhost/api/ppp?country=BR", nil)
	req.Header.Set("Origin", "https://sizzy.co")
	req.Header.Set("CF-IPCountry", "IN")
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/ppp status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "https://sizzy.co" {
		t.Fatalf("ACAO=%q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
	var resp ppp.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	// In production, ?country=BR query override is OFF by default, so CF-IPCountry=IN wins!
	if resp.CountryCode != "IN" || resp.Discount != 45 || resp.RawDiscount != 43 || resp.DiscountID != "disc_45" {
		t.Fatalf("unexpected Laravel /api/ppp response: %+v", resp)
	}

	// Auto-mounted OPTIONS /api/ppp
	optReq := httptest.NewRequest(http.MethodOptions, "http://localhost/api/ppp", nil)
	optReq.Header.Set("Origin", "https://portal.sizzy.co")
	optRec := httptest.NewRecorder()
	app.ServeHTTP(optRec, optReq)
	if optRec.Code != http.StatusNoContent || optRec.Header().Get("Access-Control-Allow-Origin") != "https://portal.sizzy.co" {
		t.Fatalf("OPTIONS /api/ppp status=%d ACAO=%q", optRec.Code, optRec.Header().Get("Access-Control-Allow-Origin"))
	}

	// Service retrieval via ppp.From(ctx)
	svcRec := httptest.NewRecorder()
	app.ServeHTTP(svcRec, httptest.NewRequest(http.MethodGet, "http://localhost/internal/ppp-check", nil))
	if svcRec.Code != http.StatusOK || !strings.Contains(svcRec.Body.String(), `"disc_45"`) {
		t.Fatalf("ppp.From(ctx) route failed: %d %s", svcRec.Code, svcRec.Body.String())
	}

	// Validation error on bad route path
	badEnv := config.NewEnv(map[string]string{
		"APP_ENV":        "testing",
		"APP_KEY":        "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"SESSION_DRIVER": "memory",
		"CACHE_STORE":    "memory",
		"PPP_ROUTE_PATH": "missing-leading-slash",
	})
	if _, err := laravel.New(laravel.Options{
		Env:      badEnv,
		Config:   config.FromEnv(badEnv),
		Packages: []laravel.Package{ppp.New()},
	}); err == nil {
		t.Fatal("expected error for invalid PPP_ROUTE_PATH")
	}

	// Validation error on bad strategy
	badStrategyEnv := config.NewEnv(map[string]string{
		"APP_ENV":        "testing",
		"APP_KEY":        "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"SESSION_DRIVER": "memory",
		"CACHE_STORE":    "memory",
		"PPP_STRATEGY":   "bogus",
	})
	if _, err := laravel.New(laravel.Options{
		Env:      badStrategyEnv,
		Config:   config.FromEnv(badStrategyEnv),
		Packages: []laravel.Package{ppp.New()},
	}); err == nil {
		t.Fatal("expected error for invalid PPP_STRATEGY")
	}

	// PPP_STRATEGY=tiers + PPP_DEFAULT_COUNTRY + HEAD /api/ppp through Laravel kernel
	tiersEnv := config.NewEnv(map[string]string{
		"APP_ENV":             "testing",
		"APP_KEY":             "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"SESSION_DRIVER":      "memory",
		"CACHE_STORE":         "memory",
		"PPP_STRATEGY":        "tiers",
		"PPP_DEFAULT_COUNTRY": "US",
		"PPP_ROUTE_PATH":      "/v1/ppp",
	})
	tiersApp, err := laravel.New(laravel.Options{
		Env:      tiersEnv,
		Config:   config.FromEnv(tiersEnv),
		Packages: []laravel.Package{ppp.New()},
	})
	if err != nil {
		t.Fatalf("laravel.New(tiers): %v", err)
	}
	defer tiersApp.Close()

	recTier := httptest.NewRecorder()
	reqTier := httptest.NewRequest(http.MethodGet, "http://localhost/v1/ppp", nil)
	reqTier.Header.Set("X-Vercel-IP-Country", "IN")
	tiersApp.ServeHTTP(recTier, reqTier)
	if recTier.Code != http.StatusOK || !strings.Contains(recTier.Body.String(), `"discount":60`) {
		t.Fatalf("tiers /v1/ppp got %d %s", recTier.Code, recTier.Body.String())
	}

	recHead := httptest.NewRecorder()
	tiersApp.ServeHTTP(recHead, httptest.NewRequest(http.MethodHead, "http://localhost/v1/ppp", nil))
	if recHead.Code != http.StatusOK || recHead.Body.Len() != 0 {
		t.Fatalf("HEAD /v1/ppp got %d len=%d", recHead.Code, recHead.Body.Len())
	}

	// PPP_MOUNT_ROUTE=false does not mount /api/ppp
	noMountEnv := config.NewEnv(map[string]string{
		"APP_ENV":         "testing",
		"APP_KEY":         "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"SESSION_DRIVER":  "memory",
		"CACHE_STORE":     "memory",
		"PPP_MOUNT_ROUTE": "false",
	})
	noMountApp, err := laravel.New(laravel.Options{
		Env:      noMountEnv,
		Config:   config.FromEnv(noMountEnv),
		Packages: []laravel.Package{ppp.New()},
	})
	if err != nil {
		t.Fatalf("laravel.New(noMount): %v", err)
	}
	defer noMountApp.Close()

	rec404 := httptest.NewRecorder()
	noMountApp.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "http://localhost/api/ppp", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when PPP_MOUNT_ROUTE=false, got %d", rec404.Code)
	}
}

func TestConcurrencyRaceSafety(t *testing.T) {
	t.Parallel()

	env := config.NewEnv(map[string]string{
		"APP_ENV":                "local",
		"APP_KEY":                "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"SESSION_DRIVER":         "memory",
		"CACHE_STORE":            "memory",
		"PPP_ALLOWED_ORIGINS":    "https://sizzy.co",
		"POLAR_PPP_DISCOUNT_IDS": `{"15":"d15","30":"d30","45":"d45","60":"d60"}`,
	})
	app, err := laravel.New(laravel.Options{
		Env:      env,
		Config:   config.FromEnv(env),
		Packages: []laravel.Package{ppp.New()},
	})
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	defer app.Close()

	httpH := ppp.NewHTTPHandler(ppp.Config{
		CORS: ppp.CORSConfig{AllowedOrigins: []string{"https://sizzy.co"}},
		Geo:  ppp.GeoConfig{AllowQueryOverride: true},
	})

	codes := []string{"IN", "PL", "BR", "US", "DE", "TR", "VN", "XX", "T1", "ENGLAND"}
	var wg sync.WaitGroup
	for i := 0; i < 48; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			code := codes[idx%len(codes)]
			_ = ppp.AllPPPEntries()
			_ = ppp.AllCountries()
			_ = ppp.DiscountForCountry(code)
			_ = ppp.RegionalTierDiscount(code)
			_ = ppp.CountryFlag(code)
			_ = ppp.CountryName(code)
			_ = ppp.CalculateCharmCents(2900, 60)
			_ = ppp.CalculateCharm99Cents(2900, 60)

			req := httptest.NewRequest(http.MethodGet, "http://localhost/api/ppp?country="+code, nil)
			req.Header.Set("Origin", "https://sizzy.co")
			req.Header.Set("CF-IPCountry", code)

			rec1 := httptest.NewRecorder()
			httpH.ServeHTTP(rec1, req)
			if rec1.Code != http.StatusOK {
				t.Errorf("httpHandler(%s) = %d", code, rec1.Code)
			}

			rec2 := httptest.NewRecorder()
			app.ServeHTTP(rec2, req.Clone(req.Context()))
			if rec2.Code != http.StatusOK {
				t.Errorf("laravel app(%s) = %d", code, rec2.Code)
			}
		}(i)
	}
	wg.Wait()
}
