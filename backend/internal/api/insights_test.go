package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/mock"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// failingHistory fails history for one symbol only.
type failingHistory struct {
	provider.Provider
	sym string
}

func (f failingHistory) History(ctx context.Context, sym stock.Symbol, rng stock.Range, iv stock.Interval) (stock.Series, error) {
	if sym.String() == f.sym {
		return stock.Series{}, fmt.Errorf("%w: secret detail", provider.ErrUpstream)
	}
	return f.Provider.History(ctx, sym, rng, iv)
}

func TestInsights(t *testing.T) {
	rec := serve(mockRouter(), http.MethodGet, "/api/insights?symbols=AAPL,005930.KS,^VIX,ZZZZ")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	resp := decode[InsightsResponse](t, rec.Body.Bytes())
	if len(resp.Insights) != 3 || resp.AsOf != testNow.Unix() {
		t.Fatalf("resp = %+v", resp)
	}
	for i, want := range []struct{ sym, bench string }{{"AAPL", "^GSPC"}, {"005930.KS", "^KS11"}, {"^VIX", ""}} {
		in := resp.Insights[i]
		if in.Symbol.String() != want.sym || in.Benchmark != want.bench {
			t.Errorf("insight %d = %s vs %q, want %s vs %q", i, in.Symbol, in.Benchmark, want.sym, want.bench)
		}
		if in.Return6M == nil || in.Volatility == nil || in.VsSMA200 == nil {
			t.Errorf("%s lacks metrics: %+v", in.Symbol, in.Metrics)
		}
		if (in.Excess6M != nil) != (want.bench != "") {
			t.Errorf("%s excess6M = %v", in.Symbol, in.Excess6M)
		}
	}
	if len(resp.Errors) != 1 || resp.Errors["ZZZZ"] != "symbol not found" {
		t.Errorf("errors = %v", resp.Errors)
	}
	if !strings.Contains(rec.Body.String(), `"excess6M":null`) {
		t.Errorf("missing values must be null: %s", rec.Body)
	}
}

func TestInsightsBenchmarkFailure(t *testing.T) {
	p := failingHistory{mock.NewWithClock(func() time.Time { return testNow }), "^GSPC"}
	rec := serve(router(p), http.MethodGet, "/api/insights?symbols=AAPL")
	resp := decode[InsightsResponse](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(resp.Insights) != 1 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if in := resp.Insights[0]; in.Excess6M != nil || in.Return6M == nil {
		t.Errorf("metrics = %+v", in.Metrics)
	}
	if resp.Errors["^GSPC"] != "data source unavailable" {
		t.Errorf("errors = %v", resp.Errors)
	}
}

func TestInsightsErrors(t *testing.T) {
	for target, want := range map[string]int{
		"/api/insights":                http.StatusBadRequest,
		"/api/insights?symbols=005930": http.StatusBadRequest,
		"/api/insights?symbols=ZZZZ":   http.StatusNotFound,
	} {
		if rec := serve(mockRouter(), http.MethodGet, target); rec.Code != want {
			t.Errorf("GET %s = %d, want %d: %s", target, rec.Code, want, rec.Body)
		}
	}
}
