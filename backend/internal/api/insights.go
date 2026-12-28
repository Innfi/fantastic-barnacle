package api

import (
	"context"
	"net/http"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/analysis"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

// insightsTimeout leaves time to answer with partial results before the
// server's 30s write timeout cuts the connection.
const insightsTimeout = 25 * time.Second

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

	ctx, cancel := context.WithTimeout(r.Context(), insightsTimeout)
	defer cancel()
	results := provider.FetchHistories(ctx, h.p, analysis.WithBenchmarks(syms), provider.Range1Y, provider.Interval1d, fetchConcurrency)
	if r.Context().Err() != nil {
		return // client gone
	}

	history, errs, firstErr := splitResults(results)
	resp := InsightsResponse{AsOf: h.now().Unix(), Insights: analysis.Insights(syms, history), Errors: errs}
	if len(resp.Insights) == 0 && firstErr != nil {
		writeProviderError(w, firstErr)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
