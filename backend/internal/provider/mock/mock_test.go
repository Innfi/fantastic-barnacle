package mock

import (
	"context"
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/providertest"
)

var fixedNow = time.Date(2026, 12, 9, 1, 30, 0, 0, time.UTC)

func TestContract(t *testing.T) {
	providertest.Run(t, NewWithClock(func() time.Time { return fixedNow }), providertest.Fixture{
		Known: []provider.Symbol{
			provider.MustParseSymbol("AAPL"),
			provider.MustParseSymbol("005930.KS"),
			provider.MustParseSymbol("999990.KQ"),
			provider.MustParseSymbol("^GSPC"),
			provider.MustParseSymbol("^VIX"),
			provider.MustParseSymbol("^KS11"),
			provider.MustParseSymbol("^KQ11"),
		},
		Unknown:      provider.MustParseSymbol("ZZZZ"),
		SearchQuery:  "samsung",
		SearchExpect: provider.MustParseSymbol("005930.KS"),
		BareKRCode:   "005930",
		BareKRExpect: provider.MustParseSymbol("005930.KS"),
	})
}

func TestDeterministic(t *testing.T) {
	ctx := context.Background()
	sym := provider.MustParseSymbol("NVDA")
	a := NewWithClock(func() time.Time { return fixedNow })
	b := NewWithClock(func() time.Time { return fixedNow })

	qa, _ := a.Quote(ctx, sym)
	qb, _ := b.Quote(ctx, sym)
	if qa != qb {
		t.Fatalf("same clock, different quotes: %+v vs %+v", qa, qb)
	}
	sa, _ := a.History(ctx, sym, provider.Range1M, "")
	sb, _ := b.History(ctx, sym, provider.Range1M, "")
	if len(sa.Candles) != len(sb.Candles) || sa.Candles[0] != sb.Candles[0] {
		t.Fatal("same clock, different history")
	}
}

func TestLastCloseMatchesQuote(t *testing.T) {
	ctx := context.Background()
	m := NewWithClock(func() time.Time { return fixedNow })
	for _, s := range []string{"AAPL", "005930.KS"} {
		sym := provider.MustParseSymbol(s)
		q, _ := m.Quote(ctx, sym)
		h, _ := m.History(ctx, sym, provider.Range1D, "")
		if last := h.Candles[len(h.Candles)-1].Close; last != q.Price {
			t.Errorf("%s: last close %v != quote price %v", s, last, q.Price)
		}
	}
}

func TestPriceMovesOverTime(t *testing.T) {
	ctx := context.Background()
	sym := provider.MustParseSymbol("AAPL")
	q1, _ := NewWithClock(func() time.Time { return fixedNow }).Quote(ctx, sym)
	q2, _ := NewWithClock(func() time.Time { return fixedNow.Add(10 * time.Minute) }).Quote(ctx, sym)
	if q1.Price == q2.Price {
		t.Fatalf("price did not move in 10 minutes: %v", q1.Price)
	}
}

func TestKRWHasNoDecimals(t *testing.T) {
	q, _ := NewWithClock(func() time.Time { return fixedNow }).Quote(context.Background(), provider.MustParseSymbol("000660.KS"))
	if q.Price != float64(int64(q.Price)) || q.Currency != "KRW" {
		t.Fatalf("KRW quote = %v %s", q.Price, q.Currency)
	}
}

func TestIndexQuotes(t *testing.T) {
	q, _ := NewWithClock(func() time.Time { return fixedNow }).Quote(context.Background(), provider.MustParseSymbol("^KS11"))
	if q.Currency != "KRW" || q.Volume <= 0 {
		t.Fatalf("^KS11 quote = %+v", q)
	}
	v, _ := NewWithClock(func() time.Time { return fixedNow }).Quote(context.Background(), provider.MustParseSymbol("^VIX"))
	if v.Volume != 0 || v.Currency != "USD" {
		t.Fatalf("^VIX quote = %+v", v)
	}
}

func TestCandleCounts(t *testing.T) {
	cases := map[[2]string]int{
		{"1d", "5m"}: 78, {"1d", "15m"}: 26, {"5d", "15m"}: 130,
		{"1mo", "1d"}: 21, {"1y", "1wk"}: 50, {"5y", "1wk"}: 252,
	}
	for k, want := range cases {
		if got := candleCount(provider.Range(k[0]), provider.Interval(k[1])); got != want {
			t.Errorf("candleCount(%s, %s) = %d, want %d", k[0], k[1], got, want)
		}
	}
}
