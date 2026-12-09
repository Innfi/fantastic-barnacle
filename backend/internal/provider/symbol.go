package provider

import (
	"fmt"
	"regexp"
	"strings"
)

// Market identifies the listing venue of a symbol.
type Market string

const (
	MarketUS Market = "US" // NYSE / NASDAQ / AMEX
	MarketKS Market = "KS" // KRX KOSPI
	MarketKQ Market = "KQ" // KRX KOSDAQ
)

// Region groups markets that share trading hours.
type Region string

const (
	RegionUS Region = "US"
	RegionKR Region = "KR"
)

// Region returns the trading-hours region of the market.
func (m Market) Region() Region {
	if m == MarketKS || m == MarketKQ {
		return RegionKR
	}
	return RegionUS
}

// Symbol is the canonical, source-independent identifier used everywhere in
// the app (API, cache keys, frontend). Canonical string forms:
//
//	US: "AAPL", "BRK-B"
//	KR: "005930.KS", "<code>.KQ"
type Symbol struct {
	Code   string
	Market Market
}

var (
	usCode = regexp.MustCompile(`^[A-Z]{1,5}(-[A-Z]{1,2})?$`)
	krCode = regexp.MustCompile(`^[0-9][0-9A-Z]{5}$`) // KRX codes: 6 chars, newer listings may include letters
)

// ParseSymbol parses a canonical symbol string, case-insensitively.
// Bare Korean codes ("005930") are rejected: they are ambiguous between KOSPI
// and KOSDAQ and must be resolved through Provider.Search first.
func ParseSymbol(s string) (Symbol, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if code, suffix, ok := cutLast(s, "."); ok && (suffix == "KS" || suffix == "KQ") {
		if !krCode.MatchString(code) {
			return Symbol{}, fmt.Errorf("%w: %q: Korean code must be 6 characters", ErrInvalidSymbol, s)
		}
		return Symbol{Code: code, Market: Market(suffix)}, nil
	}
	if IsBareKRCode(s) {
		return Symbol{}, fmt.Errorf("%w: %q: add .KS (KOSPI) or .KQ (KOSDAQ), or use search", ErrInvalidSymbol, s)
	}
	if !usCode.MatchString(s) {
		return Symbol{}, fmt.Errorf("%w: %q", ErrInvalidSymbol, s)
	}
	return Symbol{Code: s, Market: MarketUS}, nil
}

// MustParseSymbol is ParseSymbol for constants and tests; it panics on error.
func MustParseSymbol(s string) Symbol {
	sym, err := ParseSymbol(s)
	if err != nil {
		panic(err)
	}
	return sym
}

// IsBareKRCode reports whether s looks like a Korean code without market suffix.
func IsBareKRCode(s string) bool {
	return krCode.MatchString(strings.ToUpper(strings.TrimSpace(s)))
}

// String returns the canonical form.
func (s Symbol) String() string {
	if s.Market == MarketUS {
		return s.Code
	}
	return s.Code + "." + string(s.Market)
}

// MarshalText makes Symbol encode as its canonical string in JSON (also as map key).
func (s Symbol) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText parses a canonical string.
func (s *Symbol) UnmarshalText(b []byte) error {
	v, err := ParseSymbol(string(b))
	if err != nil {
		return err
	}
	*s = v
	return nil
}

func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}
