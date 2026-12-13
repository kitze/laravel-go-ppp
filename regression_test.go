package ppp_test

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/kitze/laravel-go-ppp"
)

func TestCharmCentsAndCheckoutExactIntegerRounding(t *testing.T) {
	t.Parallel()

	if got := ppp.CalculateCharmCents(10000, 43); got != 5700 {
		t.Fatalf("CalculateCharmCents(10000, 43) = %d, want 5700", got)
	}
	if got := ppp.CalculateCharmCents(10000, 71); got != 2900 {
		t.Fatalf("CalculateCharmCents(10000, 71) = %d, want 2900", got)
	}

	base := 10000
	res := ppp.ResolveCheckout(ppp.CheckoutRequest{
		CountryCode:     "IN",
		BaseAmountCents: &base,
		Currency:        "usd",
		Strategy:        ppp.StrategyFactor,
	})
	if !res.PPPApplied || res.DiscountPercent != 43 || res.PPPAmountCents == nil || *res.PPPAmountCents != 5700 {
		t.Fatalf("ResolveCheckout($100, IN) = %+v, want PPPAmountCents=5700", res)
	}
}

func TestCalculatePriceExactHalfCentRoundingAndSeatTiers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		in         ppp.PriceInput
		wantAmount float64
		wantSeat   int
	}{
		{
			name:       "8.50_29pct_half_cent",
			in:         ppp.PriceInput{BaseUnitAmount: 8.50, Seats: 1, CountryDiscount: 29},
			wantAmount: 6.03,
		},
		{
			name:       "1.00_50pct_exact",
			in:         ppp.PriceInput{BaseUnitAmount: 1.00, Seats: 1, CountryDiscount: 50},
			wantAmount: 0.50,
		},
		{
			name:       "0.05_50pct_half_cent_up",
			in:         ppp.PriceInput{BaseUnitAmount: 0.05, Seats: 1, CountryDiscount: 50},
			wantAmount: 0.02, // discount = round(2.5) = 3c, net = 2c
		},
		{
			name: "negative_seat_discount_clamped_to_0",
			in: ppp.PriceInput{
				BaseUnitAmount: 100.0,
				Seats:          5,
				SeatTiers:      []ppp.SeatTier{{Min: 1, Max: 10, Discount: -20}},
			},
			wantAmount: 500.0,
			wantSeat:   0,
		},
		{
			name: "over_100_seat_discount_clamped_to_99",
			in: ppp.PriceInput{
				BaseUnitAmount: 100.0,
				Seats:          1,
				SeatTiers:      []ppp.SeatTier{{Min: 1, Max: 10, Discount: 150}},
			},
			wantAmount: 1.0,
			wantSeat:   99,
		},
		{
			name: "reversed_tier_ignored",
			in: ppp.PriceInput{
				BaseUnitAmount: 100.0,
				Seats:          5,
				SeatTiers:      []ppp.SeatTier{{Min: 10, Max: 2, Discount: 25}},
			},
			wantAmount: 500.0,
			wantSeat:   0,
		},
		{
			name: "valid_boundary_99_seat_discount",
			in: ppp.PriceInput{
				BaseUnitAmount: 100.0,
				Seats:          1,
				SeatTiers:      []ppp.SeatTier{{Min: 1, Max: 1, Discount: 99}},
			},
			wantAmount: 1.0,
			wantSeat:   99,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ppp.CalculatePrice(tc.in)
			if got.Amount != tc.wantAmount {
				t.Errorf("Amount = %v, want %v (full: %+v)", got.Amount, tc.wantAmount, got)
			}
			if got.SeatDiscount != tc.wantSeat {
				t.Errorf("SeatDiscount = %d, want %d", got.SeatDiscount, tc.wantSeat)
			}
		})
	}
}

