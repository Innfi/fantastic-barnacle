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
	if err := p.knownMissing(sym); err != nil {
		return provider.Quote{}, err
	}
	q, stale, err := lookup(ctx, &p.sf, p.quotes, sym, "q:"+sym.String(), p.ttl.Quote, func(ctx context.Context) (provider.Quote, error) {
		if p.both == nil {
			q, err := p.next.Quote(ctx, sym)
			p.rememberMissing(sym, err)
			return q, err
		}
		q, s, err := p.both.QuoteAndSeries(ctx, sym)
		p.rememberMissing(sym, err)
		if err == nil {
			p.series.Set(seriesKey{sym, provider.Range1D, provider.Interval5m}, s, p.ttl.HistoryIntraday)
		}
		return q, err
	})
	q.Stale = q.Stale || stale
	return q, err
}

func (p *Provider) History(ctx context.Context, sym provider.Symbol, rng provider.Range, iv provider.Interval) (provider.Series, error) {
	iv, err := provider.ValidateRange(rng, iv) // normalize "" → default so cache keys match
	if err != nil {
		return provider.Series{}, err
	}
	if err := p.knownMissing(sym); err != nil {
		return provider.Series{}, err
	}
	ttl := p.ttl.HistoryDaily
	if iv.Intraday() {
		ttl = p.ttl.HistoryIntraday
	}
	sfKey := "h:" + sym.String() + ":" + string(rng) + ":" + string(iv)
	s, stale, err := lookup(ctx, &p.sf, p.series, seriesKey{sym, rng, iv}, sfKey, ttl, func(ctx context.Context) (provider.Series, error) {
		s, err := p.next.History(ctx, sym, rng, iv)
		p.rememberMissing(sym, err)
		return s, err
	})
	s.Stale = s.Stale || stale
	return s, err
}

func (p *Provider) Search(ctx context.Context, query string) ([]provider.SearchResult, error) {
	key := strings.ToUpper(strings.TrimSpace(query))
	rs, _, err := lookup(ctx, &p.sf, p.search, key, "s:"+key, p.ttl.Search, func(ctx context.Context) ([]provider.SearchResult, error) {
		return p.next.Search(ctx, query)
	})
	return rs, err
}

// lookup returns the fresh cached value for key, else fetches and caches it.
// If the fetch fails with a retryable error or ctx's deadline passes, an
// expired entry is returned with stale set. A ctx that has already ended never
// starts a fetch.
//
// Concurrent calls for sfKey share one fetch. It is detached from the caller's
// cancellation so one client leaving doesn't fail the others (sources enforce
// their own timeouts); the caller still stops waiting when its context ends.
func lookup[K comparable, V any](
	ctx context.Context, sf *singleflight.Group, c *cache.TTL[K, V], key K, sfKey string, ttl time.Duration,
	fetch func(context.Context) (V, error),
) (v V, stale bool, err error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		return v, false, ctx.Err() // caller is gone
	}
	if v, fresh, _ := c.Get(key); fresh {
		return v, false, nil
	}
	v, err = fetchShared(ctx, sf, c, key, sfKey, ttl, fetch)
	if err == nil {
		return v, false, nil
	}
	if provider.Retryable(err) || errors.Is(err, context.DeadlineExceeded) {
		if old, _, ok := c.Get(key); ok {
			return old, true, nil
		}
	}
	return v, false, err
}

// fetchShared is lookup's cache miss path.
func fetchShared[K comparable, V any](
	ctx context.Context, sf *singleflight.Group, c *cache.TTL[K, V], key K, sfKey string, ttl time.Duration,
	fetch func(context.Context) (V, error),
) (v V, err error) {
	if err := ctx.Err(); err != nil {
		return v, err
	}
	ch := sf.DoChan(sfKey, func() (any, error) {
		v, err := fetch(context.WithoutCancel(ctx))
		if err != nil {
			return nil, err
		}
		c.Set(key, v, ttl)
		return v, nil
	})
	select {
	case r := <-ch:
		if r.Err != nil {
			return v, r.Err
		}
		return r.Val.(V), nil
	case <-ctx.Done():
		return v, ctx.Err()
	}
}

// knownMissing returns the remembered error if sym is known not to exist.
func (p *Provider) knownMissing(sym provider.Symbol) error {
	if err, fresh, ok := p.missing.Get(sym); ok && fresh {
		return err
	}
	return nil
}

func (p *Provider) rememberMissing(sym provider.Symbol, err error) {
	if errors.Is(err, provider.ErrNotFound) {
		p.missing.Set(sym, err, p.ttl.NotFound)
	}
}

var _ provider.Provider = (*Provider)(nil)
