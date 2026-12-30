// Package provider defines the source-independent market data contract.
//
// Handlers depend only on Provider. Each concrete data source lives in its own
// subpackage, maps canonical symbols to its own format, and translates its
// failures into the sentinel errors below. Domain types are in package stock.
// Cross-cutting behaviour (caching, logging, fallback) is added by decorators
// that wrap any Provider.
package provider

import (
	"context"
	"errors"
	"slices"

	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// Provider is a market data source.
type Provider interface {
	// Name is the registry name, e.g. "yahoo". Copied into Quote.Source / Series.Source.
	Name() string
	Capabilities() Capabilities
	// Quote returns the latest quote. Unknown symbol → ErrNotFound; market not
	// in Capabilities → ErrUnsupported.
	Quote(ctx context.Context, sym stock.Symbol) (stock.Quote, error)
	// History returns candles in ascending time order. The (rng, iv) pair must
	// pass ValidateRange; otherwise ErrInvalidArgument.
	History(ctx context.Context, sym stock.Symbol, rng stock.Range, iv stock.Interval) (stock.Series, error)
	// Search finds symbols by ticker, name or bare Korean code (e.g. "005930"
	// resolves to "005930.KS"). Results are limited to supported markets.
	// Sources without search return ErrUnsupported.
	Search(ctx context.Context, query string) ([]stock.SearchResult, error)
}

// QuoteWithSeries is optionally implemented by sources whose quote request
// also yields the 1D series (Yahoo: one chart call with range=1d&interval=5m).
// The cache decorator uses it to fill both entries from one upstream call.
type QuoteWithSeries interface {
	// QuoteAndSeries returns the quote and its Range1D/Interval5m series.
	QuoteAndSeries(ctx context.Context, sym stock.Symbol) (stock.Quote, stock.Series, error)
}

// Capabilities declares what a source can serve; fallback routing uses it.
type Capabilities struct {
	Markets   []stock.Market
	Intervals []stock.Interval
	Search    bool
}

// SupportsMarket reports whether the source serves the market.
func (c Capabilities) SupportsMarket(m stock.Market) bool { return slices.Contains(c.Markets, m) }

// SupportsInterval reports whether the source serves candles at the interval.
func (c Capabilities) SupportsInterval(iv stock.Interval) bool {
	return slices.Contains(c.Intervals, iv)
}

// Sentinel errors. Sources wrap them (fmt.Errorf("...: %w", ErrX)) so callers
// can use errors.Is and map them to HTTP status codes uniformly. Bad input is
// reported with stock.ErrInvalidSymbol / stock.ErrInvalidArgument.
var (
	ErrNotFound    = errors.New("symbol not found")        // 404; never retried on fallback
	ErrUnsupported = errors.New("not supported by source") // 501; fallback may try next source
	ErrRateLimited = errors.New("rate limited")            // 503; fallback may try next source
	ErrUpstream    = errors.New("upstream failure")        // 502; fallback may try next source
)

// Retryable reports whether a fallback source should be tried after err.
func Retryable(err error) bool {
	return errors.Is(err, ErrUnsupported) || errors.Is(err, ErrRateLimited) || errors.Is(err, ErrUpstream)
}
