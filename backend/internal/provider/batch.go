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

// FetchQuotes fetches quotes for all symbols with at most limit calls in
// flight. Results keep the input order; per-symbol errors don't stop others.
func FetchQuotes(ctx context.Context, p Provider, syms []Symbol, limit int) []QuoteResult {
	if limit < 1 {
		limit = 1
	}
	out := make([]QuoteResult, len(syms))
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	for i, sym := range syms {
		out[i].Symbol = sym
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				out[i].Err = ctx.Err()
				return
			}
			defer func() { <-sem }()
			out[i].Quote, out[i].Err = p.Quote(ctx, sym)
		}()
	}
	wg.Wait()
	return out
}
