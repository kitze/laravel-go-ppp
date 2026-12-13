package ppp

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

const (
	// DefaultMaxDiscount is the maximum PPP discount percentage returned by the
	// default World Bank PPP factor formula (60%).
	DefaultMaxDiscount = 60

	// DefaultNoDiscountFactor is the PPP factor threshold at or above which no
	// discount is granted (0.75).
	DefaultNoDiscountFactor = 0.75

	// DefaultFactorDivisor scales (100 - round(factor*100)) to a discount percent.
	DefaultFactorDivisor = 1.75

	// DefaultPolarMinBucket is the minimum snapped Polar PPP discount bucket (15%).
	DefaultPolarMinBucket = 15

	// DefaultPolarMaxBucket is the maximum snapped Polar PPP discount bucket (60%).
	DefaultPolarMaxBucket = 60

	// DefaultPolarBucketStep is the default Polar PPP bucket increment (5%).
	DefaultPolarBucketStep = 5
)

// Strategy selects how raw country discounts are derived.
type Strategy string

const (
	// StrategyFactor computes discounts from the 192-country World Bank PPP factor table.
	StrategyFactor Strategy = "factor"

	// StrategyRegionalTiers assigns discrete 60% / 50% / 40% regional discount tiers.
	StrategyRegionalTiers Strategy = "tiers"
)

// FormulaOptions customizes FactorToDiscountWithOptions.
type FormulaOptions struct {
	MaxDiscount      int
	MinDiscount      int
	NoDiscountFactor float64
	Divisor          float64
}

// DefaultFormulaOptions returns the standard PPP factor formula parameters.
func DefaultFormulaOptions() FormulaOptions {
	return FormulaOptions{
		MaxDiscount:      DefaultMaxDiscount,
		MinDiscount:      0,
		NoDiscountFactor: DefaultNoDiscountFactor,
		Divisor:          DefaultFactorDivisor,
	}
}

// FactorToDiscount converts a World Bank PPP conversion factor into a discount
// percentage in [0, 60]. Factors >= 0.75, negative, NaN, or Inf yield 0.
func FactorToDiscount(pppFactor float64) int {
	return FactorToDiscountWithOptions(pppFactor, DefaultFormulaOptions())
}

// FactorToDiscountWithOptions computes a PPP discount percentage using custom
// formula parameters. Zero-value fields fall back to DefaultFormulaOptions.
func FactorToDiscountWithOptions(pppFactor float64, opts FormulaOptions) int {
	maxDisc := opts.MaxDiscount
	if maxDisc <= 0 {
		maxDisc = DefaultMaxDiscount
	}
	if maxDisc > 99 {
		maxDisc = 99
	}
	noDiscount := opts.NoDiscountFactor
	if noDiscount <= 0 || math.IsNaN(noDiscount) || math.IsInf(noDiscount, 0) {
		noDiscount = DefaultNoDiscountFactor
	}
	divisor := opts.Divisor
	if divisor <= 0 || math.IsNaN(divisor) || math.IsInf(divisor, 0) {
		divisor = DefaultFactorDivisor
	}

	if math.IsNaN(pppFactor) || math.IsInf(pppFactor, 0) || pppFactor < 0 || pppFactor >= noDiscount {
		return 0
	}
	calculated := (100.0 - math.Round(pppFactor*100.0)) / divisor
	if calculated < 0 {
		return 0
	}
	if calculated > float64(maxDisc) {
		calculated = float64(maxDisc)
	}
	rounded := int(math.Round(calculated))
	if opts.MinDiscount > 0 && rounded < opts.MinDiscount {
		return 0
	}
	if rounded > maxDisc {
		return maxDisc
	}
	return rounded
}

// DiscountForCountry returns the raw PPP discount percentage (0..60) derived
// from the 192-country PPP factor dataset, or 0 for unknown/non-discounted countries.
func DiscountForCountry(countryCode string) int {
	e, ok := LookupPPP(countryCode)
	if !ok {
		return 0
	}
	return FactorToDiscount(e.PPPFactor)
}

