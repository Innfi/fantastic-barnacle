package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/mock"
)

var testNow = time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)

// failing wraps a provider and fails every call with err.
type failing struct {
	provider.Provider
	err error
}

func (f failing) Quote(context.Context, provider.Symbol) (provider.Quote, error) {
	return provider.Quote{}, f.err
}
func (f failing) History(context.Context, provider.Symbol, provider.Range, provider.Interval) (provider.Series, error) {
	return provider.Series{}, f.err
}
func (f failing) Search(context.Context, string) ([]provider.SearchResult, error) { return nil, f.err }

func router(p provider.Provider) http.Handler {
	return NewRouter(NewHandlers(p, func() time.Time { return testNow }), http.NotFoundHandler())
}

func mockRouter() http.Handler {
	return router(mock.NewWithClock(func() time.Time { return testNow }))
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return v
}

func TestQuotes(t *testing.T) {
	h := mockRouter()

	t.Run("ok with dedupe and per-symbol errors", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "/api/quotes?symbols=AAPL,005930.ks,aapl,ZZZZ")
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		resp := decode[QuotesResponse](t, rec.Body.Bytes())
		if resp.AsOf != testNow.Unix() || len(resp.Quotes) != 2 {
			t.Fatalf("resp = %+v", resp)
		}
		if resp.Quotes[0].Symbol.String() != "AAPL" || resp.Quotes[1].Symbol.String() != "005930.KS" {
			t.Errorf("order = %s, %s", resp.Quotes[0].Symbol, resp.Quotes[1].Symbol)
		}
		if resp.Errors["ZZZZ"] != "symbol not found" || len(resp.Errors) != 1 {
			t.Errorf("errors = %v", resp.Errors)
		}
		// Wire format: symbol is a canonical string.
		if !strings.Contains(rec.Body.String(), `"symbol":"005930.KS"`) {
			t.Errorf("body lacks canonical symbol: %s", rec.Body)
		}
	})

	bad := map[string]string{
		"missing":      "/api/quotes",
		"empty":        "/api/quotes?symbols=,,",
		"bare kr code": "/api/quotes?symbols=005930",
		"garbage":      "/api/quotes?symbols=AAPL,%5EN225", // unsupported index
		"too many":     "/api/quotes?symbols=" + manySymbols(MaxSymbols+1),
	}
	for name, target := range bad {
		t.Run("400 "+name, func(t *testing.T) {
			rec := serve(h, http.MethodGet, target)
			if rec.Code != http.StatusBadRequest || decode[map[string]string](t, rec.Body.Bytes())["error"] == "" {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
		})
	}

	t.Run("all failed upstream is 502 without leaking details", func(t *testing.T) {
		rec := serve(router(failing{mock.NewWithClock(nil), fmt.Errorf("%w: secret detail", provider.ErrUpstream)}), http.MethodGet, "/api/quotes?symbols=AAPL")
		if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
	})
}

func manySymbols(n int) string {
	letters := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var parts []string
	for i := range n {
		parts = append(parts, string(letters[i%26])+string(letters[i/26]))
	}
	return strings.Join(parts, ",")
}

func TestHistory(t *testing.T) {
	h := mockRouter()

	rec := serve(h, http.MethodGet, "/api/history/005930.KS?range=1y&interval=1wk")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	s := decode[provider.Series](t, rec.Body.Bytes())
	if s.Symbol.String() != "005930.KS" || s.Range != provider.Range1Y || s.Interval != provider.Interval1wk || len(s.Candles) == 0 {
		t.Fatalf("series header = %s %s %s, %d candles", s.Symbol, s.Range, s.Interval, len(s.Candles))
	}

	rec = serve(h, http.MethodGet, "/api/history/AAPL")
	if s := decode[provider.Series](t, rec.Body.Bytes()); rec.Code != 200 || s.Range != provider.Range1M || s.Interval != provider.Interval1d {
		t.Fatalf("default range: %d %s/%s", rec.Code, s.Range, s.Interval)
	}

	for target, want := range map[string]int{
		"/api/history/005930":                    http.StatusBadRequest,
		"/api/history/AAPL?range=2y":             http.StatusBadRequest,
		"/api/history/AAPL?range=5y&interval=5m": http.StatusBadRequest,
		"/api/history/ZZZZ":                      http.StatusNotFound,
	} {
		if rec := serve(h, http.MethodGet, target); rec.Code != want {
			t.Errorf("GET %s = %d, want %d: %s", target, rec.Code, want, rec.Body)
		}
	}
}

func TestSearch(t *testing.T) {
	h := mockRouter()

	rec := serve(h, http.MethodGet, "/api/search?q=005930")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	body := decode[struct{ Results []provider.SearchResult }](t, rec.Body.Bytes())
	if len(body.Results) != 1 || body.Results[0].Symbol.String() != "005930.KS" {
		t.Fatalf("results = %+v", body.Results)
	}

	rec = serve(h, http.MethodGet, "/api/search?q=nothingmatches")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"results":[]`) {
		t.Fatalf("empty results must be [] not null: %d %s", rec.Code, rec.Body)
	}

	if rec := serve(h, http.MethodGet, "/api/search?q=%20"); rec.Code != http.StatusBadRequest {
		t.Fatalf("blank q = %d", rec.Code)
	}
}

func TestStatusFor(t *testing.T) {
	cases := map[error]int{
		provider.ErrInvalidSymbol:   400,
		provider.ErrInvalidArgument: 400,
		provider.ErrNotFound:        404,
		provider.ErrUnsupported:     501,
		provider.ErrRateLimited:     503,
		provider.ErrUpstream:        502,
		context.DeadlineExceeded:    504,
		errors.New("other"):         500,
	}
	for err, want := range cases {
		if got := StatusFor(fmt.Errorf("wrapped: %w", err)); got != want {
			t.Errorf("StatusFor(%v) = %d, want %d", err, got, want)
		}
	}
}
