package ppp

import (
	"fmt"
	"math"
	"strings"
)

// DefaultMinPriceCents is the default $5.00 floor enforced by charm-pricing helpers.
const DefaultMinPriceCents = 500

// CharmStyle selects psychological price rounding behavior.
type CharmStyle string

const (
	// CharmWholeDollar floors to integer dollars and nudges multiples of $10 above $5
	// down by $1 (e.g. $20 -> $19, $50 -> $49, $10 -> $9).
	CharmWholeDollar CharmStyle = "whole_dollar"

	// CharmDot99 rounds to psychological .99 price points (e.g. $20 -> $19.99, $14.20 -> $13.99).
	CharmDot99 CharmStyle = "dot_99"
)

// CalculateCharmCents applies discountPercent to baseAmountCents using integer-dollar
// charm pricing (flooring to whole dollars, nudging multiples of $10 above $5 down by $1)
// with a configurable minimum price floor (defaults to DefaultMinPriceCents = $5.00).
//
// Examples (with default $5 floor):
//   - $29 (2900) at 60% off -> floor(11.60) = $11 (1100)
//   - $50 (5000) at 60% off -> $20 -> charm $19 (1900)
//   - $100 (10000) at 50% off -> $50 -> charm $49 (4900)
//   - $8 (800) at 60% off -> $3.20 -> floor $5 (500)
func CalculateCharmCents(baseAmountCents, discountPercent int, minPriceCents ...int) int {
	minCents := DefaultMinPriceCents
	if len(minPriceCents) > 0 && minPriceCents[0] >= 0 {
		minCents = minPriceCents[0]
	}
	if baseAmountCents < 0 {
		return 0
	}
	if baseAmountCents <= minCents || discountPercent <= 0 {
		return baseAmountCents
	}
	if discountPercent >= 100 {
		return minCents
	}

	keep := 100 - discountPercent
	rawDollars := (baseAmountCents/10000)*keep + (baseAmountCents%10000)*keep/10000
	charmDollars := rawDollars
	if rawDollars > 5 && rawDollars%10 == 0 {
		charmDollars = rawDollars - 1
	}
	cents := charmDollars * 100
	if cents < minCents {
		return minCents
	}
	if cents > baseAmountCents {
		return baseAmountCents
	}
	return cents
}

// CharmRoundWholeDollarCents rounds an already-discounted cent amount using
// integer-dollar charm rounding (floor to dollars, multiples of $10 above $5 nudged down $1).
func CharmRoundWholeDollarCents(amountCents int, minPriceCents ...int) int {
	minCents := 0
	if len(minPriceCents) > 0 && minPriceCents[0] > 0 {
		minCents = minPriceCents[0]
	}
	if amountCents <= 0 {
		return minCents
	}
	dollars := amountCents / 100
	if dollars > 5 && dollars%10 == 0 {
		dollars--
	}
	cents := dollars * 100
	if cents < minCents {
		return minCents
	}
	return cents
}

// CharmRound99Cents rounds a positive cent amount to the nearest psychological .99
// price point (k*100 - 1, e.g. 2000 -> 1999, 1420 -> 1399, 1480 -> 1499, 500 -> 499),
// clamped to at least minPriceCents when provided.
func CharmRound99Cents(amountCents int, minPriceCents ...int) int {
	minCents := 0
	if len(minPriceCents) > 0 && minPriceCents[0] > 0 {
		minCents = minPriceCents[0]
	}
	if amountCents <= 0 {
		return minCents
	}
	k := amountCents/100 + (amountCents%100+51)/100
	if k < 1 {
		k = 1
	}
	cents := k*100 - 1
	if cents < minCents {
		return minCents
	}
	return cents
}

// CalculateCharm99Cents applies discountPercent to baseAmountCents and rounds to a
// psychological .99 price point, enforcing minPriceCents (default DefaultMinPriceCents = 500)
// and never exceeding baseAmountCents.
func CalculateCharm99Cents(baseAmountCents, discountPercent int, minPriceCents ...int) int {
	minCents := DefaultMinPriceCents
	if len(minPriceCents) > 0 && minPriceCents[0] >= 0 {
		minCents = minPriceCents[0]
	}
	if baseAmountCents < 0 {
		return 0
	}
	if baseAmountCents <= minCents || discountPercent <= 0 {
		return baseAmountCents
	}
	if discountPercent >= 100 {
		return minCents
	}

	keep := 100 - discountPercent
	rawCents := (baseAmountCents/100)*keep + ((baseAmountCents%100)*keep+50)/100
	cents := CharmRound99Cents(rawCents, minCents)
	if cents > baseAmountCents {
		return baseAmountCents
	}
	return cents
}