// RegionalTierDiscount returns the discrete regional PPP tier (60, 50, 40, or 0)
// for an ISO-3166 alpha-2 country code.
func RegionalTierDiscount(countryCode string) int {
	code := NormalizeCountryCode(countryCode)
	if code == "" {
		return 0
	}
	if regionalTier60[code] {
		return 60
	}
	if regionalTier50[code] {
		return 50
	}
	if regionalTier40[code] {
		return 40
	}
	return 0
}

// SnapMode controls tie-breaking and rounding direction when snapping discounts to tiers.
type SnapMode string

const (
	// SnapNearest rounds to the nearest bucket/tier (half away from zero).
	SnapNearest SnapMode = "nearest"
	// SnapFloor rounds down to the highest bucket/tier <= rawDiscount.
	SnapFloor SnapMode = "floor"
	// SnapCeil rounds up to the lowest bucket/tier >= rawDiscount.
	SnapCeil SnapMode = "ceil"
)

// SnapOptions configures discount tier snapping and min/max clamping.
type SnapOptions struct {
	// Tiers is an optional explicit list of allowed discount tiers (e.g. []int{10, 20, 30, 40, 50, 60}).
	// When non-empty, Tiers takes precedence over Step.
	Tiers []int
	// Step is the bucket increment (e.g. 5 for 5% buckets) used when Tiers is empty.
	// Defaults to DefaultPolarBucketStep (5) when both Tiers and Step are unset.
	Step int
	// Min is the minimum effective discount percentage; snapped values below Min become 0.
	Min int
	// Max is the maximum effective discount percentage (0 means uncapped, clamped to <=99).
	Max int
	// Mode controls rounding direction (default SnapNearest).
	Mode SnapMode
}

// DefaultPolarSnapOptions returns the standard Polar 5% bucket snapping policy (15..60; <15 -> 0).
func DefaultPolarSnapOptions() SnapOptions {
	return SnapOptions{
		Step: DefaultPolarBucketStep,
		Min:  DefaultPolarMinBucket,
		Max:  DefaultPolarMaxBucket,
		Mode: SnapNearest,
	}
}

// SnapDiscount snaps rawDiscount to a configured step or explicit tier list with min/max clamps.
func SnapDiscount(rawDiscount int, opts SnapOptions) int {
	if rawDiscount <= 0 {
		return 0
	}
	mode := opts.Mode
	if mode == "" {
		mode = SnapNearest
	}
	maxClamp := opts.Max
	if maxClamp <= 0 || maxClamp > 99 {
		maxClamp = 99
	}

	var snapped int
	if len(opts.Tiers) > 0 {
		snapped = snapToExplicitTiers(rawDiscount, opts.Tiers, mode)
	} else {
		step := opts.Step
		if step <= 0 {
			step = DefaultPolarBucketStep
		}
		q := rawDiscount / step
		r := rawDiscount % step
		maxQ := maxClamp / step
		if q > maxQ {
			snapped = maxClamp
		} else {
			switch mode {
			case SnapFloor:
				snapped = q * step
			case SnapCeil:
				if r > 0 {
					if q >= maxQ {
						snapped = maxClamp
					} else {
						snapped = (q + 1) * step
					}
				} else {
					snapped = q * step
				}
			default:
				if r >= step-r {
					if q >= maxQ {
						snapped = maxClamp
					} else {
						snapped = (q + 1) * step
					}
				} else {
					snapped = q * step
				}
			}
		}
	}

	if opts.Min > 0 && snapped < opts.Min {
		return 0
	}
	if snapped > maxClamp {
		// If explicit tiers were given, pick the highest tier <= maxClamp.
		if len(opts.Tiers) > 0 {
			best := 0
			for _, t := range opts.Tiers {
				if t > 0 && t <= maxClamp && t > best {
					best = t
				}
			}
			snapped = best
		} else {
			snapped = maxClamp
		}
	}
	if opts.Min > 0 && snapped < opts.Min {
		return 0
	}
	if snapped < 0 {
		return 0
	}
	return snapped
}

