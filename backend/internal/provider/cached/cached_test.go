package cached

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/mock"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/providertest"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// spy counts upstream calls, can fail on demand, and can block until released.
type spy struct {
	provider.Provider
	quotes, history, search, both atomic.Int32
	fail                          atomic.Pointer[error]
	gate                          chan struct{} // if non-nil, calls wait on it
}

func (s *spy) err() error {
	if p := s.fail.Load(); p != nil {
		return *p
	}
	return nil
}

func (s *spy) wait(ctx context.Context) {
	if s.gate != nil {
		select {
		case <-s.gate:
		case <-ctx.Done():
		}
	}
}

func (s *spy) Quote(ctx context.Context, sym provider.Symbol) (provider.Quote, error) {
	s.quotes.Add(1)
	s.wait(ctx)
	if err := s.err(); err != nil {
		return provider.Quote{}, err
	}
	return s.Provider.Quote(ctx, sym)
}

func (s *spy) History(ctx context.Context, sym provider.Symbol, rng provider.Range, iv provider.Interval) (provider.Series, error) {
	s.history.Add(1)
	if err := s.err(); err != nil {
		return provider.Series{}, err
	}
	return s.Provider.History(ctx, sym, rng, iv)
}

func (s *spy) Search(ctx context.Context, q string) ([]provider.SearchResult, error) {
	s.search.Add(1)
	if err := s.err(); err != nil {
		return nil, err
	}
	return s.Provider.Search(ctx, q)
}

// bothSpy additionally implements QuoteWithSeries.
type bothSpy struct{ *spy }

func (b bothSpy) QuoteAndSeries(ctx context.Context, sym provider.Symbol) (provider.Quote, provider.Series, error) {
	b.both.Add(1)
	if err := b.err(); err != nil {
		return provider.Quote{}, provider.Series{}, err
	}
	q, err := b.Provider.Quote(ctx, sym)
	if err != nil {
		return q, provider.Series{}, err
	}
	s, err := b.Provider.History(ctx, sym, provider.Range1D, provider.Interval5m)
	return q, s, err
}

var (
	aapl = provider.MustParseSymbol("AAPL")
	ss   = provider.MustParseSymbol("005930.KS")
	zzzz = provider.MustParseSymbol("ZZZZ")
)

func setup(t *testing.T) (*Provider, *spy, *clock) {
	t.Helper()
	clk := &clock{t: time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)}
	s := &spy{Provider: mock.NewWithClock(clk.now)}
	return New(s, DefaultTTLs(), clk.now), s, clk
}

func setErr(s *spy, err error) {
	if err == nil {
		s.fail.Store(nil)
		return
	}
	s.fail.Store(&err)
}

func TestContractThroughCache(t *testing.T) {
	clk := &clock{t: time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)}
	providertest.Run(t, New(mock.NewWithClock(clk.now), DefaultTTLs(), clk.now), providertest.Fixture{
		Known:        []provider.Symbol{aapl, ss},
		Unknown:      zzzz,
		SearchQuery:  "samsung",
		SearchExpect: ss,
	})
}

func TestQuoteCaching(t *testing.T) {
	c, s, clk := setup(t)
	ctx := context.Background()

	for range 3 {
		if _, err := c.Quote(ctx, aapl); err != nil {
			t.Fatal(err)
		}
	}
	if n := s.quotes.Load(); n != 1 {
		t.Fatalf("upstream calls = %d, want 1 while fresh", n)
	}

	clk.advance(56 * time.Second)
	_, _ = c.Quote(ctx, aapl)
	if n := s.quotes.Load(); n != 2 {
		t.Fatalf("upstream calls = %d, want 2 after TTL", n)
	}
}

func TestSingleflight(t *testing.T) {
	c, s, _ := setup(t)
	s.gate = make(chan struct{})

	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.Quote(context.Background(), aapl)
			errs <- err
		}()
	}
	time.Sleep(50 * time.Millisecond) // let all goroutines join the flight
	close(s.gate)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := s.quotes.Load(); n != 1 {
		t.Fatalf("upstream calls = %d, want 1 for 20 concurrent callers", n)
	}
}

func TestCallerCancelDoesNotPoisonOthers(t *testing.T) {
	c, s, _ := setup(t)
	s.gate = make(chan struct{})

	ctx1, cancel1 := context.WithCancel(context.Background())
	res1 := make(chan error, 1)
	go func() { _, err := c.Quote(ctx1, aapl); res1 <- err }()
	time.Sleep(20 * time.Millisecond)

	res2 := make(chan error, 1)
	go func() { _, err := c.Quote(context.Background(), aapl); res2 <- err }()
	time.Sleep(20 * time.Millisecond)

	cancel1()
	if err := <-res1; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled caller err = %v", err)
	}
	close(s.gate)
	if err := <-res2; err != nil {
		t.Fatalf("other caller err = %v, want success", err)
	}
}

