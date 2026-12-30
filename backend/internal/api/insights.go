package api

import (
	"net/http"

	"github.com/Innfi/fantastic-barnacle/backend/internal/analysis"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// InsightsResponse is the body of GET /api/insights. Errors may also name a
// benchmark that was not requested; excess returns are then null.
type InsightsResponse struct {
	AsOf     int64              `json:"asOf"`
	Insights []analysis.Insight `json:"insights"`
	Errors   map[string]string  `json:"errors"`
}

func (h *Handlers) insights(r *http.Request) (any, error) {
	syms, err := parseSymbolList(r.URL.Query().Get("symbols"))
	if err != nil {
		return nil, err
	}

	results := provider.FetchHistories(r.Context(), h.p, analysis.WithBenchmarks(syms), stock.Range1Y, stock.Interval1d)
	history, errs, firstErr := splitResults(results)
	resp := InsightsResponse{AsOf: h.now().Unix(), Insights: analysis.Insights(syms, history), Errors: errs}
	if len(resp.Insights) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return resp, nil
}
