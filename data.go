package ppp

import (
	"regexp"
	"sort"
	"strings"
)

// Entry holds a country's ISO-3166 alpha-2 code, display name, emoji flag, and PPP factor.
type Entry struct {
	Code      string  `json:"code"`
	Flag      string  `json:"flag"`
	Name      string  `json:"name"`
	PPPFactor float64 `json:"pppFactor"`
}

// Country holds a country or territory's code, display name, and emoji flag.
type Country struct {
	Code  string `json:"code"`
	Emoji string `json:"emoji"`
	Name  string `json:"name"`
}

var (
	isoCountryPattern = regexp.MustCompile(`^[A-Z]{2}$`)
	countryIndex      map[string]Country
)

func init() {
	countryIndex = make(map[string]Country, len(countriesCatalog))
	for _, c := range countriesCatalog {
		countryIndex[c.Code] = c
	}
}

// NormalizeCountryCode trims and uppercases raw, returning a valid ISO-3166 alpha-2
// country code recognized by the embedded country catalog or "" for invalid, empty,
// unassigned, unknown (XX/ZZ), or Tor/proxy (T1) sentinels.
func NormalizeCountryCode(raw string) string {
	upper := strings.ToUpper(strings.TrimSpace(raw))
	if !isoCountryPattern.MatchString(upper) || upper == "XX" || upper == "T1" || upper == "ZZ" {
		return ""
	}
	if _, ok := countryIndex[upper]; !ok {
		return ""
	}
	return upper
}

// LookupPPP returns the Purchasing Power Parity dataset entry for countryCode.
func LookupPPP(countryCode string) (Entry, bool) {
	code := NormalizeCountryCode(countryCode)
	if code == "" {
		return Entry{}, false
	}
	e, ok := pppTable[code]
	if !ok {
		return Entry{}, false
	}
	e.Code = code
	return e, true
}

// FindCountry looks up a country or territory in the 261-entry flag/name catalog.
// Supports 2-letter ISO codes as well as subdivision codes (ENGLAND, SCOTLAND, WALES).
func FindCountry(countryCode string) (Country, bool) {
	code := strings.ToUpper(strings.TrimSpace(countryCode))
	if code == "" || code == "XX" || code == "T1" || code == "ZZ" {
		return Country{}, false
	}
	c, ok := countryIndex[code]
	return c, ok
}

// CountryFlag returns the emoji flag for countryCode from the catalog or PPP table,
// falling back to Unicode regional indicator symbols for valid 2-letter ISO codes.
func CountryFlag(countryCode string) string {
	if c, ok := FindCountry(countryCode); ok {
		return c.Emoji
	}
	if e, ok := LookupPPP(countryCode); ok {
		return e.Flag
	}
	return CountryCodeToFlag(countryCode)
}

// CountryCodeToFlag converts a valid 2-letter ISO-3166 alpha-2 code into its
// regional indicator emoji flag, or "" if invalid.
func CountryCodeToFlag(countryCode string) string {
	code := NormalizeCountryCode(countryCode)
	if len(code) != 2 {
		return ""
	}
	r1 := rune(0x1F1E6 + int(code[0]-'A'))
	r2 := rune(0x1F1E6 + int(code[1]-'A'))
	return string([]rune{r1, r2})
}

// CountryName returns the English display name for countryCode, or "" if unknown.
func CountryName(countryCode string) string {
	if c, ok := FindCountry(countryCode); ok {
		return c.Name
	}
	if e, ok := LookupPPP(countryCode); ok {
		return e.Name
	}
	return ""
}

// PPPCount returns the number of countries in the embedded PPP factor dataset (192).
func PPPCount() int { return len(pppTable) }

// CountryCount returns the number of entries in the embedded country flag/name catalog (261).
func CountryCount() int { return len(countriesCatalog) }

