// Package provider defines the source-independent market data contract.
//
// Handlers depend only on Provider. Each concrete data source lives in its own
// subpackage, maps canonical symbols to its own format, and translates its
// failures into the sentinel errors below. Cross-cutting behaviour (caching,
// fallback) is added by decorators that wrap any Provider.
package provider

import (
	"context"
	"errors"
	"slices"
)

// Provider is a market data source.
type Provider interface {
	// Name is the registry name, e.g. "yahoo". Copied into Quote.Source / Series.Source.
	Name() string
	Capabilities() Capabilities
	// Quote returns the latest quote. Unknown symbol → ErrNotFound; market not
	// in Capabilities → ErrUnsupported.
	Quote(ctx context.Context, sym Symbol) (Quote, error)
	// History returns candles in ascending time order. The (rng, iv) pair must
	// pass ValidateRange; otherwise ErrInvalidArgument.
	History(ctx context.Context, sym Symbol, rng Range, iv Interval) (Series, error)
	// Search finds symbols by ticker, name or bare Korean code (e.g. "005930"
	// resolves to "005930.KS"). Results are limited to supported markets.
	// Sources without search return ErrUnsupported.
	Search(ctx context.Context, query string) ([]SearchResult, error)
}

// QuoteWithSeries is optionally implemented by sources whose quote request
// also yields the 1D series (Yahoo: one chart call with range=1d&interval=5m).
// The cache decorator uses it to fill both entries from one upstream call.
type QuoteWithSeries interface {
	// QuoteAndSeries returns the quote and its Range1D/Interval5m series.
	QuoteAndSeries(ctx context.Context, sym Symbol) (Quote, Series, error)
}

// Capabilities declares what a source can serve; fallback routing uses it.
type Capabilities struct {
	Markets   []Market
	Intervals []Interval
	Search    bool
}

// SupportsMarket reports whether the source serves the market.
func (c Capabilities) SupportsMarket(m Market) bool { return slices.Contains(c.Markets, m) }

// SupportsInterval reports whether the source serves candles at the interval.
func (c Capabilities) SupportsInterval(iv Interval) bool { return slices.Contains(c.Intervals, iv) }

// Quote is a point-in-time price snapshot.
type Quote struct {
	Symbol        Symbol  `json:"symbol"`
	Name          string  `json:"name"`
	Exchange      string  `json:"exchange"`
	Currency      string  `json:"currency"` // ISO 4217: USD | KRW
	Price         float64 `json:"price"`
	PrevClose     float64 `json:"prevClose"`
	Change        float64 `json:"change"`
	ChangePercent float64 `json:"changePercent"`
	DayHigh       float64 `json:"dayHigh"`
	DayLow        float64 `json:"dayLow"`
	Volume        int64   `json:"volume"`
	MarketTime    int64   `json:"marketTime"` // unix seconds of last trade
	Source        string  `json:"source"`
	Stale         bool    `json:"stale"` // set by the cache decorator when serving an expired entry
}

// Candle is one OHLCV bar. Time is the bar's start, unix seconds.
type Candle struct {
	Time   int64   `json:"time"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume int64   `json:"volume"`
	// AdjClose is Close adjusted for dividends as well as splits; 0 when the
	// source doesn't supply it. Used by internal/analysis, not sent to clients.
	AdjClose float64 `json:"-"`
}

// Series is a symbol's candle history for one range/interval.
type Series struct {
	Symbol   Symbol   `json:"symbol"`
	Currency string   `json:"currency"`
	Range    Range    `json:"range"`
	Interval Interval `json:"interval"`
	Candles  []Candle `json:"candles"` // ascending by Time
	Source   string   `json:"source"`
	Stale    bool     `json:"stale"`
}

// SearchResult is one symbol match.
type SearchResult struct {
	Symbol   Symbol `json:"symbol"`
	Name     string `json:"name"`
	Exchange string `json:"exchange"`
	Type     string `json:"type"` // EQUITY | ETF
}

// Sentinel errors. Sources wrap them (fmt.Errorf("...: %w", ErrX)) so callers
// can use errors.Is and map them to HTTP status codes uniformly.
var (
	ErrInvalidSymbol   = errors.New("invalid symbol")          // 400
	ErrInvalidArgument = errors.New("invalid argument")        // 400
	ErrNotFound        = errors.New("symbol not found")        // 404; never retried on fallback
	ErrUnsupported     = errors.New("not supported by source") // 501; fallback may try next source
	ErrRateLimited     = errors.New("rate limited")            // 503; fallback may try next source
	ErrUpstream        = errors.New("upstream failure")        // 502; fallback may try next source
)

// Retryable reports whether a fallback source should be tried after err.
func Retryable(err error) bool {
	return errors.Is(err, ErrUnsupported) || errors.Is(err, ErrRateLimited) || errors.Is(err, ErrUpstream)
}