// FormatUSD formats an integer cent value as "$19" (whole dollars) or "$19.99".
func FormatUSD(amountCents int) string {
	sign := ""
	magnitude := uint(amountCents)
	if amountCents < 0 {
		sign = "-"
		magnitude = uint(-(amountCents + 1)) + 1
	}
	if magnitude%100 == 0 {
		return fmt.Sprintf("%s$%d", sign, magnitude/100)
	}
	return fmt.Sprintf("%s$%d.%02d", sign, magnitude/100, magnitude%100)
}

// SeatTier defines a volume seat discount bracket (inclusive [Min, Max]).
type SeatTier struct {
	Min      int
	Max      int
	Discount int
}

// DefaultSeatTiers are the standard Polar volume seat discount tiers.
var DefaultSeatTiers = []SeatTier{
	{Min: 3, Max: 5, Discount: 5},
	{Min: 6, Max: 9, Discount: 7},
	{Min: 10, Max: 25, Discount: 10},
	{Min: 26, Max: 50, Discount: 15},
	{Min: 51, Max: math.MaxInt, Discount: 20},
}

// SeatDiscountPercent returns the volume seat discount percentage for seats (clamped to 0..99).
// When tiers is omitted, DefaultSeatTiers is used.
func SeatDiscountPercent(seats int, tiers ...SeatTier) int {
	if seats <= 0 {
		return 0
	}
	list := tiers
	if len(list) == 0 {
		list = DefaultSeatTiers
	}
	for _, t := range list {
		if t.Min < 0 || t.Max < 0 {
			continue
		}
		maxSeats := t.Max
		if maxSeats == 0 {
			maxSeats = math.MaxInt
		}
		if t.Min > maxSeats {
			continue
		}
		if seats >= t.Min && seats <= maxSeats {
			return min(99, max(0, t.Discount))
		}
	}
	return 0
}

// PriceInput configures a volume-seat + PPP price calculation.
type PriceInput struct {
	BaseUnitAmount  float64
	Cadence         string
	CadenceLabel    string
	Seats           int
	CountryDiscount int
	SeatTiers       []SeatTier
}

// PriceBreakdown contains itemized pricing after volume seat and PPP discounts.
type PriceBreakdown struct {
	Amount               float64 `json:"amount"`
	BaseUnitAmount       float64 `json:"baseUnitAmount"`
	Cadence              string  `json:"cadence,omitempty"`
	CadenceLabel         string  `json:"cadenceLabel,omitempty"`
	CountryDiscount      int     `json:"countryDiscount"`
	PriceWithoutDiscount float64 `json:"priceWithoutDiscount"`
	SeatDiscount         int     `json:"seatDiscount"`
	Seats                int     `json:"seats"`
	UnitAmount           float64 `json:"unitAmount"`
}

func roundUSD(amount float64) float64 {
	return math.Round(amount*100.0) / 100.0
}

func percentOf(cents, percent int64) int64 {
	return (cents/100)*percent + ((cents%100)*percent+50)/100
}

func mulInt64Saturating(a, b int64) int64 {
	if a <= 0 || b <= 0 {
		return 0
	}
	if a > math.MaxInt64/b {
		return math.MaxInt64
	}
	return a * b
}

// CalculatePrice computes display pricing with optional volume seat tiers and
// PPP country discount (clamped to 0..99).
func CalculatePrice(in PriceInput) PriceBreakdown {
	baseUnit := in.BaseUnitAmount
	if math.IsNaN(baseUnit) || math.IsInf(baseUnit, 0) || baseUnit < 0 {
		baseUnit = 0
	}
	seats := in.Seats
	if seats <= 0 {
		seats = 1
	}
	seatDisc := min(99, max(0, SeatDiscountPercent(seats, in.SeatTiers...)))
	cDisc := min(99, max(0, in.CountryDiscount))

	baseCentsFloat := math.Round(baseUnit * 100.0)
	var baseCents int64
	if baseCentsFloat >= float64(math.MaxInt64) {
		baseCents = math.MaxInt64
	} else if baseCentsFloat > 0 {
		baseCents = int64(baseCentsFloat)
	}

	tierUnitCents := percentOf(baseCents, int64(100-seatDisc))
	subtotalCents := mulInt64Saturating(tierUnitCents, int64(seats))
	discountCents := percentOf(subtotalCents, int64(cDisc))
	netCents := max(int64(0), subtotalCents-discountCents)
	grossCents := mulInt64Saturating(baseCents, int64(seats))

	return PriceBreakdown{
		Amount:               float64(netCents) / 100.0,
		BaseUnitAmount:       baseUnit,
		Cadence:              in.Cadence,
		CadenceLabel:         in.CadenceLabel,
		CountryDiscount:      cDisc,
		PriceWithoutDiscount: float64(grossCents) / 100.0,
		SeatDiscount:         seatDisc,
		Seats:                seats,
		UnitAmount:           roundUSD(float64(netCents) / 100.0 / float64(seats)),
	}
}