func TestStaleOnUpstreamError(t *testing.T) {
	c, s, clk := setup(t)
	ctx := context.Background()

	fresh, _ := c.Quote(ctx, aapl)
	_, _ = c.History(ctx, aapl, provider.Range1M, "")
	_, _ = c.Search(ctx, "apple")
	clk.advance(time.Hour)
	setErr(s, fmt.Errorf("%w: boom", provider.ErrUpstream))

	q, err := c.Quote(ctx, aapl)
	if err != nil || !q.Stale || q.Price != fresh.Price {
		t.Fatalf("quote = %+v, %v; want stale copy", q, err)
	}
	h, err := c.History(ctx, aapl, provider.Range1M, provider.Interval1d)
	if err != nil || !h.Stale {
		t.Fatalf("history stale = %v, %v", h.Stale, err)
	}
	if rs, err := c.Search(ctx, " Apple "); err != nil || len(rs) == 0 {
		t.Fatalf("search = %v, %v", rs, err)
	}

	// Stale flag must not leak into the stored entry.
	setErr(s, nil)
	q2, _ := c.Quote(ctx, aapl)
	if q2.Stale {
		t.Fatal("fresh quote after recovery is marked stale")
	}
}

func TestNoStaleWithoutCacheOrForNonRetryable(t *testing.T) {
	c, s, clk := setup(t)
	ctx := context.Background()

	setErr(s, provider.ErrUpstream)
	if _, err := c.Quote(ctx, aapl); !errors.Is(err, provider.ErrUpstream) {
		t.Fatalf("no cache: err = %v", err)
	}

	setErr(s, nil)
	_, _ = c.Quote(ctx, ss)
	clk.advance(time.Hour)
	setErr(s, provider.ErrInvalidArgument)
	if _, err := c.Quote(ctx, ss); !errors.Is(err, provider.ErrInvalidArgument) {
		t.Fatalf("non-retryable err = %v, want it returned, not stale data", err)
	}
}

func TestStaleOnDeadline(t *testing.T) {
	c, s, clk := setup(t)
	syms := []provider.Symbol{aapl, ss, provider.MustParseSymbol("MSFT")}
	for _, sym := range syms {
		if _, err := c.Quote(context.Background(), sym); err != nil {
			t.Fatal(err)
		}
	}
	clk.advance(time.Hour)
	s.gate = make(chan struct{}) // upstream hangs
	defer close(s.gate)
	before := s.quotes.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	// Limit 1: one symbol waits on upstream, the others are still queued.
	for _, r := range provider.FetchQuotes(ctx, c, syms, 1) {
		if r.Err != nil {
			t.Errorf("%s: err = %v, want the stale copy", r.Symbol, r.Err)
		}
	}
	if n := s.quotes.Load() - before; n > 1 {
		t.Errorf("%d upstream calls, want 1: an expired context must not start fetches", n)
	}
	if _, err := c.Quote(ctx, zzzz); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("nothing cached: err = %v", err)
	}
}

func TestNegativeCache(t *testing.T) {
	c, s, clk := setup(t)
	ctx := context.Background()

	for range 3 {
		if _, err := c.Quote(ctx, zzzz); !errors.Is(err, provider.ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
	}
	if _, err := c.History(ctx, zzzz, provider.Range1M, ""); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("history err = %v", err)
	}
	if n := s.quotes.Load() + s.history.Load(); n != 1 {
		t.Fatalf("upstream calls = %d, want 1 (not-found is cached)", n)
	}
	clk.advance(11 * time.Minute)
	_, _ = c.Quote(ctx, zzzz)
	if n := s.quotes.Load(); n != 2 {
		t.Fatalf("upstream calls = %d after negative TTL, want 2", n)
	}
}

func TestHistoryKeyNormalized(t *testing.T) {
	c, s, _ := setup(t)
	ctx := context.Background()
	_, _ = c.History(ctx, aapl, provider.Range1M, "")
	_, _ = c.History(ctx, aapl, provider.Range1M, provider.Interval1d)
	if n := s.history.Load(); n != 1 {
		t.Fatalf("upstream calls = %d, want 1 (default interval shares key)", n)
	}
	if _, err := c.History(ctx, aapl, "2y", ""); !errors.Is(err, provider.ErrInvalidArgument) {
		t.Fatalf("invalid range err = %v", err)
	}
}

func TestQuoteFillsIntradaySeries(t *testing.T) {
	clk := &clock{t: time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)}
	s := &spy{Provider: mock.NewWithClock(clk.now)}
	c := New(bothSpy{s}, DefaultTTLs(), clk.now)
	ctx := context.Background()

	if _, err := c.Quote(ctx, aapl); err != nil {
		t.Fatal(err)
	}
	h, err := c.History(ctx, aapl, provider.Range1D, "")
	if err != nil || len(h.Candles) == 0 {
		t.Fatalf("history = %v, %v", h, err)
	}
	if s.both.Load() != 1 || s.history.Load() != 0 {
		t.Fatalf("both=%d history=%d; want 1D chart served from the quote's call", s.both.Load(), s.history.Load())
	}
}

func TestTTLsForStreamInterval(t *testing.T) {
	for interval, want := range map[time.Duration]time.Duration{
		5 * time.Second:  2500 * time.Millisecond,
		30 * time.Second: 25 * time.Second,
		60 * time.Second: 55 * time.Second,
		5 * time.Minute:  55 * time.Second, // never longer than the default
	} {
		got := DefaultTTLs().ForStreamInterval(interval)
		if got.Quote != want {
			t.Errorf("interval %s: quote TTL = %s, want %s", interval, got.Quote, want)
		}
		if got.HistoryDaily != DefaultTTLs().HistoryDaily {
			t.Errorf("interval %s: changed other TTLs", interval)
		}
	}
}