func snapToExplicitTiers(raw int, rawTiers []int, mode SnapMode) int {
	tiers := make([]int, 0, len(rawTiers))
	for _, t := range rawTiers {
		if t > 0 && t <= 99 {
			tiers = append(tiers, t)
		}
	}
	if len(tiers) == 0 {
		return 0
	}
	sort.Ints(tiers)
	// Deduplicate
	dedup := tiers[:0]
	for _, t := range tiers {
		if len(dedup) == 0 || dedup[len(dedup)-1] != t {
			dedup = append(dedup, t)
		}
	}
	tiers = dedup

	switch mode {
	case SnapFloor:
		best := 0
		for _, t := range tiers {
			if t <= raw {
				best = t
			}
		}
		return best
	case SnapCeil:
		for _, t := range tiers {
			if t >= raw {
				return t
			}
		}
		return tiers[len(tiers)-1]
	default:
		// SnapNearest: include 0 as implicit baseline so very small raw values
		// closer to 0 than to the lowest tier snap cleanly to 0; ties round up.
		best := 0
		bestDist := raw
		for _, t := range tiers {
			dist := raw - t
			if dist < 0 {
				dist = -dist
			}
			if dist < bestDist || (dist == bestDist && t > best) {
				best = t
				bestDist = dist
			}
		}
		return best
	}
}

// SnapDiscountForPolar snaps a raw PPP discount to the nearest 5% bucket in [15, 60].
// Values snapping below 15% return 0.
func SnapDiscountForPolar(rawDiscount int) int {
	return SnapDiscount(rawDiscount, DefaultPolarSnapOptions())
}

// ParseDiscountIDsStrict parses and validates a JSON object mapping discount
// percentages ("1".."99") to non-empty provider discount/coupon IDs. Empty
// input returns an empty map and nil error; malformed JSON, non-string values,
// out-of-range percentages, or duplicate/conflicting canonical percentages
// return an error.
func ParseDiscountIDsStrict(raw string) (map[string]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return map[string]string{}, nil
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("invalid json: %w", err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("expected JSON object")
	}

	out := make(map[string]string)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("invalid object key: %w", err)
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("expected string key")
		}
		var rawVal json.RawMessage
		if err := dec.Decode(&rawVal); err != nil {
			return nil, fmt.Errorf("invalid value for key %q: %w", key, err)
		}
		if len(rawVal) == 0 || rawVal[0] != '"' {
			return nil, fmt.Errorf("value for key %q must be a string", key)
		}
		var val string
		if err := json.Unmarshal(rawVal, &val); err != nil {
			return nil, fmt.Errorf("invalid string value for key %q: %w", key, err)
		}
		ck := strings.TrimSpace(key)
		cv := strings.TrimSpace(val)
		if cv == "" {
			return nil, fmt.Errorf("empty discount ID for key %q", key)
		}
		n, err := strconv.Atoi(ck)
		if err != nil || n < 1 || n > 99 {
			return nil, fmt.Errorf("invalid discount percentage key %q (must be 1..99)", key)
		}
		canon := strconv.Itoa(n)
		if _, dup := out[canon]; dup {
			return nil, fmt.Errorf("duplicate or conflicting discount percentage key %q (canonical %q)", key, canon)
		}
		out[canon] = cv
	}

	endTok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("unterminated JSON object: %w", err)
	}
	if d, ok := endTok.(json.Delim); !ok || d != '}' {
		return nil, fmt.Errorf("expected closing '}'")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data after JSON object")
	}
	return out, nil
}

