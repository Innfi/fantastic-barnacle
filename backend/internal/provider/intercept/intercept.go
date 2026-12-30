// Package intercept applies cross-cutting behaviour (logging, limits) to every
// call of a provider.Provider. Wrap the source with it below the cache, so it
// sees upstream calls only, not cache hits.
package intercept

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// Call describes one provider call.
type Call struct {
	Op     string // "quote", "history" or "search"
	Target string // symbol, symbol with range and interval, or query
}

// Interceptor runs around a call. It must call next at most once and return
// its error, or its own error if it didn't call next.
type Interceptor func(ctx context.Context, call Call, next func() error) error

// New wraps p. The first interceptor is the outermost. The result implements
// provider.QuoteWithSeries exactly when p does.
func New(p provider.Provider, interceptors ...Interceptor) provider.Provider {
	w := wrapped{Provider: p, interceptors: interceptors}
	if both, ok := p.(provider.QuoteWithSeries); ok {
		return wrappedBoth{wrapped: w, both: both}
	}
	return w
}

// wrapped inherits Name and Capabilities from the source.
type wrapped struct {
	provider.Provider
	interceptors []Interceptor
}

func (w wrapped) run(ctx context.Context, call Call, f func() error) error {
	for i := len(w.interceptors) - 1; i >= 0; i-- {
		ic, next := w.interceptors[i], f
		f = func() error { return ic(ctx, call, next) }
	}
	return f()
}

func (w wrapped) Quote(ctx context.Context, sym stock.Symbol) (q stock.Quote, err error) {
	err = w.run(ctx, Call{"quote", sym.String()}, func() (err error) {
		q, err = w.Provider.Quote(ctx, sym)
		return err
	})
	return q, err
}

func (w wrapped) History(ctx context.Context, sym stock.Symbol, rng stock.Range, iv stock.Interval) (s stock.Series, err error) {
	target := sym.String() + " " + string(rng) + "/" + string(iv)
	err = w.run(ctx, Call{"history", target}, func() (err error) {
		s, err = w.Provider.History(ctx, sym, rng, iv)
		return err
	})
	return s, err
}

func (w wrapped) Search(ctx context.Context, query string) (rs []stock.SearchResult, err error) {
	err = w.run(ctx, Call{"search", query}, func() (err error) {
		rs, err = w.Provider.Search(ctx, query)
		return err
	})
	return rs, err
}

type wrappedBoth struct {
	wrapped
	both provider.QuoteWithSeries
}

func (w wrappedBoth) QuoteAndSeries(ctx context.Context, sym stock.Symbol) (q stock.Quote, s stock.Series, err error) {
	err = w.run(ctx, Call{"quote", sym.String()}, func() (err error) {
		q, s, err = w.both.QuoteAndSeries(ctx, sym)
		return err
	})
	return q, s, err
}

// Limit allows at most n calls in flight across all users of the source; more
// wait their turn, or give up when ctx ends.
func Limit(n int) Interceptor {
	slots := make(chan struct{}, n)
	return func(ctx context.Context, _ Call, next func() error) error {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			return next()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// LogFailures logs each failed call with its duration. This is the only place
// upstream failures are visible: above it the cache may answer with stale data
// and handlers report per-symbol errors to the client. Caller mistakes, unknown
// symbols and cancellations are not failures. log may be nil (slog.Default).
func LogFailures(log *slog.Logger) Interceptor {
	return func(ctx context.Context, call Call, next func() error) error {
		start := time.Now()
		err := next()
		if err == nil || !isFailure(err) {
			return err
		}
		l := log
		if l == nil {
			l = slog.Default()
		}
		l.WarnContext(ctx, "provider call failed", "op", call.Op, "target", call.Target,
			"dur", time.Since(start).Round(time.Millisecond), "err", err)
		return err
	}
}

func isFailure(err error) bool {
	for _, expected := range []error{
		stock.ErrInvalidSymbol, stock.ErrInvalidArgument, provider.ErrNotFound, provider.ErrUnsupported, context.Canceled,
	} {
		if errors.Is(err, expected) {
			return false
		}
	}
	return true
}
