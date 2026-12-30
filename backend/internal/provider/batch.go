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

// FetchQuotes fetches quotes for all symbols at once. Results keep the input
// order; per-symbol errors don't stop others. Upstream load is limited where
// upstream calls happen (intercept.Limit), so cached symbols never wait.
func FetchQuotes(ctx context.Context, p Provider, syms []stock.Symbol) []Result[stock.Quote] {
	return fetchAll(syms, func(sym stock.Symbol) (stock.Quote, error) {
		return p.Quote(ctx, sym)
	})
}

// FetchHistories is FetchQuotes for candle history.
func FetchHistories(ctx context.Context, p Provider, syms []stock.Symbol, rng stock.Range, iv stock.Interval) []Result[stock.Series] {
	return fetchAll(syms, func(sym stock.Symbol) (stock.Series, error) {
		return p.History(ctx, sym, rng, iv)
	})
}

func fetchAll[T any](syms []stock.Symbol, fetch func(stock.Symbol) (T, error)) []Result[T] {
	out := make([]Result[T], len(syms))
	var wg sync.WaitGroup
	for i, sym := range syms {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := fetch(sym)
			out[i] = Result[T]{Symbol: sym, Value: v, Err: err}
		}()
	}
	wg.Wait()
	return out
}
