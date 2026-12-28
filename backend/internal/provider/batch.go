package provider

import (
	"context"
	"sync"
)

// QuoteResult is one symbol's outcome in a batch fetch.
type QuoteResult struct {
	Symbol Symbol
	Quote  Quote
	Err    error
}

// SeriesResult is one symbol's outcome in a batch history fetch.
type SeriesResult struct {
	Symbol Symbol
	Series Series
	Err    error
}

// FetchQuotes fetches quotes for all symbols with at most limit calls in
// flight. Results keep the input order; per-symbol errors don't stop others.
func FetchQuotes(ctx context.Context, p Provider, syms []Symbol, limit int) []QuoteResult {
	return fetchAll(ctx, syms, limit, func(sym Symbol) QuoteResult {
		res := QuoteResult{Symbol: sym}
		res.Quote, res.Err = p.Quote(ctx, sym)
		return res
	})
}

// FetchHistories is FetchQuotes for candle history.
func FetchHistories(ctx context.Context, p Provider, syms []Symbol, rng Range, iv Interval, limit int) []SeriesResult {
	return fetchAll(ctx, syms, limit, func(sym Symbol) SeriesResult {
		res := SeriesResult{Symbol: sym}
		res.Series, res.Err = p.History(ctx, sym, rng, iv)
		return res
	})
}

// fetchAll runs fetch per symbol with at most limit in flight, keeping order.
//
// Symbols still queued when ctx ends are fetched without waiting for a slot:
// a source fails at once on a finished context, and the cache decorator can
// still answer from memory.
func fetchAll[R any](ctx context.Context, syms []Symbol, limit int, fetch func(Symbol) R) []R {
	if limit < 1 {
		limit = 1
	}
	out := make([]R, len(syms))
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	for i, sym := range syms {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
			}
			out[i] = fetch(sym)
		}()
	}
	wg.Wait()
	return out
}
