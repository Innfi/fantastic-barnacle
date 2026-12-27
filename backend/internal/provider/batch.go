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
	return fetchAll(ctx, syms, limit, func(sym Symbol, err error) QuoteResult {
		res := QuoteResult{Symbol: sym, Err: err}
		if err == nil {
			res.Quote, res.Err = p.Quote(ctx, sym)
		}
		return res
	})
}

// FetchHistories is FetchQuotes for candle history.
func FetchHistories(ctx context.Context, p Provider, syms []Symbol, rng Range, iv Interval, limit int) []SeriesResult {
	return fetchAll(ctx, syms, limit, func(sym Symbol, err error) SeriesResult {
		res := SeriesResult{Symbol: sym, Err: err}
		if err == nil {
			res.Series, res.Err = p.History(ctx, sym, rng, iv)
		}
		return res
	})
}

// fetchAll runs fetch per symbol with at most limit in flight, keeping order.
// If ctx ends before a symbol's turn, fetch gets ctx's error to report.
func fetchAll[R any](ctx context.Context, syms []Symbol, limit int, fetch func(Symbol, error) R) []R {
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
			case <-ctx.Done():
				out[i] = fetch(sym, ctx.Err())
				return
			}
			defer func() { <-sem }()
			out[i] = fetch(sym, nil)
		}()
	}
	wg.Wait()
	return out
}
