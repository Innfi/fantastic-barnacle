package api

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/analysis"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

// insightsTimeout leaves time to answer with partial results before the
// server's 30s write timeout cuts the connection.
const insightsTimeout = 25 * time.Second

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
	analysis.Metrics
}

// InsightsResponse is the body of GET /api/insights. Errors may also name a
// benchmark that was not requested; excess returns are then null.
type InsightsResponse struct {
	AsOf     int64             `json:"asOf"`
	Insights []Insight         `json:"insights"`
	Errors   map[string]string `json:"errors"`
}

func (h *Handlers) insights(w http.ResponseWriter, r *http.Request) {
	syms, err := ParseSymbolList(r.URL.Query().Get("symbols"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	fetch := slices.Clone(syms)
	for _, sym := range syms {
		if b, ok := benchmarkFor(sym); ok && !slices.Contains(fetch, b) {
			fetch = append(fetch, b)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), insightsTimeout)
	defer cancel()
	results := provider.FetchHistories(ctx, h.p, fetch, provider.Range1Y, provider.Interval1d, fetchConcurrency)
	if r.Context().Err() != nil {
		return // client gone
	}

	resp := InsightsResponse{AsOf: h.now().Unix(), Insights: []Insight{}, Errors: map[string]string{}}
	series := map[provider.Symbol]provider.Series{}
	for _, res := range results {
		if res.Err != nil {
			resp.Errors[res.Symbol.String()] = publicMessage(res.Err)
			continue
		}
		series[res.Symbol] = res.Series
	}
	var firstErr error
	for _, res := range results[:len(syms)] {
		if res.Err != nil {
			if firstErr == nil {
				firstErr = res.Err
			}
			continue
		}
		in := Insight{Symbol: res.Symbol, Stale: res.Series.Stale}
		var bench []provider.Candle
		if b, ok := benchmarkFor(res.Symbol); ok {
			in.Benchmark = b.String()
			bench = series[b].Candles
			in.Stale = in.Stale || series[b].Stale
		}
		in.Metrics = analysis.Compute(res.Series.Candles, bench)
		resp.Insights = append(resp.Insights, in)
	}
	if len(resp.Insights) == 0 && firstErr != nil {
		writeProviderError(w, firstErr)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// benchmarkFor returns the index to compare sym with. Indices have none.
func benchmarkFor(sym provider.Symbol) (provider.Symbol, bool) {
	if sym.IsIndex() {
		return provider.Symbol{}, false
	}
	b, ok := benchmarks[sym.Region()]
	return b, ok
}
