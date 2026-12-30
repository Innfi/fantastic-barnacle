package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/market"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

const (
	// MaxSymbols caps one quotes request / stream subscription.
	MaxSymbols = 25
	// fetchConcurrency caps upstream calls in flight per request.
	fetchConcurrency = 5
	// requestTimeout leaves time to answer, possibly with partial or stale
	// results, before the server's 30s write timeout cuts the connection.
	requestTimeout = 25 * time.Second
)

// Handlers serves the market data endpoints from a Provider (normally the
// cached decorator wrapping the configured source).
type Handlers struct {
	p        provider.Provider
	now      func() time.Time
	marketAt func(time.Time) map[stock.Region]market.Status

	// timeout bounds every request except streams.
	timeout time.Duration

	// Stream timing; defaults from DefaultStreamConfig. Set before serving.
	Stream StreamConfig

	// streams ends when CloseStreams is called; every open stream follows it.
	streams      context.Context
	closeStreams context.CancelFunc
}

// NewHandlers builds handlers. now may be nil (time.Now).
func NewHandlers(p provider.Provider, now func() time.Time) *Handlers {
	if now == nil {
		now = time.Now
	}
	streams, closeStreams := context.WithCancel(context.Background())
	return &Handlers{
		p: p, now: now, marketAt: market.Snapshot, timeout: requestTimeout, Stream: DefaultStreamConfig(),
		streams: streams, closeStreams: closeStreams,
	}
}

// CloseStreams ends all open and future /api/stream responses. Register it
// with http.Server.RegisterOnShutdown: Shutdown waits for active requests but
// doesn't cancel them, and a stream never finishes by itself.
func (h *Handlers) CloseStreams() { h.closeStreams() }

// QuotesResponse is the body of GET /api/quotes (and the SSE "quotes" event).
type QuotesResponse struct {
	AsOf   int64             `json:"asOf"`
	Quotes []stock.Quote     `json:"quotes"`
	Errors map[string]string `json:"errors"`
}

func (h *Handlers) quotes(w http.ResponseWriter, r *http.Request) {
	syms, err := parseSymbolList(r.URL.Query().Get("symbols"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, firstErr := h.fetchQuotes(r.Context(), syms)
	if len(resp.Quotes) == 0 && firstErr != nil {
		writeProviderError(w, firstErr)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// fetchQuotes fetches a batch. Per-symbol failures go into Errors; firstErr
// is the first failure (used to pick a status when everything failed).
func (h *Handlers) fetchQuotes(ctx context.Context, syms []stock.Symbol) (resp QuotesResponse, firstErr error) {
	quotes, errs, firstErr := splitResults(provider.FetchQuotes(ctx, h.p, syms, fetchConcurrency))
	return QuotesResponse{AsOf: h.now().Unix(), Quotes: quotes, Errors: errs}, firstErr
}

// splitResults separates a batch into its values, in order, and client-facing
// messages for the symbols that failed. firstErr is the first failure. values
// and errs are never nil, so they encode as [] and {}.
func splitResults[T any](results []provider.Result[T]) (values []T, errs map[string]string, firstErr error) {
	values, errs = []T{}, map[string]string{}
	for _, res := range results {
		if res.Err != nil {
			if firstErr == nil {
				firstErr = res.Err
			}
			errs[res.Symbol.String()] = publicMessage(res.Err)
			continue
		}
		values = append(values, res.Value)
	}
	return values, errs, firstErr
}

func (h *Handlers) history(w http.ResponseWriter, r *http.Request) {
	sym, err := stock.ParseSymbol(r.PathValue("symbol"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query()
	rng := stock.Range(q.Get("range"))
	if rng == "" {
		rng = stock.Range1M
	}
	s, err := h.p.History(r.Context(), sym, rng, stock.Interval(q.Get("interval")))
	if err != nil {
		writeProviderError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *Handlers) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeError(w, http.StatusBadRequest, "missing q")
		return
	}
	rs, err := h.p.Search(r.Context(), q)
	if err != nil {
		writeProviderError(w, err)
		return
	}
	if rs == nil {
		rs = []stock.SearchResult{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": rs})
}

// parseSymbolList parses "AAPL,005930.KS", de-duplicating and enforcing MaxSymbols.
func parseSymbolList(raw string) ([]stock.Symbol, error) {
	var syms []stock.Symbol
	seen := map[stock.Symbol]bool{}
	var bad []string
	for part := range strings.SplitSeq(raw, ",") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		sym, err := stock.ParseSymbol(part)
		if err != nil {
			bad = append(bad, strings.TrimSpace(part))
			continue
		}
		if !seen[sym] {
			seen[sym] = true
			syms = append(syms, sym)
		}
	}
	switch {
	case len(bad) > 0:
		return nil, fmt.Errorf("invalid symbols: %s (US tickers like AAPL; Korean codes need .KS or .KQ)", strings.Join(bad, ", "))
	case len(syms) == 0:
		return nil, errors.New("missing symbols")
	case len(syms) > MaxSymbols:
		return nil, fmt.Errorf("too many symbols: %d (max %d)", len(syms), MaxSymbols)
	}
	return syms, nil
}

// statusFor maps provider sentinel errors to HTTP status codes.
func statusFor(err error) int {
	switch {
	case errors.Is(err, stock.ErrInvalidSymbol), errors.Is(err, stock.ErrInvalidArgument):
		return http.StatusBadRequest
	case errors.Is(err, provider.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, provider.ErrUnsupported):
		return http.StatusNotImplemented
	case errors.Is(err, provider.ErrRateLimited):
		return http.StatusServiceUnavailable
	case errors.Is(err, provider.ErrUpstream):
		return http.StatusBadGateway
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout
	default:
		return http.StatusInternalServerError
	}
}

// publicMessage is a short client-facing message; details stay in server logs.
func publicMessage(err error) string {
	switch statusFor(err) {
	case http.StatusBadRequest:
		return err.Error()
	case http.StatusNotFound:
		return "symbol not found"
	case http.StatusNotImplemented:
		return "not supported by data source"
	case http.StatusServiceUnavailable:
		return "data source rate limit; try again shortly"
	case http.StatusBadGateway, http.StatusGatewayTimeout:
		return "data source unavailable"
	default:
		return "internal error"
	}
}

func writeProviderError(w http.ResponseWriter, err error) {
	if errors.Is(err, context.Canceled) {
		return // client disconnected; nobody to answer
	}
	status := statusFor(err)
	if status == http.StatusInternalServerError {
		slog.Error("unexpected error", "err", err) // upstream failures are logged by intercept.LogFailures
	}
	writeError(w, status, publicMessage(err))
}
