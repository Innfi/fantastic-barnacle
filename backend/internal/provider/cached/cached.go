// Package cached is a Provider decorator adding TTL caching, request
// coalescing (singleflight) and stale-on-error to any source.
package cached

import (
	"context"
	"errors"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/Innfi/fantastic-barnacle/backend/internal/cache"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

// TTLs configures freshness per data kind.
type TTLs struct {
	Quote           time.Duration // slightly under the stream interval so each tick sees fresh data
	NotFound        time.Duration // negative cache: stops a bad watchlist symbol hitting upstream every tick
	HistoryIntraday time.Duration
	HistoryDaily    time.Duration
	Search          time.Duration
	Retention       time.Duration // how long expired entries remain available as stale fallback
}

// DefaultTTLs matches PLAN.md.
func DefaultTTLs() TTLs {
	return TTLs{
		Quote:           55 * time.Second,
		NotFound:        10 * time.Minute,
		HistoryIntraday: 2 * time.Minute,
		HistoryDaily:    30 * time.Minute,
		Search:          time.Hour,
		Retention:       24 * time.Hour,
	}
}

// ForStreamInterval shortens the quote TTL where needed so that quotes have
// expired by the next stream tick. It never lengthens it. The margin covers
// the time a fetch takes, since the TTL starts when the fetch ends.
func (t TTLs) ForStreamInterval(interval time.Duration) TTLs {
	margin := min(5*time.Second, interval/2)
	t.Quote = min(t.Quote, interval-margin)
	return t
}

// Provider wraps a source. It is safe for concurrent use.
type Provider struct {
	next    provider.Provider
	both    provider.QuoteWithSeries // nil if next doesn't implement it
	ttl     TTLs
	quotes  *cache.TTL[provider.Symbol, provider.Quote]
	series  *cache.TTL[seriesKey, provider.Series]
	search  *cache.TTL[string, []provider.SearchResult]
	missing *cache.TTL[provider.Symbol, error]
	sf      singleflight.Group
}

type seriesKey struct {
	sym provider.Symbol
	rng provider.Range
	iv  provider.Interval
}

// New wraps next. now may be nil (time.Now).
func New(next provider.Provider, ttl TTLs, now func() time.Time) *Provider {
	both, _ := next.(provider.QuoteWithSeries)
	return &Provider{
		next:    next,
		both:    both,
		ttl:     ttl,
		quotes:  cache.New[provider.Symbol, provider.Quote](ttl.Retention, now),
		series:  cache.New[seriesKey, provider.Series](ttl.Retention, now),
		search:  cache.New[string, []provider.SearchResult](ttl.Retention, now),
		missing: cache.New[provider.Symbol, error](0, now),
	}
}

func (p *Provider) Name() string                        { return p.next.Name() }
func (p *Provider) Capabilities() provider.Capabilities { return p.next.Capabilities() }

func (p *Provider) Quote(ctx context.Context, sym provider.Symbol) (provider.Quote, error) {
	if err := ctx.Err(); err != nil {
		return provider.Quote{}, err
	}
	if err, fresh, ok := p.missing.Get(sym); ok && fresh {
		return provider.Quote{}, err
	}
	if q, fresh, _ := p.quotes.Get(sym); fresh {
		return q, nil
	}

	v, err := p.do(ctx, "q:"+sym.String(), func(ctx context.Context) (any, error) {
		var q provider.Quote
		var err error
		if p.both != nil {
			var s provider.Series
			q, s, err = p.both.QuoteAndSeries(ctx, sym)
			if err == nil {
				p.series.Set(seriesKey{sym, provider.Range1D, provider.Interval5m}, s, p.ttl.HistoryIntraday)
			}
		} else {
			q, err = p.next.Quote(ctx, sym)
		}
		if err != nil {
			p.rememberMissing(sym, err)
			return nil, err
		}
		p.quotes.Set(sym, q, p.ttl.Quote)
		return q, nil
	})
	if err != nil {
		if q, _, ok := p.quotes.Get(sym); ok && provider.Retryable(err) {
			q.Stale = true
			return q, nil
		}
		return provider.Quote{}, err
	}
	return v.(provider.Quote), nil
}

func (p *Provider) History(ctx context.Context, sym provider.Symbol, rng provider.Range, iv provider.Interval) (provider.Series, error) {
	if err := ctx.Err(); err != nil {
		return provider.Series{}, err
	}
	iv, err := provider.ValidateRange(rng, iv) // normalize "" → default so cache keys match
	if err != nil {
		return provider.Series{}, err
	}
	if err, fresh, ok := p.missing.Get(sym); ok && fresh {
		return provider.Series{}, err
	}
	key := seriesKey{sym, rng, iv}
	if s, fresh, _ := p.series.Get(key); fresh {
		return s, nil
	}

	ttl := p.ttl.HistoryDaily
	if iv.Intraday() {
		ttl = p.ttl.HistoryIntraday
	}
	v, err := p.do(ctx, "h:"+sym.String()+":"+string(rng)+":"+string(iv), func(ctx context.Context) (any, error) {
		s, err := p.next.History(ctx, sym, rng, iv)
		if err != nil {
			p.rememberMissing(sym, err)
			return nil, err
		}
		p.series.Set(key, s, ttl)
		return s, nil
	})
	if err != nil {
		if s, _, ok := p.series.Get(key); ok && provider.Retryable(err) {
			s.Stale = true
			return s, nil
		}
		return provider.Series{}, err
	}
	return v.(provider.Series), nil
}

func (p *Provider) Search(ctx context.Context, query string) ([]provider.SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := strings.ToUpper(strings.TrimSpace(query))
	if rs, fresh, _ := p.search.Get(key); fresh {
		return rs, nil
	}
	v, err := p.do(ctx, "s:"+key, func(ctx context.Context) (any, error) {
		rs, err := p.next.Search(ctx, query)
		if err != nil {
			return nil, err
		}
		p.search.Set(key, rs, p.ttl.Search)
		return rs, nil
	})
	if err != nil {
		if rs, _, ok := p.search.Get(key); ok && provider.Retryable(err) {
			return rs, nil
		}
		return nil, err
	}
	return v.([]provider.SearchResult), nil
}

// do coalesces concurrent calls for key into one upstream call. The upstream
// call is detached from the caller's cancellation so one client leaving
// doesn't fail the others (sources enforce their own timeouts); the caller
// still stops waiting when its context ends.
func (p *Provider) do(ctx context.Context, key string, fn func(context.Context) (any, error)) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ch := p.sf.DoChan(key, func() (any, error) { return fn(context.WithoutCancel(ctx)) })
	select {
	case r := <-ch:
		return r.Val, r.Err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (p *Provider) rememberMissing(sym provider.Symbol, err error) {
	if errors.Is(err, provider.ErrNotFound) {
		p.missing.Set(sym, err, p.ttl.NotFound)
	}
}

var _ provider.Provider = (*Provider)(nil)