// AllPPPEntries returns a sorted copy of all 192 embedded PPP entries.
func AllPPPEntries() []Entry {
	out := make([]Entry, 0, len(pppTable))
	for code, e := range pppTable {
		e.Code = code
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// AllCountries returns a copy of all 261 embedded country catalog entries.
func AllCountries() []Country {
	out := make([]Country, len(countriesCatalog))
	copy(out, countriesCatalog)
	return out
}

// pppTable holds the 192-country Purchasing Power Parity factor dataset.
var pppTable = map[string]Entry{
	"AE": {Flag: "🇦🇪", Name: "United Arab Emirates", PPPFactor: 0.8646702641480666},
	"AF": {Flag: "🇦🇫", Name: "Afghanistan", PPPFactor: 0.25049883543668},
	"AG": {Flag: "🇦🇬", Name: "Antigua & Barbuda", PPPFactor: 0.6279254777894951},
	"AL": {Flag: "🇦🇱", Name: "Albania", PPPFactor: 0.41182862447456037},
	"AM": {Flag: "🇦🇲", Name: "Armenia", PPPFactor: 0.4220476557529951},
	"AO": {Flag: "🇦🇴", Name: "Angola", PPPFactor: 0.25781772617838916},
	"AR": {Flag: "🇦🇷", Name: "Argentina", PPPFactor: 0.297931265256764},
	"AT": {Flag: "🇦🇹", Name: "Austria", PPPFactor: 0.9860618506116295},
	"AU": {Flag: "🇦🇺", Name: "Australia", PPPFactor: 1.0346489246453374},
	"AW": {Flag: "🇦🇼", Name: "Aruba", PPPFactor: 0.6377777777777777},
	"AZ": {Flag: "🇦🇿", Name: "Azerbaijan", PPPFactor: 0.23906020558002936},
	"BA": {Flag: "🇧🇦", Name: "Bosnia & Herzegovina", PPPFactor: 0.41920552410341283},
	"BB": {Flag: "🇧🇧", Name: "Barbados", PPPFactor: 0.5},
	"BD": {Flag: "🇧🇩", Name: "Bangladesh", PPPFactor: 0.38604191475940786},
	"BE": {Flag: "🇧🇪", Name: "Belgium", PPPFactor: 0.9660103536494313},
	"BF": {Flag: "🇧🇫", Name: "Burkina Faso", PPPFactor: 0.3652463517369281},
	"BG": {Flag: "🇧🇬", Name: "Bulgaria", PPPFactor: 0.4042134729780277},
	"BH": {Flag: "🇧🇭", Name: "Bahrain", PPPFactor: 0.5066245805758545},
	"BI": {Flag: "🇧🇮", Name: "Burundi", PPPFactor: 0.41927379418458083},
	"BJ": {Flag: "🇧🇯", Name: "Benin", PPPFactor: 0.37535547168506356},
	"BN": {Flag: "🇧🇳", Name: "Brunei", PPPFactor: 0.3563578475401815},
	"BO": {Flag: "🇧🇴", Name: "Bolivia", PPPFactor: 0.489086699224027},
	"BR": {Flag: "🇧🇷", Name: "Brazil", PPPFactor: 0.3681444877257887},
	"BS": {Flag: "🇧🇸", Name: "Bahamas", PPPFactor: 1.012},
	"BT": {Flag: "🇧🇹", Name: "Bhutan", PPPFactor: 0.3099333249566606},
	"BW": {Flag: "🇧🇼", Name: "Botswana", PPPFactor: 0.407511338593762},
	"BY": {Flag: "🇧🇾", Name: "Belarus", PPPFactor: 0.26848317471894806},
	"BZ": {Flag: "🇧🇿", Name: "Belize", PPPFactor: 0.565772411205578},
	"CA": {Flag: "🇨🇦", Name: "Canada", PPPFactor: 0.916083836471066},
	"CD": {Flag: "🇨🇩", Name: "Congo - Kinshasa", PPPFactor: 0.5330852034512994},
	"CF": {Flag: "🇨🇫", Name: "Central African Republic", PPPFactor: 0.6075721343428462},
	"CG": {Flag: "🇨🇬", Name: "Congo - Brazzaville", PPPFactor: 0.354072735344592},
	"CH": {Flag: "🇨🇭", Name: "Switzerland", PPPFactor: 1.3608055090674642},
	"CI": {Flag: "🇨🇮", Name: "Côte d’Ivoire", PPPFactor: 0.3988229431263861},
	"CL": {Flag: "🇨🇱", Name: "Chile", PPPFactor: 0.49995709116462034},
	"CM": {Flag: "🇨🇲", Name: "Cameroon", PPPFactor: 0.4000240978978828},
	"CN": {Flag: "🇨🇳", Name: "China", PPPFactor: 0.5076956427487535},
	"CO": {Flag: "🇨🇴", Name: "Colombia", PPPFactor: 0.3531154244600127},
	"CR": {Flag: "🇨🇷", Name: "Costa Rica", PPPFactor: 0.6753878627770903},
	"CV": {Flag: "🇨🇻", Name: "Cape Verde", PPPFactor: 0.4901672962763087},
	"CY": {Flag: "🇨🇾", Name: "Cyprus", PPPFactor: 0.6982638942130199},
	"CZ": {Flag: "🇨🇿", Name: "Czechia", PPPFactor: 0.6039940667848486},
	"DE": {Flag: "🇩🇪", Name: "Germany", PPPFactor: 0.915291861333283},
	"DJ": {Flag: "🇩🇯", Name: "Djibouti", PPPFactor: 0.5553079276177099},
	"DK": {Flag: "🇩🇰", Name: "Denmark", PPPFactor: 1.1598244418740988},
	"DM": {Flag: "🇩🇲", Name: "Dominica", PPPFactor: 0.703779763556641},
	"DO": {Flag: "🇩🇴", Name: "Dominican Republic", PPPFactor: 0.3667838878217303},
	"DZ": {Flag: "🇩🇿", Name: "Algeria", PPPFactor: 0.24737051876873464},
	"EC": {Flag: "🇪🇨", Name: "Ecuador", PPPFactor: 0.526},
	"EE": {Flag: "🇪🇪", Name: "Estonia", PPPFactor: 0.6793918970721275},
	"EG": {Flag: "🇪🇬", Name: "Egypt", PPPFactor: 0.2415737427856597},
	"ER": {Flag: "🇪🇷", Name: "Eritrea", PPPFactor: 0.7475778869713691},
	"ES": {Flag: "🇪🇸", Name: "Spain", PPPFactor: 0.7607773847422262},
	"ET": {Flag: "🇪🇹", Name: "Ethiopia", PPPFactor: 0.30582045929950163},
	"FI": {Flag: "🇫🇮", Name: "Finland", PPPFactor: 1.068626838103034},
	"FJ": {Flag: "🇫🇯", Name: "Fiji", PPPFactor: 0.557978149763211},
	"FM": {Flag: "🇫🇲", Name: "Micronesia", PPPFactor: 1.042},
	"FR": {Flag: "🇫🇷", Name: "France", PPPFactor: 0.9329843586528697},
	"GA": {Flag: "🇬🇦", Name: "Gabon", PPPFactor: 0.431121059901272},
	"GB": {Flag: "🇬🇧", Name: "United Kingdom", PPPFactor: 0.9136472457724181},
	"GD": {Flag: "🇬🇩", Name: "Grenada", PPPFactor: 0.6841686555290374},
	"GE": {Flag: "🇬🇪", Name: "Georgia", PPPFactor: 0.3188601088950709},
	"GH": {Flag: "🇬🇭", Name: "Ghana", PPPFactor: 0.28446004296124805},
	"GM": {Flag: "🇬🇲", Name: "Gambia", PPPFactor: 0.25922779922779926},
	"GN": {Flag: "🇬🇳", Name: "Guinea", PPPFactor: 0.3951803959862645},
	"GQ": {Flag: "🇬🇶", Name: "Equatorial Guinea", PPPFactor: 0.4396981680749835},
	"GR": {Flag: "🇬🇷", Name: "Greece", PPPFactor: 0.6947253947491027},
	"GT": {Flag: "🇬🇹", Name: "Guatemala", PPPFactor: 0.5450108774219214},
	"GW": {Flag: "🇬🇼", Name: "Guinea-Bissau", PPPFactor: 0.4396154538242517},
	"GY": {Flag: "🇬🇾", Name: "Guyana", PPPFactor: 0.5625942504164857},
	"HK": {Flag: "🇭🇰", Name: "Hong Kong SAR China", PPPFactor: 0.7678263842744615},
	"HN": {Flag: "🇭🇳", Name: "Honduras", PPPFactor: 0.4856087748398998},
	"HR": {Flag: "🇭🇷", Name: "Croatia", PPPFactor: 0.5532599138385721},
	"HT": {Flag: "🇭🇹", Name: "Haiti", PPPFactor: 0.30765374752075475},
	"HU": {Flag: "🇭🇺", Name: "Hungary", PPPFactor: 0.45867329793668926},
	"ID": {Flag: "🇮🇩", Name: "Indonesia", PPPFactor: 0.29164809709908357},
	"IE": {Flag: "🇮🇪", Name: "Ireland", PPPFactor: 0.962471854185514},
	"IL": {Flag: "🇮🇱", Name: "Israel", PPPFactor: 1.1526869072998602},
	"IN": {Flag: "🇮🇳", Name: "India", PPPFactor: 0.24760674395730378},
	"IQ": {Flag: "🇮🇶", Name: "Iraq", PPPFactor: 0.31646931831503644},
	"IR": {Flag: "🇮🇷", Name: "Iran", PPPFactor: 0.37445030281439257},
	"IS": {Flag: "🇮🇸", Name: "Iceland", PPPFactor: 1.0521512007545526},
	"IT": {Flag: "🇮🇹", Name: "Italy", PPPFactor: 0.8551373704466884},
	"JM": {Flag: "🇯🇲", Name: "Jamaica", PPPFactor: 0.5034629344924596},
	"JO": {Flag: "🇯🇴", Name: "Jordan", PPPFactor: 0.45557122708039494},
	"JP": {Flag: "🇯🇵", Name: "Japan", PPPFactor: 0.916935532887791},
	"KE": {Flag: "🇰🇪", Name: "Kenya", PPPFactor: 0.49153697946026964},
	"KG": {Flag: "🇰🇬", Name: "Kyrgyzstan", PPPFactor: 0.29299478088513714},
	"KH": {Flag: "🇰🇭", Name: "Cambodia", PPPFactor: 0.3478571763121885},
	"KI": {Flag: "🇰🇮", Name: "Kiribati", PPPFactor: 0.7554011179936546},
	"KM": {Flag: "🇰🇲", Name: "Comoros", PPPFactor: 0.5204263579921743},
	"KN": {Flag: "🇰🇳", Name: "St. Kitts & Nevis", PPPFactor: 0.6012839725444488},
	"KR": {Flag: "🇰🇷", Name: "South Korea", PPPFactor: 0.696960292563453},
	"KW": {Flag: "🇰🇼", Name: "Kuwait", PPPFactor: 0.4216237416655772},
	"KZ": {Flag: "🇰🇿", Name: "Kazakhstan", PPPFactor: 0.28109340318180936},
	"LA": {Flag: "🇱🇦", Name: "Laos", PPPFactor: 0.3141211720202686},
	"LB": {Flag: "🇱🇧", Name: "Lebanon", PPPFactor: 0.6294939657578038},
	"LC": {Flag: "🇱🇨", Name: "St. Lucia", PPPFactor: 0.7385617287376737},
	"LK": {Flag: "🇱🇰", Name: "Sri Lanka", PPPFactor: 0.2745683410455218},
	"LR": {Flag: "🇱🇷", Name: "Liberia", PPPFactor: 0.0024987450329038057},
	"LS": {Flag: "🇱🇸", Name: "Lesotho", PPPFactor: 0.3326433761134783},
	"LT": {Flag: "🇱🇹", Name: "Lithuania", PPPFactor: 0.5508264165497979},
	"LU": {Flag: "🇱🇺", Name: "Luxembourg", PPPFactor: 1.0698063379243399},
	"LV": {Flag: "🇱🇻", Name: "Latvia", PPPFactor: 0.6062629081511693},
	"LY": {Flag: "🇱🇾", Name: "Libya", PPPFactor: 0.5745744238356278},
	"MA": {Flag: "🇲🇦", Name: "Morocco", PPPFactor: 0.3823178640305437},
	"MD": {Flag: "🇲🇩", Name: "Moldova", PPPFactor: 0.4615578504934468},
	"ME": {Flag: "🇲🇪", Name: "Montenegro", PPPFactor: 0.45174843156011263},
	"MG": {Flag: "🇲🇬", Name: "Madagascar", PPPFactor: 0.2570109745425288},
	"MH": {Flag: "🇲🇭", Name: "Marshall Islands", PPPFactor: 1.02},
	"MK": {Flag: "🇲🇰", Name: "Macedonia", PPPFactor: 0.3883271188612982},
	"ML": {Flag: "🇲🇱", Name: "Mali", PPPFactor: 0.3893701427764487},
	"MM": {Flag: "🇲🇲", Name: "Myanmar", PPPFactor: 0.21552962785453414},
	"MN": {Flag: "🇲🇳", Name: "Mongolia", PPPFactor: 0.2742069039954599},
	"MO": {Flag: "🇲🇴", Name: "Macau SAR China", PPPFactor: 0.7108104541348834},
	"MR": {Flag: "🇲🇷", Name: "Mauritania", PPPFactor: 0.29672268907563026},
	"MT": {Flag: "🇲🇹", Name: "Malta", PPPFactor: 0.6829303965360448},
	"MU": {Flag: "🇲🇺", Name: "Mauritius", PPPFactor: 0.41074627310790973},
	"MV": {Flag: "🇲🇻", Name: "Maldives", PPPFactor: 0.6678049179020452},
	"MW": {Flag: "🇲🇼", Name: "Malawi", PPPFactor: 0.30325042321745815},
	"MX": {Flag: "🇲🇽", Name: "Mexico", PPPFactor: 0.42374273500998694},
	"MY": {Flag: "🇲🇾", Name: "Malaysia", PPPFactor: 0.3433014354066986},
	"MZ": {Flag: "🇲🇿", Name: "Mozambique", PPPFactor: 0.3258641239570918},
	"NA": {Flag: "🇳🇦", Name: "Namibia", PPPFactor: 0.4040922190201729},
	"NE": {Flag: "🇳🇪", Name: "Niger", PPPFactor: 0.3930976784670365},
	"NG": {Flag: "🇳🇬", Name: "Nigeria", PPPFactor: 0.30794525509676085},
	"NI": {Flag: "🇳🇮", Name: "Nicaragua", PPPFactor: 0.3480611391522475},
	"NL": {Flag: "🇳🇱", Name: "Netherlands", PPPFactor: 0.9388818577593986},
	"NO": {Flag: "🇳🇴", Name: "Norway", PPPFactor: 0.9891792908273681},
	"NP": {Flag: "🇳🇵", Name: "Nepal", PPPFactor: 0.30092657707413323},
	"NR": {Flag: "🇳🇷", Name: "Nauru", PPPFactor: 0.6752068760834278},
	"NZ": {Flag: "🇳🇿", Name: "New Zealand", PPPFactor: 0.9744077366666362},
	"OM": {Flag: "🇴🇲", Name: "Oman", PPPFactor: 0.8895486689121983},
	"PA": {Flag: "🇵🇦", Name: "Panama", PPPFactor: 0.609},
	"PE": {Flag: "🇵🇪", Name: "Peru", PPPFactor: 0.45800396411298255},
	"PG": {Flag: "🇵🇬", Name: "Papua New Guinea", PPPFactor: 0.6343352868180542},
	"PH": {Flag: "🇵🇭", Name: "Philippines", PPPFactor: 0.3835260336846776},
	"PK": {Flag: "🇵🇰", Name: "Pakistan", PPPFactor: 0.18718477707758804},
	"PL": {Flag: "🇵🇱", Name: "Poland", PPPFactor: 0.4690922690602127},
	"PR": {Flag: "🇵🇷", Name: "Puerto Rico", PPPFactor: 0.792},
	"PT": {Flag: "🇵🇹", Name: "Portugal", PPPFactor: 0.7230333904604413},
	"PW": {Flag: "🇵🇼", Name: "Palau", PPPFactor: 1.082},
	"PY": {Flag: "🇵🇾", Name: "Paraguay", PPPFactor: 0.3668348098288212},
	"QA": {Flag: "🇶🇦", Name: "Qatar", PPPFactor: 0.5215846840775294},
	"RO": {Flag: "🇷🇴", Name: "Romania", PPPFactor: 0.4551656920077973},
	"RS": {Flag: "🇷🇸", Name: "Serbia", PPPFactor: 0.4207342762563948},
	"RU": {Flag: "🇷🇺", Name: "Russia", PPPFactor: 0.332206642796331},
	"RW": {Flag: "🇷🇼", Name: "Rwanda", PPPFactor: 0.3177021866113003},
	"SA": {Flag: "🇸🇦", Name: "Saudi Arabia", PPPFactor: 0.3959524857017158},
	"SB": {Flag: "🇸🇧", Name: "Solomon Islands", PPPFactor: 0.9815416216354858},
	"SC": {Flag: "🇸🇨", Name: "Seychelles", PPPFactor: 0.42821088053841844},
	"SD": {Flag: "🇸🇩", Name: "Sudan", PPPFactor: 0.20341772151898735},
	"SE": {Flag: "🇸🇪", Name: "Sweden", PPPFactor: 1.0074408731532616},
	"SG": {Flag: "🇸🇬", Name: "Singapore", PPPFactor: 0.6250867161770397},
	"SI": {Flag: "🇸🇮", Name: "Slovenia", PPPFactor: 0.7112383922473835},
	"SK": {Flag: "🇸🇰", Name: "Slovakia", PPPFactor: 0.5614419149415498},
	"SL": {Flag: "🇸🇱", Name: "Sierra Leone", PPPFactor: 0.28573192868773706},
	"SM": {Flag: "🇸🇲", Name: "San Marino", PPPFactor: 0.8067778777731516},
	"SN": {Flag: "🇸🇳", Name: "Senegal", PPPFactor: 0.4031708356974625},
	"SO": {Flag: "🇸🇴", Name: "Somalia", PPPFactor: 0.0006155025422040817},
	"SR": {Flag: "🇸🇷", Name: "Suriname", PPPFactor: 0.4014481094127112},
	"SS": {Flag: "🇸🇸", Name: "South Sudan", PPPFactor: 0.24715185014586216},
	"ST": {Flag: "🇸🇹", Name: "São Tomé & Príncipe", PPPFactor: 0.6362073674820844},
	"SV": {Flag: "🇸🇻", Name: "El Salvador", PPPFactor: 0.484},
	"SZ": {Flag: "🇸🇿", Name: "Swaziland", PPPFactor: 0.3113055790015704},
	"TD": {Flag: "🇹🇩", Name: "Chad", PPPFactor: 0.3646565631664926},
	"TG": {Flag: "🇹🇬", Name: "Togo", PPPFactor: 0.38549875621502294},
	"TH": {Flag: "🇹🇭", Name: "Thailand", PPPFactor: 0.39146515289572453},
	"TJ": {Flag: "🇹🇯", Name: "Tajikistan", PPPFactor: 0.22242501390156336},
	"TL": {Flag: "🇹🇱", Name: "Timor-Leste", PPPFactor: 0.436},
	"TM": {Flag: "🇹🇲", Name: "Turkmenistan", PPPFactor: 0.411965811965812},
	"TN": {Flag: "🇹🇳", Name: "Tunisia", PPPFactor: 0.280849402838007},
	"TO": {Flag: "🇹🇴", Name: "Tonga", PPPFactor: 0.74907676507222},
	"TR": {Flag: "🇹🇷", Name: "Turkey", PPPFactor: 0.24151097777171687},
	"TT": {Flag: "🇹🇹", Name: "Trinidad & Tobago", PPPFactor: 0.49801084257662676},
	"TV": {Flag: "🇹🇻", Name: "Tuvalu", PPPFactor: 0.928677962121109},
	"TW": {Flag: "🇹🇼", Name: "Taiwan", PPPFactor: 0.4781987619889803},
	"TZ": {Flag: "🇹🇿", Name: "Tanzania", PPPFactor: 0.32893922413793103},
	"UA": {Flag: "🇺🇦", Name: "Ukraine", PPPFactor: 0.3454716648374633},
	"UG": {Flag: "🇺🇬", Name: "Uganda", PPPFactor: 0.3017517934809306},
	"US": {Flag: "🇺🇸", Name: "United States", PPPFactor: 1.0},
	"UY": {Flag: "🇺🇾", Name: "Uruguay", PPPFactor: 0.5553610132277511},
	"UZ": {Flag: "🇺🇿", Name: "Uzbekistan", PPPFactor: 0.15505357654108406},
	"VC": {Flag: "🇻🇨", Name: "St. Vincent & Grenadines", PPPFactor: 0.6290355405080387},
	"VE": {Flag: "🇻🇪", Name: "Venezuela", PPPFactor: 0.36},
	"VN": {Flag: "🇻🇳", Name: "Vietnam", PPPFactor: 0.3395738229287295},
	"VU": {Flag: "🇻🇺", Name: "Vanuatu", PPPFactor: 1.0926770843038047},
	"WS": {Flag: "🇼🇸", Name: "Samoa", PPPFactor: 0.7353124737591035},
	"YE": {Flag: "🇾🇪", Name: "Yemen", PPPFactor: 0.1},
	"ZA": {Flag: "🇿🇦", Name: "South Africa", PPPFactor: 0.37111104246240073},
	"ZM": {Flag: "🇿🇲", Name: "Zambia", PPPFactor: 0.21988570194551554},
	"ZW": {Flag: "🇿🇼", Name: "Zimbabwe", PPPFactor: 0.1723092340777006},
}

// countriesCatalog holds the 261-entry country and territory flag/name catalog.
var countriesCatalog = []Country{
	{Code: "AC", Emoji: "🇦🇨", Name: "Ascension Island"},
	{Code: "AD", Emoji: "🇦🇩", Name: "Andorra"},
	{Code: "AE", Emoji: "🇦🇪", Name: "United Arab Emirates"},
	{Code: "AF", Emoji: "🇦🇫", Name: "Afghanistan"},
	{Code: "AG", Emoji: "🇦🇬", Name: "Antigua & Barbuda"},
	{Code: "AI", Emoji: "🇦🇮", Name: "Anguilla"},
	{Code: "AL", Emoji: "🇦🇱", Name: "Albania"},
	{Code: "AM", Emoji: "🇦🇲", Name: "Armenia"},
	{Code: "AO", Emoji: "🇦🇴", Name: "Angola"},
	{Code: "AQ", Emoji: "🇦🇶", Name: "Antarctica"},
	{Code: "AR", Emoji: "🇦🇷", Name: "Argentina"},
	{Code: "AS", Emoji: "🇦🇸", Name: "American Samoa"},
	{Code: "AT", Emoji: "🇦🇹", Name: "Austria"},
	{Code: "AU", Emoji: "🇦🇺", Name: "Australia"},
	{Code: "AW", Emoji: "🇦🇼", Name: "Aruba"},
	{Code: "AX", Emoji: "🇦🇽", Name: "Åland Islands"},
	{Code: "AZ", Emoji: "🇦🇿", Name: "Azerbaijan"},
	{Code: "BA", Emoji: "🇧🇦", Name: "Bosnia & Herzegovina"},
	{Code: "BB", Emoji: "🇧🇧", Name: "Barbados"},
	{Code: "BD", Emoji: "🇧🇩", Name: "Bangladesh"},
	{Code: "BE", Emoji: "🇧🇪", Name: "Belgium"},
	{Code: "BF", Emoji: "🇧🇫", Name: "Burkina Faso"},
	{Code: "BG", Emoji: "🇧🇬", Name: "Bulgaria"},
	{Code: "BH", Emoji: "🇧🇭", Name: "Bahrain"},
	{Code: "BI", Emoji: "🇧🇮", Name: "Burundi"},
	{Code: "BJ", Emoji: "🇧🇯", Name: "Benin"},
	{Code: "BL", Emoji: "🇧🇱", Name: "St. Barthélemy"},
	{Code: "BM", Emoji: "🇧🇲", Name: "Bermuda"},
	{Code: "BN", Emoji: "🇧🇳", Name: "Brunei"},
	{Code: "BO", Emoji: "🇧🇴", Name: "Bolivia"},
	{Code: "BQ", Emoji: "🇧🇶", Name: "Caribbean Netherlands"},
	{Code: "BR", Emoji: "🇧🇷", Name: "Brazil"},
	{Code: "BS", Emoji: "🇧🇸", Name: "Bahamas"},
	{Code: "BT", Emoji: "🇧🇹", Name: "Bhutan"},
	{Code: "BV", Emoji: "🇧🇻", Name: "Bouvet Island"},
	{Code: "BW", Emoji: "🇧🇼", Name: "Botswana"},
	{Code: "BY", Emoji: "🇧🇾", Name: "Belarus"},
	{Code: "BZ", Emoji: "🇧🇿", Name: "Belize"},
	{Code: "CA", Emoji: "🇨🇦", Name: "Canada"},
	{Code: "CC", Emoji: "🇨🇨", Name: "Cocos (Keeling) Islands"},
	{Code: "CD", Emoji: "🇨🇩", Name: "Congo - Kinshasa"},
	{Code: "CF", Emoji: "🇨🇫", Name: "Central African Republic"},
	{Code: "CG", Emoji: "🇨🇬", Name: "Congo - Brazzaville"},
	{Code: "CH", Emoji: "🇨🇭", Name: "Switzerland"},
	{Code: "CI", Emoji: "🇨🇮", Name: "Côte d’Ivoire"},
	{Code: "CK", Emoji: "🇨🇰", Name: "Cook Islands"},
	{Code: "CL", Emoji: "🇨🇱", Name: "Chile"},
	{Code: "CM", Emoji: "🇨🇲", Name: "Cameroon"},
	{Code: "CN", Emoji: "🇨🇳", Name: "China"},
	{Code: "CO", Emoji: "🇨🇴", Name: "Colombia"},
	{Code: "CP", Emoji: "🇨🇵", Name: "Clipperton Island"},
	{Code: "CR", Emoji: "🇨🇷", Name: "Costa Rica"},
	{Code: "CU", Emoji: "🇨🇺", Name: "Cuba"},
	{Code: "CV", Emoji: "🇨🇻", Name: "Cape Verde"},
	{Code: "CW", Emoji: "🇨🇼", Name: "Curaçao"},
	{Code: "CX", Emoji: "🇨🇽", Name: "Christmas Island"},
	{Code: "CY", Emoji: "🇨🇾", Name: "Cyprus"},
	{Code: "CZ", Emoji: "🇨🇿", Name: "Czechia"},
	{Code: "DE", Emoji: "🇩🇪", Name: "Germany"},
	{Code: "DG", Emoji: "🇩🇬", Name: "Diego Garcia"},
	{Code: "DJ", Emoji: "🇩🇯", Name: "Djibouti"},
	{Code: "DK", Emoji: "🇩🇰", Name: "Denmark"},
	{Code: "DM", Emoji: "🇩🇲", Name: "Dominica"},
	{Code: "DO", Emoji: "🇩🇴", Name: "Dominican Republic"},
	{Code: "DZ", Emoji: "🇩🇿", Name: "Algeria"},
	{Code: "EA", Emoji: "🇪🇦", Name: "Ceuta & Melilla"},
	{Code: "EC", Emoji: "🇪🇨", Name: "Ecuador"},
	{Code: "EE", Emoji: "🇪🇪", Name: "Estonia"},
	{Code: "EG", Emoji: "🇪🇬", Name: "Egypt"},
	{Code: "EH", Emoji: "🇪🇭", Name: "Western Sahara"},
	{Code: "ER", Emoji: "🇪🇷", Name: "Eritrea"},
	{Code: "ES", Emoji: "🇪🇸", Name: "Spain"},
	{Code: "ET", Emoji: "🇪🇹", Name: "Ethiopia"},
	{Code: "EU", Emoji: "🇪🇺", Name: "European Union"},
	{Code: "FI", Emoji: "🇫🇮", Name: "Finland"},
	{Code: "FJ", Emoji: "🇫🇯", Name: "Fiji"},
	{Code: "FK", Emoji: "🇫🇰", Name: "Falkland Islands"},
	{Code: "FM", Emoji: "🇫🇲", Name: "Micronesia"},
	{Code: "FO", Emoji: "🇫🇴", Name: "Faroe Islands"},
	{Code: "FR", Emoji: "🇫🇷", Name: "France"},
	{Code: "GA", Emoji: "🇬🇦", Name: "Gabon"},
	{Code: "GB", Emoji: "🇬🇧", Name: "United Kingdom"},
	{Code: "GD", Emoji: "🇬🇩", Name: "Grenada"},
	{Code: "GE", Emoji: "🇬🇪", Name: "Georgia"},
	{Code: "GF", Emoji: "🇬🇫", Name: "French Guiana"},
	{Code: "GG", Emoji: "🇬🇬", Name: "Guernsey"},
	{Code: "GH", Emoji: "🇬🇭", Name: "Ghana"},
	{Code: "GI", Emoji: "🇬🇮", Name: "Gibraltar"},
	{Code: "GL", Emoji: "🇬🇱", Name: "Greenland"},
	{Code: "GM", Emoji: "🇬🇲", Name: "Gambia"},
	{Code: "GN", Emoji: "🇬🇳", Name: "Guinea"},
	{Code: "GP", Emoji: "🇬🇵", Name: "Guadeloupe"},
	{Code: "GQ", Emoji: "🇬🇶", Name: "Equatorial Guinea"},
	{Code: "GR", Emoji: "🇬🇷", Name: "Greece"},
	{Code: "GS", Emoji: "🇬🇸", Name: "South Georgia & South Sandwich Islands"},
	{Code: "GT", Emoji: "🇬🇹", Name: "Guatemala"},
	{Code: "GU", Emoji: "🇬🇺", Name: "Guam"},
	{Code: "GW", Emoji: "🇬🇼", Name: "Guinea-Bissau"},
	{Code: "GY", Emoji: "🇬🇾", Name: "Guyana"},
	{Code: "HK", Emoji: "🇭🇰", Name: "Hong Kong SAR China"},
	{Code: "HM", Emoji: "🇭🇲", Name: "Heard & McDonald Islands"},
	{Code: "HN", Emoji: "🇭🇳", Name: "Honduras"},
	{Code: "HR", Emoji: "🇭🇷", Name: "Croatia"},
	{Code: "HT", Emoji: "🇭🇹", Name: "Haiti"},
	{Code: "HU", Emoji: "🇭🇺", Name: "Hungary"},
	{Code: "IC", Emoji: "🇮🇨", Name: "Canary Islands"},
	{Code: "ID", Emoji: "🇮🇩", Name: "Indonesia"},
	{Code: "IE", Emoji: "🇮🇪", Name: "Ireland"},
	{Code: "IL", Emoji: "🇮🇱", Name: "Israel"},
	{Code: "IM", Emoji: "🇮🇲", Name: "Isle of Man"},
	{Code: "IN", Emoji: "🇮🇳", Name: "India"},
	{Code: "IO", Emoji: "🇮🇴", Name: "British Indian Ocean Territory"},
	{Code: "IQ", Emoji: "🇮🇶", Name: "Iraq"},
	{Code: "IR", Emoji: "🇮🇷", Name: "Iran"},
	{Code: "IS", Emoji: "🇮🇸", Name: "Iceland"},
	{Code: "IT", Emoji: "🇮🇹", Name: "Italy"},
	{Code: "JE", Emoji: "🇯🇪", Name: "Jersey"},
	{Code: "JM", Emoji: "🇯🇲", Name: "Jamaica"},
	{Code: "JO", Emoji: "🇯🇴", Name: "Jordan"},
	{Code: "JP", Emoji: "🇯🇵", Name: "Japan"},
	{Code: "KE", Emoji: "🇰🇪", Name: "Kenya"},
	{Code: "KG", Emoji: "🇰🇬", Name: "Kyrgyzstan"},
	{Code: "KH", Emoji: "🇰🇭", Name: "Cambodia"},
	{Code: "KI", Emoji: "🇰🇮", Name: "Kiribati"},
	{Code: "KM", Emoji: "🇰🇲", Name: "Comoros"},
	{Code: "KN", Emoji: "🇰🇳", Name: "St. Kitts & Nevis"},
	{Code: "KP", Emoji: "🇰🇵", Name: "North Korea"},
	{Code: "KR", Emoji: "🇰🇷", Name: "South Korea"},
	{Code: "KW", Emoji: "🇰🇼", Name: "Kuwait"},
	{Code: "KY", Emoji: "🇰🇾", Name: "Cayman Islands"},
	{Code: "KZ", Emoji: "🇰🇿", Name: "Kazakhstan"},
	{Code: "LA", Emoji: "🇱🇦", Name: "Laos"},
	{Code: "LB", Emoji: "🇱🇧", Name: "Lebanon"},
	{Code: "LC", Emoji: "🇱🇨", Name: "St. Lucia"},
	{Code: "LI", Emoji: "🇱🇮", Name: "Liechtenstein"},
	{Code: "LK", Emoji: "🇱🇰", Name: "Sri Lanka"},
	{Code: "LR", Emoji: "🇱🇷", Name: "Liberia"},
	{Code: "LS", Emoji: "🇱🇸", Name: "Lesotho"},
	{Code: "LT", Emoji: "🇱🇹", Name: "Lithuania"},
	{Code: "LU", Emoji: "🇱🇺", Name: "Luxembourg"},
	{Code: "LV", Emoji: "🇱🇻", Name: "Latvia"},
	{Code: "LY", Emoji: "🇱🇾", Name: "Libya"},
	{Code: "MA", Emoji: "🇲🇦", Name: "Morocco"},
	{Code: "MC", Emoji: "🇲🇨", Name: "Monaco"},
	{Code: "MD", Emoji: "🇲🇩", Name: "Moldova"},
	{Code: "ME", Emoji: "🇲🇪", Name: "Montenegro"},
	{Code: "MF", Emoji: "🇲🇫", Name: "St. Martin"},
	{Code: "MG", Emoji: "🇲🇬", Name: "Madagascar"},
	{Code: "MH", Emoji: "🇲🇭", Name: "Marshall Islands"},
	{Code: "MK", Emoji: "🇲🇰", Name: "Macedonia"},
	{Code: "ML", Emoji: "🇲🇱", Name: "Mali"},
	{Code: "MM", Emoji: "🇲🇲", Name: "Myanmar (Burma)"},
	{Code: "MN", Emoji: "🇲🇳", Name: "Mongolia"},
	{Code: "MO", Emoji: "🇲🇴", Name: "Macao SAR China"},
	{Code: "MP", Emoji: "🇲🇵", Name: "Northern Mariana Islands"},
	{Code: "MQ", Emoji: "🇲🇶", Name: "Martinique"},
	{Code: "MR", Emoji: "🇲🇷", Name: "Mauritania"},
	{Code: "MS", Emoji: "🇲🇸", Name: "Montserrat"},
	{Code: "MT", Emoji: "🇲🇹", Name: "Malta"},
	{Code: "MU", Emoji: "🇲🇺", Name: "Mauritius"},
	{Code: "MV", Emoji: "🇲🇻", Name: "Maldives"},
	{Code: "MW", Emoji: "🇲🇼", Name: "Malawi"},
	{Code: "MX", Emoji: "🇲🇽", Name: "Mexico"},
	{Code: "MY", Emoji: "🇲🇾", Name: "Malaysia"},
	{Code: "MZ", Emoji: "🇲🇿", Name: "Mozambique"},
	{Code: "NA", Emoji: "🇳🇦", Name: "Namibia"},
	{Code: "NC", Emoji: "🇳🇨", Name: "New Caledonia"},
	{Code: "NE", Emoji: "🇳🇪", Name: "Niger"},
	{Code: "NF", Emoji: "🇳🇫", Name: "Norfolk Island"},
	{Code: "NG", Emoji: "🇳🇬", Name: "Nigeria"},
	{Code: "NI", Emoji: "🇳🇮", Name: "Nicaragua"},
	{Code: "NL", Emoji: "🇳🇱", Name: "Netherlands"},
	{Code: "NO", Emoji: "🇳🇴", Name: "Norway"},
	{Code: "NP", Emoji: "🇳🇵", Name: "Nepal"},
	{Code: "NR", Emoji: "🇳🇷", Name: "Nauru"},
	{Code: "NU", Emoji: "🇳🇺", Name: "Niue"},
	{Code: "NZ", Emoji: "🇳🇿", Name: "New Zealand"},
	{Code: "OM", Emoji: "🇴🇲", Name: "Oman"},
	{Code: "PA", Emoji: "🇵🇦", Name: "Panama"},
	{Code: "PE", Emoji: "🇵🇪", Name: "Peru"},
	{Code: "PF", Emoji: "🇵🇫", Name: "French Polynesia"},
	{Code: "PG", Emoji: "🇵🇬", Name: "Papua New Guinea"},
	{Code: "PH", Emoji: "🇵🇭", Name: "Philippines"},
	{Code: "PK", Emoji: "🇵🇰", Name: "Pakistan"},
	{Code: "PL", Emoji: "🇵🇱", Name: "Poland"},
	{Code: "PM", Emoji: "🇵🇲", Name: "St. Pierre & Miquelon"},
	{Code: "PN", Emoji: "🇵🇳", Name: "Pitcairn Islands"},
	{Code: "PR", Emoji: "🇵🇷", Name: "Puerto Rico"},
	{Code: "PS", Emoji: "🇵🇸", Name: "Palestinian Territories"},
	{Code: "PT", Emoji: "🇵🇹", Name: "Portugal"},
	{Code: "PW", Emoji: "🇵🇼", Name: "Palau"},
	{Code: "PY", Emoji: "🇵🇾", Name: "Paraguay"},
	{Code: "QA", Emoji: "🇶🇦", Name: "Qatar"},
	{Code: "RE", Emoji: "🇷🇪", Name: "Réunion"},
	{Code: "RO", Emoji: "🇷🇴", Name: "Romania"},
	{Code: "RS", Emoji: "🇷🇸", Name: "Serbia"},
	{Code: "RU", Emoji: "🇷🇺", Name: "Russia"},
	{Code: "RW", Emoji: "🇷🇼", Name: "Rwanda"},
	{Code: "SA", Emoji: "🇸🇦", Name: "Saudi Arabia"},
	{Code: "SB", Emoji: "🇸🇧", Name: "Solomon Islands"},
	{Code: "SC", Emoji: "🇸🇨", Name: "Seychelles"},
	{Code: "SD", Emoji: "🇸🇩", Name: "Sudan"},
	{Code: "SE", Emoji: "🇸🇪", Name: "Sweden"},
	{Code: "SG", Emoji: "🇸🇬", Name: "Singapore"},
	{Code: "SH", Emoji: "🇸🇭", Name: "St. Helena"},
	{Code: "SI", Emoji: "🇸🇮", Name: "Slovenia"},
	{Code: "SJ", Emoji: "🇸🇯", Name: "Svalbard & Jan Mayen"},
	{Code: "SK", Emoji: "🇸🇰", Name: "Slovakia"},
	{Code: "SL", Emoji: "🇸🇱", Name: "Sierra Leone"},
	{Code: "SM", Emoji: "🇸🇲", Name: "San Marino"},
	{Code: "SN", Emoji: "🇸🇳", Name: "Senegal"},
	{Code: "SO", Emoji: "🇸🇴", Name: "Somalia"},
	{Code: "SR", Emoji: "🇸🇷", Name: "Suriname"},
	{Code: "SS", Emoji: "🇸🇸", Name: "South Sudan"},
	{Code: "ST", Emoji: "🇸🇹", Name: "São Tomé & Príncipe"},
	{Code: "SV", Emoji: "🇸🇻", Name: "El Salvador"},
	{Code: "SX", Emoji: "🇸🇽", Name: "Sint Maarten"},
	{Code: "SY", Emoji: "🇸🇾", Name: "Syria"},
	{Code: "SZ", Emoji: "🇸🇿", Name: "Eswatini"},
	{Code: "TA", Emoji: "🇹🇦", Name: "Tristan da Cunha"},
	{Code: "TC", Emoji: "🇹🇨", Name: "Turks & Caicos Islands"},
	{Code: "TD", Emoji: "🇹🇩", Name: "Chad"},
	{Code: "TF", Emoji: "🇹🇫", Name: "French Southern Territories"},
	{Code: "TG", Emoji: "🇹🇬", Name: "Togo"},
	{Code: "TH", Emoji: "🇹🇭", Name: "Thailand"},
	{Code: "TJ", Emoji: "🇹🇯", Name: "Tajikistan"},
	{Code: "TK", Emoji: "🇹🇰", Name: "Tokelau"},
	{Code: "TL", Emoji: "🇹🇱", Name: "Timor-Leste"},
	{Code: "TM", Emoji: "🇹🇲", Name: "Turkmenistan"},
	{Code: "TN", Emoji: "🇹🇳", Name: "Tunisia"},
	{Code: "TO", Emoji: "🇹🇴", Name: "Tonga"},
	{Code: "TR", Emoji: "🇹🇷", Name: "Turkey"},
	{Code: "TT", Emoji: "🇹🇹", Name: "Trinidad & Tobago"},
	{Code: "TV", Emoji: "🇹🇻", Name: "Tuvalu"},
	{Code: "TW", Emoji: "🇹🇼", Name: "Taiwan"},
	{Code: "TZ", Emoji: "🇹🇿", Name: "Tanzania"},
	{Code: "UA", Emoji: "🇺🇦", Name: "Ukraine"},
	{Code: "UG", Emoji: "🇺🇬", Name: "Uganda"},
	{Code: "UM", Emoji: "🇺🇲", Name: "U.S. Outlying Islands"},
	{Code: "UN", Emoji: "🇺🇳", Name: "United Nations"},
	{Code: "US", Emoji: "🇺🇸", Name: "United States"},
	{Code: "UY", Emoji: "🇺🇾", Name: "Uruguay"},
	{Code: "UZ", Emoji: "🇺🇿", Name: "Uzbekistan"},
	{Code: "VA", Emoji: "🇻🇦", Name: "Vatican City"},
	{Code: "VC", Emoji: "🇻🇨", Name: "St. Vincent & Grenadines"},
	{Code: "VE", Emoji: "🇻🇪", Name: "Venezuela"},
	{Code: "VG", Emoji: "🇻🇬", Name: "British Virgin Islands"},
	{Code: "VI", Emoji: "🇻🇮", Name: "U.S. Virgin Islands"},
	{Code: "VN", Emoji: "🇻🇳", Name: "Vietnam"},
	{Code: "VU", Emoji: "🇻🇺", Name: "Vanuatu"},
	{Code: "WF", Emoji: "🇼🇫", Name: "Wallis & Futuna"},
	{Code: "WS", Emoji: "🇼🇸", Name: "Samoa"},
	{Code: "XK", Emoji: "🇽🇰", Name: "Kosovo"},
	{Code: "YE", Emoji: "🇾🇪", Name: "Yemen"},
	{Code: "YT", Emoji: "🇾🇹", Name: "Mayotte"},
	{Code: "ZA", Emoji: "🇿🇦", Name: "South Africa"},
	{Code: "ZM", Emoji: "🇿🇲", Name: "Zambia"},
	{Code: "ZW", Emoji: "🇿🇼", Name: "Zimbabwe"},
	{Code: "ENGLAND", Emoji: "🏴󠁧󠁢󠁥󠁮󠁧󠁿", Name: "England"},
	{Code: "SCOTLAND", Emoji: "🏴󠁧󠁢󠁳󠁣󠁴󠁿", Name: "Scotland"},
	{Code: "WALES", Emoji: "🏴󠁧󠁢󠁷󠁬󠁳󠁿", Name: "Wales"},
}
