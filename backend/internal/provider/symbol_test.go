package provider

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestParseSymbol(t *testing.T) {
	valid := map[string]Symbol{
		"AAPL":      {"AAPL", MarketUS},
		" aapl ":    {"AAPL", MarketUS},
		"BRK-B":     {"BRK-B", MarketUS},
		"F":         {"F", MarketUS},
		"005930.KS": {"005930", MarketKS},
		"005930.ks": {"005930", MarketKS},
		"123450.KQ": {"123450", MarketKQ},
		"0126Z0.KS": {"0126Z0", MarketKS}, // alphanumeric KRX code
		"^GSPC":     {"^GSPC", MarketIX},
		"^vix":      {"^VIX", MarketIX},
		"^KS11":     {"^KS11", MarketIX},
		" ^kq11 ":   {"^KQ11", MarketIX},
	}
	for in, want := range valid {
		got, err := ParseSymbol(in)
		if err != nil || got != want {
			t.Errorf("ParseSymbol(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}

	invalid := []string{
		"", "005930", "05930.KS", "0059300.KS", "ABC.KS", "TOOLONG", "AAPL.US",
		"BRK.B", "AA PL", "12AB", "005930.KX",
		"^N225", "^SPX", "^", "^GSPC.KS",
	}
	for _, in := range invalid {
		if got, err := ParseSymbol(in); !errors.Is(err, ErrInvalidSymbol) {
			t.Errorf("ParseSymbol(%q) = %+v, %v; want ErrInvalidSymbol", in, got, err)
		}
	}
}

func TestSymbolRoundTrip(t *testing.T) {
	for _, s := range []string{"AAPL", "BRK-B", "005930.KS", "123450.KQ", "^GSPC", "^KS11"} {
		sym := MustParseSymbol(s)
		if sym.String() != s {
			t.Errorf("String() = %q, want %q", sym.String(), s)
		}
		b, _ := json.Marshal(map[Symbol]Symbol{sym: sym})
		var back map[Symbol]Symbol
		if err := json.Unmarshal(b, &back); err != nil || back[sym] != sym {
			t.Errorf("JSON round trip %s: %s, %v", s, b, err)
		}
	}
}

func TestRegion(t *testing.T) {
	if MarketUS.Region() != RegionUS || MarketKS.Region() != RegionKR || MarketKQ.Region() != RegionKR {
		t.Fatal("wrong region mapping")
	}
	for s, want := range map[string]Region{"AAPL": RegionUS, "005930.KS": RegionKR, "^GSPC": RegionUS, "^VIX": RegionUS, "^KS11": RegionKR, "^KQ11": RegionKR} {
		if got := MustParseSymbol(s).Region(); got != want {
			t.Errorf("%s.Region() = %s, want %s", s, got, want)
		}
	}
	if !MustParseSymbol("^VIX").IsIndex() || MustParseSymbol("SPY").IsIndex() {
		t.Error("IsIndex wrong")
	}
}

func TestIsBareKRCode(t *testing.T) {
	for s, want := range map[string]bool{"005930": true, " 005930 ": true, "0126z0": true, "AAPL": false, "005930.KS": false, "12345": false} {
		if got := IsBareKRCode(s); got != want {
			t.Errorf("IsBareKRCode(%q) = %v", s, got)
		}
	}
}