func TestSnapDiscountUpperBoundAndOverflowSafety(t *testing.T) {
	t.Parallel()

	modes := []ppp.SnapMode{ppp.SnapNearest, ppp.SnapFloor, ppp.SnapCeil}
	for _, mode := range modes {
		for _, tc := range []struct {
			raw  int
			opts ppp.SnapOptions
			want int
		}{
			{99, ppp.SnapOptions{Mode: mode}, -1},
			{99, ppp.SnapOptions{Step: 10, Mode: mode}, -1}, // just assert in [0, 99]
			{60, ppp.SnapOptions{Step: 100, Mode: mode}, -1},
			{math.MaxInt, ppp.SnapOptions{Step: 5, Max: 60, Mode: mode}, 60},
			{math.MaxInt, ppp.SnapOptions{Step: 1, Max: 60, Mode: mode}, 60},
			{math.MaxInt, ppp.SnapOptions{Step: math.MaxInt, Max: 60, Mode: mode}, 60},
			{math.MaxInt, ppp.SnapOptions{Step: 10, Mode: mode}, 99},
		} {
			got := ppp.SnapDiscount(tc.raw, tc.opts)
			if got < 0 || got > 99 {
				t.Fatalf("SnapDiscount(%d, %+v) = %d out of [0, 99]", tc.raw, tc.opts, got)
			}
			if tc.want >= 0 && got != tc.want {
				t.Errorf("SnapDiscount(%d, %+v) = %d, want %d", tc.raw, tc.opts, got, tc.want)
			}
		}
	}

	if got := ppp.SnapDiscount(99, ppp.SnapOptions{}); got != 99 {
		t.Fatalf("SnapDiscount(99, {}) = %d, want 99", got)
	}
	if got := ppp.SnapDiscount(99, ppp.SnapOptions{Step: 10}); got != 99 {
		t.Fatalf("SnapDiscount(99, Step:10) = %d, want 99", got)
	}
	if got := ppp.SnapDiscount(60, ppp.SnapOptions{Step: 100}); got != 99 {
		t.Fatalf("SnapDiscount(60, Step:100) = %d, want 99", got)
	}
}

func TestPolarSnapEnvOverrideAndStrictDiscountIDValidation(t *testing.T) {
	t.Parallel()

	baseEnv := func(extra map[string]string) *config.Env {
		m := map[string]string{
			"APP_ENV":        "testing",
			"APP_KEY":        "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			"SESSION_DRIVER": "memory",
			"CACHE_STORE":    "memory",
		}
		for k, v := range extra {
			m[k] = v
		}
		return config.NewEnv(m)
	}

	// 1. PPP_SNAP_POLAR omitted with IDs -> snaps (IN 43 -> 45)
	pkgOmitted := ppp.New()
	envOmitted := baseEnv(map[string]string{"POLAR_PPP_DISCOUNT_IDS": `{"45":"disc_45"}`})
	appOmitted, err := laravel.New(laravel.Options{Env: envOmitted, Config: config.FromEnv(envOmitted), Packages: []laravel.Package{pkgOmitted}})
	if err != nil {
		t.Fatalf("omitted PPP_SNAP_POLAR failed: %v", err)
	}
	defer appOmitted.Close()
	if got := pkgOmitted.DiscountForCountry("IN"); got != 45 {
		t.Fatalf("omitted PPP_SNAP_POLAR IN discount = %d, want 45", got)
	}

	// 2. PPP_SNAP_POLAR=true with IDs -> snaps (IN 43 -> 45)
	pkgTrue := ppp.New()
	envTrue := baseEnv(map[string]string{"POLAR_PPP_DISCOUNT_IDS": `{"45":"disc_45"}`, "PPP_SNAP_POLAR": "true"})
	appTrue, err := laravel.New(laravel.Options{Env: envTrue, Config: config.FromEnv(envTrue), Packages: []laravel.Package{pkgTrue}})
	if err != nil {
		t.Fatalf("PPP_SNAP_POLAR=true failed: %v", err)
	}
	defer appTrue.Close()
	if got := pkgTrue.DiscountForCountry("IN"); got != 45 {
		t.Fatalf("PPP_SNAP_POLAR=true IN discount = %d, want 45", got)
	}

	// 3. PPP_SNAP_POLAR=false with IDs -> unsnapped raw discount (IN 43 -> 43)
	pkgFalse := ppp.New()
	envFalse := baseEnv(map[string]string{"POLAR_PPP_DISCOUNT_IDS": `{"45":"disc_45"}`, "PPP_SNAP_POLAR": "false"})
	appFalse, err := laravel.New(laravel.Options{Env: envFalse, Config: config.FromEnv(envFalse), Packages: []laravel.Package{pkgFalse}})
	if err != nil {
		t.Fatalf("PPP_SNAP_POLAR=false failed: %v", err)
	}
	defer appFalse.Close()
	if got := pkgFalse.DiscountForCountry("IN"); got != 43 {
		t.Fatalf("PPP_SNAP_POLAR=false IN discount = %d, want 43 (unsnapped)", got)
	}

	// 4. Malformed POLAR_PPP_DISCOUNT_IDS rejected during Register
	invalidConfigs := []string{
		"{not json",
		"123",
		"[]",
		`{"30": 123}`,
		`{"30": ""}`,
		`{"0": "disc_0"}`,
		`{"100": "disc_100"}`,
		`{"abc": "disc_abc"}`,
		`{"30": "disc_a", "030": "disc_b"}`,
	}
	for _, raw := range invalidConfigs {
		envBad := baseEnv(map[string]string{"POLAR_PPP_DISCOUNT_IDS": raw})
		if _, err := laravel.New(laravel.Options{Env: envBad, Config: config.FromEnv(envBad), Packages: []laravel.Package{ppp.New()}}); err == nil {
			t.Errorf("expected Register error for malformed POLAR_PPP_DISCOUNT_IDS=%q", raw)
		}
	}
	if _, err := ppp.ParseDiscountIDsStrict("null"); err == nil {
		t.Error("expected ParseDiscountIDsStrict(\"null\") to return error")
	}
}

