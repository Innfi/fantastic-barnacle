package analysis

import (
	"slices"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

// benchmarks are the indices each region's stocks are compared with.
var benchmarks = map[provider.Region]provider.Symbol{
	provider.RegionUS: provider.MustParseSymbol("^GSPC"),
	provider.RegionKR: provider.MustParseSymbol("^KS11"),
}

// Insight is one symbol's comparison metrics.
type Insight struct {
	Symbol provider.Symbol `json:"symbol"`
	// Benchmark is the index behind the excess returns; empty for indices.
	Benchmark string `json:"benchmark"`
	Stale     bool   `json:"stale"`
	Metrics
}

// WithBenchmarks returns syms followed by the benchmarks they need that are
// not already listed: the symbols whose history Insights expects.
func WithBenchmarks(syms []provider.Symbol) []provider.Symbol {
	out := slices.Clone(syms)
	for _, sym := range syms {
		if b, ok := benchmarkFor(sym); ok && !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	return out
}

// Insights computes metrics for each of syms from about one year of daily
// history. Symbols without a series are skipped; a missing benchmark leaves
// the excess returns nil.
func Insights(syms []provider.Symbol, history []provider.Series) []Insight {
	bySymbol := make(map[provider.Symbol]provider.Series, len(history))
	for _, s := range history {
		bySymbol[s.Symbol] = s
	}
	out := []Insight{}
	for _, sym := range syms {
		s, ok := bySymbol[sym]
		if !ok {
			continue
		}
		in := Insight{Symbol: sym, Stale: s.Stale}
		var bench provider.Series
		if b, ok := benchmarkFor(sym); ok {
			in.Benchmark = b.String()
			bench = bySymbol[b]
			in.Stale = in.Stale || bench.Stale
		}
		in.Metrics = Compute(s.Candles, bench.Candles)
		out = append(out, in)
	}
	return out
}

// benchmarkFor returns the index to compare sym with. Indices have none.
func benchmarkFor(sym provider.Symbol) (provider.Symbol, bool) {
	if sym.IsIndex() {
		return provider.Symbol{}, false
	}
	b, ok := benchmarks[sym.Region()]
	return b, ok
}
