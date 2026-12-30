package provider

import (
	"context"
	"sync"

	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// Result is one symbol's outcome in a batch fetch. Value is only meaningful
// when Err is nil.
type Result[T any] struct {
	Symbol stock.Symbol
	Value  T
	Err    error
}

// FetchQuotes fetches quotes for all symbols with at most limit calls in
// flight. Results keep the input order; per-symbol errors don't stop others.
func FetchQuotes(ctx context.Context, p Provider, syms []stock.Symbol, limit int) []Result[stock.Quote] {
	return fetchAll(ctx, syms, limit, p.Quote)
}

// FetchHistories is FetchQuotes for candle history.
func FetchHistories(ctx context.Context, p Provider, syms []stock.Symbol, rng stock.Range, iv stock.Interval, limit int) []Result[stock.Series] {
	return fetchAll(ctx, syms, limit, func(ctx context.Context, sym stock.Symbol) (stock.Series, error) {
		return p.History(ctx, sym, rng, iv)
	})
}

// fetchAll runs fetch per symbol with at most limit in flight, keeping order.
//
// Symbols still queued when ctx ends are fetched without waiting for a slot:
// a source fails at once on a finished context, and the cache decorator can
// still answer from memory.
func fetchAll[T any](ctx context.Context, syms []stock.Symbol, limit int, fetch func(context.Context, stock.Symbol) (T, error)) []Result[T] {
	out := make([]Result[T], len(syms))
	sem := make(chan struct{}, max(limit, 1))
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
			v, err := fetch(ctx, sym)
			out[i] = Result[T]{Symbol: sym, Value: v, Err: err}
		}()
	}
	wg.Wait()
	return out
}
