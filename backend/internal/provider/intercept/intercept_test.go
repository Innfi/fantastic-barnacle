package intercept

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/cached"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/mock"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/providertest"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

var (
	now  = time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)
	aapl = stock.MustParseSymbol("AAPL")
)

// source fails quotes with err when set.
type source struct {
	provider.Provider
	err error
}

func newSource() *source {
	return &source{Provider: mock.NewWithClock(func() time.Time { return now })}
}

func (s *source) Quote(ctx context.Context, sym stock.Symbol) (stock.Quote, error) {
	if s.err != nil {
		return stock.Quote{}, s.err
	}
	return s.Provider.Quote(ctx, sym)
}

type sourceWithSeries struct{ *source }

func (s sourceWithSeries) QuoteAndSeries(ctx context.Context, sym stock.Symbol) (stock.Quote, stock.Series, error) {
	q, err := s.Quote(ctx, sym)
	return q, stock.Series{Symbol: sym}, err
}

func TestContractThroughInterceptor(t *testing.T) {
	providertest.Run(t, New(newSource(), Limit(2), LogFailures(nil)), providertest.Fixture{
		Known:       []stock.Symbol{aapl, stock.MustParseSymbol("005930.KS")},
		Unknown:     stock.MustParseSymbol("ZZZZ"),
		SearchQuery: "apple", SearchExpect: aapl,
	})
}

func TestOrderAndCallDetails(t *testing.T) {
	var got []string
	trace := func(name string) Interceptor {
		return func(_ context.Context, c Call, next func() error) error {
			got = append(got, name+" "+c.Op+" "+c.Target)
			return next()
		}
	}
	p := New(sourceWithSeries{newSource()}, trace("a"), trace("b"))
	ctx := context.Background()
	_, _ = p.History(ctx, aapl, stock.Range1M, stock.Interval1d)
	_, _ = p.Search(ctx, "apple")
	q, s, err := p.(provider.QuoteWithSeries).QuoteAndSeries(ctx, aapl)
	if err != nil || q.Symbol != aapl || s.Symbol != aapl {
		t.Errorf("QuoteAndSeries = %+v, %+v, %v", q, s, err)
	}
	want := []string{
		"a history AAPL 1mo/1d", "b history AAPL 1mo/1d",
		"a search apple", "b search apple",
		"a quote AAPL", "b quote AAPL",
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

func TestKeepsQuoteWithSeriesOptional(t *testing.T) {
	if _, ok := New(newSource()).(provider.QuoteWithSeries); ok {
		t.Error("wrapper claims QuoteWithSeries for a source without it")
	}
	if _, ok := New(sourceWithSeries{newSource()}).(provider.QuoteWithSeries); !ok {
		t.Error("wrapper hides the source's QuoteWithSeries")
	}
}

// The cache hides failures from clients by serving stale data; the log must not.
func TestFailureIsLoggedWhenCacheServesStale(t *testing.T) {
	var buf bytes.Buffer
	clock := now
	src := newSource()
	p := cached.New(New(src, LogFailures(slog.New(slog.NewTextHandler(&buf, nil)))), cached.DefaultTTLs(), func() time.Time { return clock })
	ctx := context.Background()
	if _, err := p.Quote(ctx, aapl); err != nil || buf.Len() != 0 {
		t.Fatalf("err = %v, log = %s", err, &buf)
	}

	clock = clock.Add(time.Hour)
	src.err = fmt.Errorf("%w: HTTP 429", provider.ErrRateLimited)
	if q, err := p.Quote(ctx, aapl); err != nil || !q.Stale {
		t.Fatalf("quote stale = %v, err = %v", q.Stale, err)
	}
	if log := buf.String(); strings.Count(log, "\n") != 1 || !strings.Contains(log, "target=AAPL") || !strings.Contains(log, "HTTP 429") {
		t.Errorf("log = %q, want one line naming the symbol and cause", log)
	}
}

func TestExpectedErrorsAreNotLogged(t *testing.T) {
	var buf bytes.Buffer
	src := newSource()
	p := New(src, LogFailures(slog.New(slog.NewTextHandler(&buf, nil))))
	for _, err := range []error{provider.ErrNotFound, stock.ErrInvalidArgument, provider.ErrUnsupported, context.Canceled} {
		src.err = fmt.Errorf("wrapped: %w", err)
		if _, got := p.Quote(context.Background(), aapl); !errors.Is(got, err) {
			t.Errorf("err = %v, want %v", got, err)
		}
	}
	if buf.Len() != 0 {
		t.Errorf("log = %s", &buf)
	}
}

// slowSource records how many quotes run at once.
type slowSource struct {
	*source
	inFlight, peak atomic.Int32
}

func (s *slowSource) Quote(ctx context.Context, sym stock.Symbol) (stock.Quote, error) {
	n := s.inFlight.Add(1)
	defer s.inFlight.Add(-1)
	for p := s.peak.Load(); n > p && !s.peak.CompareAndSwap(p, n); p = s.peak.Load() {
	}
	time.Sleep(10 * time.Millisecond)
	return s.source.Quote(ctx, sym)
}

func TestLimitIsSharedByAllCallers(t *testing.T) {
	src := &slowSource{source: newSource()}
	p := New(src, Limit(3))
	var wg sync.WaitGroup
	for range 4 { // four independent requests of three symbols
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, r := range provider.FetchQuotes(context.Background(), p, []stock.Symbol{aapl, aapl, aapl}) {
				if r.Err != nil {
					t.Error(r.Err)
				}
			}
		}()
	}
	wg.Wait()
	if n := src.peak.Load(); n != 3 {
		t.Errorf("peak concurrency = %d, want 3", n)
	}
}

func TestLimitStopsWaitingWhenContextEnds(t *testing.T) {
	limit := Limit(1)
	release, started := make(chan struct{}), make(chan struct{})
	go func() {
		_ = limit(context.Background(), Call{}, func() error { close(started); <-release; return nil })
	}()
	<-started
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := limit(ctx, Call{}, func() error { t.Error("ran without a slot"); return nil })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}