func TestDiscountIDKeyCanonicalizationConsistency(t *testing.T) {
	t.Parallel()

	// Parsed non-canonical keys work identically across DiscountIDTiers and resolvers.
	ids := ppp.ParseDiscountIDs(`{"030":"disc_30","+45":"disc_45"," 60 ":"disc_60"}`)
	if ids["30"] != "disc_30" || ids["45"] != "disc_45" || ids["60"] != "disc_60" {
		t.Fatalf("ParseDiscountIDs did not canonicalize keys: %+v", ids)
	}
	res := ppp.ResolveNearestConfiguredDiscount(30, ids)
	if res.Percent != 30 || res.DiscountID != "disc_30" {
		t.Fatalf("ResolveNearestConfiguredDiscount(30) = %+v, want 30/disc_30", res)
	}

	// Direct unparsed map with non-canonical keys also resolves consistently.
	direct := map[string]string{"030": "disc_030", "+45": "disc_45"}
	tiers := ppp.DiscountIDTiers(direct)
	if len(tiers) != 2 || tiers[0] != 30 || tiers[1] != 45 {
		t.Fatalf("DiscountIDTiers(direct) = %v, want [30 45]", tiers)
	}
	directRes := ppp.ResolveNearestConfiguredDiscount(30, direct)
	if directRes.Percent != 30 || directRes.DiscountID != "disc_030" {
		t.Fatalf("ResolveNearestConfiguredDiscount(direct, 30) = %+v, want 30/disc_030", directRes)
	}

	// Strict parser rejects conflicting canonical keys.
	if _, err := ppp.ParseDiscountIDsStrict(`{"30":"a"," 30 ":"b"}`); err == nil {
		t.Fatal("expected error for duplicate canonical key")
	}
}

func TestConfigDeepCopyIsolationUnderRace(t *testing.T) {
	t.Parallel()

	snapOpts := &ppp.SnapOptions{Tiers: []int{30, 45}}
	formulaOpts := &ppp.FormulaOptions{MaxDiscount: 60, NoDiscountFactor: 0.75, Divisor: 1.75}
	cfg := ppp.Config{
		SnapPolar:        true,
		PolarDiscountIDs: map[string]string{"45": "orig_45"},
		SnapOptions:      snapOpts,
		FormulaOptions:   formulaOpts,
		ExposeDiscountID: true,
		Geo:              ppp.GeoConfig{Headers: []string{"CF-IPCountry"}},
		CORS:             ppp.CORSConfig{AllowedOrigins: []string{"https://example.com"}},
	}

	handler := ppp.NewHTTPHandler(cfg)

	// Mutate caller's config after handler construction.
	cfg.PolarDiscountIDs["45"] = "mutated"
	snapOpts.Tiers[0] = 99
	formulaOpts.MaxDiscount = 10
	cfg.Geo.Headers[0] = "X-Other"
	cfg.CORS.AllowedOrigins[0] = "https://evil.example"

	// Package snapshot mutation must not race or mutate active package config.
	pkg := ppp.New(func(c *ppp.Config) {
		c.PolarDiscountIDs = map[string]string{"45": "pkg_45"}
		c.ExposeDiscountID = true
	})
	env := config.NewEnv(map[string]string{
		"APP_ENV":        "testing",
		"APP_KEY":        "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"SESSION_DRIVER": "memory",
		"CACHE_STORE":    "memory",
	})
	app, err := laravel.New(laravel.Options{Env: env, Config: config.FromEnv(env), Packages: []laravel.Package{pkg}})
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	defer app.Close()

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			snap := pkg.Config()
			snap.PolarDiscountIDs["45"] = "corrupted"
			if len(snap.Geo.Headers) > 0 {
				snap.Geo.Headers[0] = "X-Corrupted"
			}
		}()
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/api/ppp", nil)
			req.Header.Set("CF-IPCountry", "IN")
			req.Header.Set("Origin", "https://example.com")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if !strings.Contains(rec.Body.String(), `"orig_45"`) || rec.Header().Get("Access-Control-Allow-Origin") != "https://example.com" {
				t.Errorf("handler saw mutated config: body=%s acao=%q", rec.Body.String(), rec.Header().Get("Access-Control-Allow-Origin"))
			}
			if got := pkg.ResolvePolarDiscount("IN"); got.DiscountID != "pkg_45" {
				t.Errorf("pkg saw mutated config: %+v", got)
			}
		}()
	}
	wg.Wait()
}