// ParseDiscountIDs parses a JSON object mapping discount percentages (e.g. "15", "30", "60")
// to provider discount/coupon IDs (such as Polar discount IDs). Valid numeric percentage keys
// (1..99) are canonicalized (e.g. "030" -> "30"). Invalid or empty input returns an empty non-nil map.
func ParseDiscountIDs(raw string) map[string]string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return map[string]string{}
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	tok, err := dec.Token()
	if err != nil {
		return map[string]string{}
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return map[string]string{}
	}

	out := make(map[string]string)
	exact := make(map[string]bool)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return map[string]string{}
		}
		key, ok := keyTok.(string)
		if !ok {
			return map[string]string{}
		}
		var rawVal json.RawMessage
		if err := dec.Decode(&rawVal); err != nil {
			return map[string]string{}
		}
		if len(rawVal) == 0 || rawVal[0] != '"' {
			return map[string]string{}
		}
		var val string
		if err := json.Unmarshal(rawVal, &val); err != nil {
			return map[string]string{}
		}
		ck := strings.TrimSpace(key)
		cv := strings.TrimSpace(val)
		if ck == "" || cv == "" {
			continue
		}
		n, err := strconv.Atoi(ck)
		if err != nil || n < 1 || n > 99 {
			continue
		}
		canon := strconv.Itoa(n)
		isExact := ck == canon
		if _, exists := out[canon]; !exists || (isExact && !exact[canon]) {
			out[canon] = cv
			exact[canon] = isExact
		}
	}
	endTok, err := dec.Token()
	if err != nil {
		return map[string]string{}
	}
	if d, ok := endTok.(json.Delim); !ok || d != '}' {
		return map[string]string{}
	}
	if _, err := dec.Token(); err != io.EOF {
		return map[string]string{}
	}
	return out
}

