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

func (h *Handlers) insights(w http.ResponseWriter, r *http.Request) {
	syms, err := parseSymbolList(r.URL.Query().Get("symbols"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	results := provider.FetchHistories(r.Context(), h.p, analysis.WithBenchmarks(syms), stock.Range1Y, stock.Interval1d, fetchConcurrency)
	history, errs, firstErr := splitResults(results)
	resp := InsightsResponse{AsOf: h.now().Unix(), Insights: analysis.Insights(syms, history), Errors: errs}
	if len(resp.Insights) == 0 && firstErr != nil {
		writeProviderError(w, firstErr)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