func TestNormalizeCountryCodeRejectsUnassignedAndAllowsTerritories(t *testing.T) {
	t.Parallel()

	for _, unassigned := range []string{"AA", "QM", "XZ", "QZ", "XX", "ZZ", "T1"} {
		if got := ppp.NormalizeCountryCode(unassigned); got != "" {
			t.Errorf("NormalizeCountryCode(%q) = %q, want empty", unassigned, got)
		}
	}
	for _, valid := range []string{"IN", "US", "PR", "HK", "TW", "XK"} {
		if got := ppp.NormalizeCountryCode(valid); got != valid {
			t.Errorf("NormalizeCountryCode(%q) = %q, want %q", valid, got, valid)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/ppp", nil)
	req.Header.Set("CF-IPCountry", "AA")
	res := ppp.ResolveCountry(req, ppp.GeoConfig{DefaultCountry: "US"})
	if !res.Valid || res.Code != "US" || res.Source != "default" {
		t.Fatalf("expected unassigned AA to fall back to default US, got %+v", res)
	}
}

func TestNonFiniteFormulaOptionsFallbackSafely(t *testing.T) {
	t.Parallel()

	badValues := []float64{math.NaN(), math.Inf(1), math.Inf(-1)}
	for _, v := range badValues {
		d1 := ppp.FactorToDiscountWithOptions(0.25, ppp.FormulaOptions{Divisor: v})
		if d1 < 0 || d1 > 99 || d1 != ppp.FactorToDiscount(0.25) {
			t.Errorf("Divisor=%v yielded %d, want default %d", v, d1, ppp.FactorToDiscount(0.25))
		}
		d2 := ppp.FactorToDiscountWithOptions(0.25, ppp.FormulaOptions{NoDiscountFactor: v})
		if d2 < 0 || d2 > 99 || d2 != ppp.FactorToDiscount(0.25) {
			t.Errorf("NoDiscountFactor=%v yielded %d, want default %d", v, d2, ppp.FactorToDiscount(0.25))
		}
	}
}

func TestIncludeRawDiscountZeroValueSerialized(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/api/ppp", nil)
	req.Header.Set("CF-IPCountry", "US")

	// Enabled -> rawDiscount:0 must be present in JSON.
	respOn := ppp.EvaluateRequest(ppp.Config{IncludeRawDiscount: true}, req)
	bOn, err := json.Marshal(respOn)
	if err != nil {
		t.Fatalf("Marshal on: %v", err)
	}
	var mOn map[string]any
	_ = json.Unmarshal(bOn, &mOn)
	if v, ok := mOn["rawDiscount"]; !ok || v != float64(0) {
		t.Fatalf("expected rawDiscount:0 when IncludeRawDiscount=true, got %s", string(bOn))
	}

	// Disabled -> rawDiscount must be omitted.
	respOff := ppp.EvaluateRequest(ppp.Config{IncludeRawDiscount: false}, req)
	bOff, err := json.Marshal(respOff)
	if err != nil {
		t.Fatalf("Marshal off: %v", err)
	}
	var mOff map[string]any
	_ = json.Unmarshal(bOff, &mOff)
	if _, ok := mOff["rawDiscount"]; ok {
		t.Fatalf("expected rawDiscount omitted when IncludeRawDiscount=false, got %s", string(bOff))
	}
}

func TestCommaSeparatedCountryHeaderFirstNonEmptyToken(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		header string
		want   string
	}{
		{", IN", "IN"},
		{" ,  , BR , US", "BR"},
		{"IN, US", "IN"},
		{",,,", ""},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/ppp", nil)
		req.Header.Set("CF-IPCountry", tc.header)
		got := ppp.DetectCountry(req, ppp.GeoConfig{})
		if got != tc.want {
			t.Errorf("DetectCountry(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}

func TestFormatUSDBoundaryValues(t *testing.T) {
	t.Parallel()

	if got := ppp.FormatUSD(0); got != "$0" {
		t.Errorf("FormatUSD(0) = %q, want $0", got)
	}
	if got := ppp.FormatUSD(-199); got != "-$1.99" {
		t.Errorf("FormatUSD(-199) = %q, want -$1.99", got)
	}
	if got := ppp.FormatUSD(-5); got != "-$0.05" {
		t.Errorf("FormatUSD(-5) = %q, want -$0.05", got)
	}
	if got := ppp.FormatUSD(math.MaxInt); got != fmt.Sprintf("$%d.%02d", uint(math.MaxInt)/100, uint(math.MaxInt)%100) {
		t.Errorf("FormatUSD(MaxInt) = %q", got)
	}
	minMag := uint(-(math.MinInt + 1)) + 1
	wantMin := fmt.Sprintf("-$%d.%02d", minMag/100, minMag%100)
	if got := ppp.FormatUSD(math.MinInt); got != wantMin {
		t.Errorf("FormatUSD(MinInt) = %q, want %q", got, wantMin)
	}
}
