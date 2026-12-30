package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

func serve(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestRouter(t *testing.T) {
	static := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("static"))
	})
	h := LogRequests(NewRouter(NewHandlers(nil, nil), static))

	t.Run("healthz", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "/healthz")
		var body map[string]string
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body["status"] != "ok" {
			t.Fatalf("got %d %q", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type = %q", ct)
		}
	})

	t.Run("healthz wrong method", func(t *testing.T) {
		if rec := serve(h, http.MethodPost, "/healthz"); rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("got %d", rec.Code)
		}
	})

	t.Run("unknown api path is JSON 404, not the SPA", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "/api/nope")
		var body map[string]string
		if rec.Code != http.StatusNotFound || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body["error"] == "" {
			t.Fatalf("got %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("static rejects writes", func(t *testing.T) {
		if rec := serve(h, http.MethodPost, "/watchlist"); rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("got %d", rec.Code)
		}
	})

	t.Run("other paths go to static", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "/watchlist")
		if rec.Code != http.StatusOK || rec.Body.String() != "static" {
			t.Fatalf("got %d %q", rec.Code, rec.Body.String())
		}
	})
}

// hanging answers only when the request context ends.
type hanging struct{ provider.Provider }

func (hanging) Quote(ctx context.Context, _ stock.Symbol) (stock.Quote, error) {
	<-ctx.Done()
	return stock.Quote{}, ctx.Err()
}

func (hanging) History(ctx context.Context, _ stock.Symbol, _ stock.Range, _ stock.Interval) (stock.Series, error) {
	<-ctx.Done()
	return stock.Series{}, ctx.Err()
}

func (hanging) Search(ctx context.Context, _ string) ([]stock.SearchResult, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// Without a deadline, slow batches outlast the server's write timeout and the
// client gets a dropped connection instead of an answer.
func TestSlowSourceGetsAnAnswer(t *testing.T) {
	h := NewHandlers(hanging{mockProvider()}, nil)
	h.timeout = 30 * time.Millisecond
	mux := NewRouter(h, http.NotFoundHandler())
	for _, target := range []string{
		"/api/quotes?symbols=" + manySymbols(MaxSymbols), "/api/history/AAPL", "/api/insights?symbols=AAPL,MSFT", "/api/search?q=apple",
	} {
		rec := serve(mux, http.MethodGet, target)
		if rec.Code != http.StatusGatewayTimeout || decode[map[string]string](t, rec.Body.Bytes())["error"] == "" {
			t.Errorf("GET %s = %d %q, want 504 with a message", target, rec.Code, rec.Body)
		}
	}
}
