package provider

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// fakeProvider counts concurrent Quote calls; symbols with code "BAD" fail.
type fakeProvider struct {
	inFlight, peak atomic.Int32
}

func (f *fakeProvider) Name() string               { return "fake" }
func (f *fakeProvider) Capabilities() Capabilities { return Capabilities{} }
func (f *fakeProvider) History(context.Context, stock.Symbol, stock.Range, stock.Interval) (stock.Series, error) {
	return stock.Series{}, nil
}
func (f *fakeProvider) Search(context.Context, string) ([]stock.SearchResult, error) { return nil, nil }

func (f *fakeProvider) Quote(ctx context.Context, sym stock.Symbol) (stock.Quote, error) {
	if err := ctx.Err(); err != nil {
		return stock.Quote{}, err
	}
	n := f.inFlight.Add(1)
	defer f.inFlight.Add(-1)
	for {
		p := f.peak.Load()
		if n <= p || f.peak.CompareAndSwap(p, n) {
			break
		}
	}
	time.Sleep(10 * time.Millisecond)
	if sym.Code == "BAD" {
		return stock.Quote{}, fmt.Errorf("%w: %s", ErrNotFound, sym)
	}
	return stock.Quote{Symbol: sym, Price: 1}, nil
}

func TestFetchQuotes(t *testing.T) {
	var syms []stock.Symbol
	for _, c := range []string{"A", "B", "BAD", "C", "D", "E", "F", "G"} {
		syms = append(syms, stock.Symbol{Code: c, Market: stock.MarketUS})
	}
	f := &fakeProvider{}
	res := FetchQuotes(context.Background(), f, syms, 3)

	if len(res) != len(syms) {
		t.Fatalf("got %d results", len(res))
	}
	for i, r := range res {
		if r.Symbol != syms[i] {
			t.Errorf("result %d symbol = %s, want %s (order must be preserved)", i, r.Symbol, syms[i])
		}
		if syms[i].Code == "BAD" {
			if !errors.Is(r.Err, ErrNotFound) {
				t.Errorf("BAD err = %v", r.Err)
			}
		} else if r.Err != nil || r.Value.Symbol != syms[i] {
			t.Errorf("%s: %+v", syms[i], r)
		}
	}
	if p := f.peak.Load(); p > 3 || p < 2 {
		t.Errorf("peak concurrency = %d, want 2..3", p)
	}
}

func TestFetchQuotesCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	syms := []stock.Symbol{stock.MustParseSymbol("A"), stock.MustParseSymbol("B"), stock.MustParseSymbol("C")}
	res := FetchQuotes(ctx, &fakeProvider{}, syms, 1)
	canceled := 0
	for _, r := range res {
		if errors.Is(r.Err, context.Canceled) {
			canceled++
		}
	}
	if canceled != len(syms) {
		t.Errorf("canceled results = %d of %d", canceled, len(syms))
	}
}