// canonicalizeDiscountIDs normalizes percentage keys (1..99) in a directly supplied
// map to canonical decimal strings deterministically, preferring exact canonical keys.
func canonicalizeDiscountIDs(discountIDs map[string]string) map[string]string {
	if len(discountIDs) == 0 {
		return nil
	}
	keys := make([]string, 0, len(discountIDs))
	for k := range discountIDs {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make(map[string]string, len(discountIDs))
	exact := make(map[string]bool, len(discountIDs))
	for _, k := range keys {
		cv := strings.TrimSpace(discountIDs[k])
		if cv == "" {
			continue
		}
		ck := strings.TrimSpace(k)
		n, err := strconv.Atoi(ck)
		if err != nil || n < 1 || n > 99 {
			continue
		}
		canon := strconv.Itoa(n)
		isExact := ck == canon
		if _, exists := out[canon]; !exists || (isExact && !exact[canon]) {
			out[canon] = cv
			exact[canon] = isExact
		}
	}
	return out
}

// DiscountIDTiers extracts the sorted unique positive integer discount percentages
// present in a discountIDs map (ignoring non-numeric keys or empty IDs).
func DiscountIDTiers(discountIDs map[string]string) []int {
	canon := canonicalizeDiscountIDs(discountIDs)
	if len(canon) == 0 {
		return nil
	}
	tiers := make([]int, 0, len(canon))
	for k := range canon {
		n, _ := strconv.Atoi(k)
		tiers = append(tiers, n)
	}
	sort.Ints(tiers)
	return tiers
}

// ResolvedDiscount is the matched provider discount ID and effective discount percentage.
type ResolvedDiscount struct {
	DiscountID string `json:"discountId,omitempty"`
	Percent    int    `json:"percent"`
	RawPercent int    `json:"rawPercent,omitempty"`
}

// ResolvePolarDiscount snaps rawDiscount (defaulting to Polar 5% buckets in [15..60] when
// opts is omitted) and looks up the corresponding discount ID in discountIDs.
// If the snapped bucket has no configured ID, DiscountID is empty and Percent is 0.
func ResolvePolarDiscount(rawDiscount int, discountIDs map[string]string, opts ...SnapOptions) ResolvedDiscount {
	snapOpts := DefaultPolarSnapOptions()
	if len(opts) > 0 {
		snapOpts = opts[0]
	}
	canon := canonicalizeDiscountIDs(discountIDs)
	bucket := SnapDiscount(rawDiscount, snapOpts)
	if bucket <= 0 || len(canon) == 0 {
		return ResolvedDiscount{RawPercent: max(0, rawDiscount)}
	}
	id := canon[strconv.Itoa(bucket)]
	if id == "" {
		return ResolvedDiscount{RawPercent: max(0, rawDiscount)}
	}
	return ResolvedDiscount{
		DiscountID: id,
		Percent:    bucket,
		RawPercent: max(0, rawDiscount),
	}
}

// ResolveNearestConfiguredDiscount snaps rawDiscount directly onto the numeric
// tier keys present in discountIDs (respecting Min/Max/Mode in opts), guaranteeing
// that any matched non-zero tier has a configured discount ID.
func ResolveNearestConfiguredDiscount(rawDiscount int, discountIDs map[string]string, opts ...SnapOptions) ResolvedDiscount {
	tiers := DiscountIDTiers(discountIDs)
	if len(tiers) == 0 {
		return ResolvedDiscount{RawPercent: max(0, rawDiscount)}
	}
	snapOpts := SnapOptions{
		Tiers: tiers,
		Mode:  SnapNearest,
	}
	if len(opts) > 0 {
		snapOpts = opts[0]
		snapOpts.Tiers = tiers
	}
	return ResolvePolarDiscount(rawDiscount, discountIDs, snapOpts)
}

var regionalTier60 = map[string]bool{
	"AF": true, "EG": true, "IR": true, "KG": true, "LK": true, "BT": true, "LA": true, "LB": true, "LY": true, "MM": true,
	"PK": true, "SL": true, "TJ": true, "NP": true, "UZ": true, "SD": true, "IN": true, "MG": true, "TR": true,
}

var regionalTier50 = map[string]bool{
	"AL": true, "BA": true, "CM": true, "BD": true, "BF": true, "BJ": true, "JO": true, "BI": true, "CO": true, "CI": true,
	"FJ": true, "ET": true, "GE": true, "KM": true, "LS": true, "KH": true, "AM": true, "BO": true, "BY": true, "DZ": true,
	"ER": true, "GH": true, "GM": true, "GW": true, "ID": true, "KE": true, "KZ": true, "MD": true, "MK": true, "ML": true,
	"MW": true, "MY": true, "MZ": true, "NG": true, "NI": true, "PH": true, "PY": true, "RW": true, "TH": true, "TZ": true,
	"UA": true, "UG": true, "VN": true, "MN": true, "MR": true, "MU": true, "SO": true, "TN": true, "ZM": true, "ME": true,
	"RO": true, "RS": true, "SN": true, "MA": true, "NE": true, "SR": true, "SZ": true, "TG": true, "EC": true, "BG": true,
	"HR": true, "BW": true, "AO": true, "AZ": true, "CF": true, "CV": true, "GY": true, "HU": true, "GQ": true, "HN": true,
	"BH": true, "CD": true, "DO": true, "GN": true, "LR": true, "PA": true, "NA": true, "PE": true, "PL": true, "SC": true,
	"SV": true, "TW": true, "MV": true, "TD": true, "YE": true, "ZA": true, "RU": true,
}

var regionalTier40 = map[string]bool{
	"GR": true, "KN": true, "AR": true, "BR": true, "CN": true, "DJ": true, "IQ": true, "JM": true, "GT": true, "LT": true,
	"CL": true, "CR": true, "CZ": true, "GA": true, "GD": true, "HT": true, "LV": true, "ST": true, "VC": true, "PT": true,
	"MX": true, "SA": true, "SI": true, "SK": true, "TM": true, "BN": true, "MO": true, "TL": true,
}