// CheckoutRequest captures the inputs for non-stacking PPP checkout pricing resolution.
type CheckoutRequest struct {
	CountryCode         string
	BaseAmountCents     *int
	Currency            string
	IsRecurring         bool
	RequestedDiscountID string
	AllowRecurring      bool
	MinPriceCents       int
	Strategy            Strategy
	CharmStyle          CharmStyle
	// DiscountFunc optionally overrides discount lookup for CountryCode.
	DiscountFunc func(countryCode string) int
}

// CheckoutResolution describes the effective checkout pricing and promo stacking state.
type CheckoutResolution struct {
	PPPApplied          bool    `json:"pppApplied"`
	CountryCode         *string `json:"countryCode"`
	CountryName         string  `json:"countryName"`
	Flag                string  `json:"flag"`
	DiscountPercent     int     `json:"discountPercent"`
	BaseAmountCents     *int    `json:"baseAmountCents,omitempty"`
	PPPAmountCents      *int    `json:"pppAmountCents,omitempty"`
	EffectiveDiscountID *string `json:"effectiveDiscountId"`
	AllowDiscountCodes  bool    `json:"allowDiscountCodes"`
}

// ResolveCheckout determines whether regional PPP applies to a checkout, enforcing
// non-stacking promo rules (any requested promo code disables PPP), USD/one-time
// guards, minimum price floors, and charm pricing.
func ResolveCheckout(req CheckoutRequest) CheckoutResolution {
	code := NormalizeCountryCode(req.CountryCode)
	var codePtr *string
	if code != "" {
		c := code
		codePtr = &c
	}
	var reqDiscPtr *string
	if d := strings.TrimSpace(req.RequestedDiscountID); d != "" {
		reqDiscPtr = &d
	}

	minCents := req.MinPriceCents
	if minCents <= 0 {
		minCents = DefaultMinPriceCents
	}

	res := CheckoutResolution{
		PPPApplied:          false,
		CountryCode:         codePtr,
		CountryName:         CountryName(code),
		Flag:                CountryFlag(code),
		DiscountPercent:     0,
		EffectiveDiscountID: reqDiscPtr,
		AllowDiscountCodes:  true,
	}

	// Non-stacking rule: any explicit promo discount turns PPP completely off.
	if reqDiscPtr != nil {
		if req.BaseAmountCents != nil {
			b := *req.BaseAmountCents
			res.BaseAmountCents = &b
		}
		return res
	}

	var discountPct int
	switch {
	case req.DiscountFunc != nil:
		discountPct = req.DiscountFunc(code)
	case req.Strategy == StrategyRegionalTiers:
		discountPct = RegionalTierDiscount(code)
	default:
		discountPct = DiscountForCountry(code)
	}

	currency := strings.TrimSpace(req.Currency)
	if currency == "" {
		currency = "usd"
	}
	if discountPct <= 0 || (req.IsRecurring && !req.AllowRecurring) || !strings.EqualFold(currency, "usd") || req.BaseAmountCents == nil || *req.BaseAmountCents <= minCents {
		if req.BaseAmountCents != nil {
			b := *req.BaseAmountCents
			res.BaseAmountCents = &b
		}
		return res
	}

	base := *req.BaseAmountCents
	var pppCents int
	if req.CharmStyle == CharmDot99 {
		pppCents = CalculateCharm99Cents(base, discountPct, minCents)
	} else {
		pppCents = CalculateCharmCents(base, discountPct, minCents)
	}
	if pppCents >= base {
		res.BaseAmountCents = &base
		return res
	}

	res.PPPApplied = true
	res.DiscountPercent = discountPct
	res.BaseAmountCents = &base
	res.PPPAmountCents = &pppCents
	res.EffectiveDiscountID = nil
	res.AllowDiscountCodes = false
	return res
}
