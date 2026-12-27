// Package mock is a deterministic fake data source for offline frontend work
// and tests. Prices drift slowly with the clock so live updates are visible.
package mock

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

const name = "mock"

type entry struct {
	name     string
	exchange string
	typ      string
	base     float64 // reference price
	volume   int64   // typical daily volume
}

// Fake data only. Real company names are used so the UI looks realistic.
var universe = map[provider.Symbol]entry{
	provider.MustParseSymbol("AAPL"):      {"Apple Inc.", "NASDAQ", "EQUITY", 231.40, 48_000_000},
	provider.MustParseSymbol("MSFT"):      {"Microsoft Corp.", "NASDAQ", "EQUITY", 428.15, 20_000_000},
	provider.MustParseSymbol("NVDA"):      {"NVIDIA Corp.", "NASDAQ", "EQUITY", 138.72, 230_000_000},
	provider.MustParseSymbol("SPY"):       {"SPDR S&P 500 ETF", "NYSE Arca", "ETF", 590.10, 45_000_000},
	provider.MustParseSymbol("005930.KS"): {"Samsung Electronics", "KOSPI", "EQUITY", 71300, 14_000_000},
	provider.MustParseSymbol("000660.KS"): {"SK hynix", "KOSPI", "EQUITY", 182400, 3_000_000},
	provider.MustParseSymbol("999990.KQ"): {"Mock KOSDAQ Corp.", "KOSDAQ", "EQUITY", 15250, 800_000},
	provider.MustParseSymbol("^GSPC"):     {"S&P 500", "S&P", "INDEX", 6050.25, 2_800_000_000},
	provider.MustParseSymbol("^VIX"):      {"CBOE Volatility Index", "Cboe", "INDEX", 17.40, 0}, // no volume, like Yahoo
	provider.MustParseSymbol("^KS11"):     {"KOSPI Composite Index", "KOSPI", "INDEX", 2480.12, 450_000},
	provider.MustParseSymbol("^KQ11"):     {"KOSDAQ Composite Index", "KOSDAQ", "INDEX", 690.55, 900_000},
}

// Source is the mock provider.
type Source struct {
	now func() time.Time
}

// New is the registry constructor.
func New(_ provider.Config, _ *http.Client) (provider.Provider, error) {
	return &Source{now: time.Now}, nil
}

// NewWithClock returns a mock with a fixed clock, for deterministic tests.
func NewWithClock(now func() time.Time) *Source { return &Source{now: now} }

func (s *Source) Name() string { return name }

func (s *Source) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Markets:   []provider.Market{provider.MarketUS, provider.MarketKS, provider.MarketKQ, provider.MarketIX},
		Intervals: provider.AllIntervals,
		Search:    true,
	}
}

func (s *Source) Quote(ctx context.Context, sym provider.Symbol) (provider.Quote, error) {
	e, err := s.lookup(ctx, sym)
	if err != nil {
		return provider.Quote{}, err
	}
	now := s.now()
	price := s.priceAt(sym, e, now)
	prev := roundPrice(sym, e.base)
	day := s.series(sym, e, provider.Range1D, provider.Interval5m, now)
	hi, lo := price, price
	for _, c := range day {
		hi, lo = math.Max(hi, c.High), math.Min(lo, c.Low)
	}
	return provider.Quote{
		Symbol:        sym,
		Name:          e.name,
		Exchange:      e.exchange,
		Currency:      currency(sym),
		Price:         price,
		PrevClose:     prev,
		Change:        roundPrice(sym, price-prev),
		ChangePercent: math.Round((price-prev)/prev*10000) / 100,
		DayHigh:       hi,
		DayLow:        lo,
		Volume:        e.volume,
		MarketTime:    now.Unix(),
		Source:        name,
	}, nil
}

func (s *Source) History(ctx context.Context, sym provider.Symbol, rng provider.Range, iv provider.Interval) (provider.Series, error) {
	iv, err := provider.ValidateRange(rng, iv)
	if err != nil {
		return provider.Series{}, err
	}
	e, err := s.lookup(ctx, sym)
	if err != nil {
		return provider.Series{}, err
	}
	return provider.Series{
		Symbol:   sym,
		Currency: currency(sym),
		Range:    rng,
		Interval: iv,
		Candles:  s.series(sym, e, rng, iv, s.now()),
		Source:   name,
	}, nil
}

func (s *Source) Search(ctx context.Context, query string) ([]provider.SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	q := strings.ToUpper(strings.TrimSpace(query))
	if q == "" {
		return nil, fmt.Errorf("%w: empty query", provider.ErrInvalidArgument)
	}
	bare := provider.IsBareKRCode(q)
	var out []provider.SearchResult
	for sym, e := range universe {
		match := strings.Contains(sym.String(), q) || strings.Contains(strings.ToUpper(e.name), q)
		if bare {
			match = sym.Region() == provider.RegionKR && sym.Code == q
		}
		if match {
			out = append(out, provider.SearchResult{Symbol: sym, Name: e.name, Exchange: e.exchange, Type: e.typ})
		}
	}
	sortResults(out)
	return out, nil
}

func (s *Source) lookup(ctx context.Context, sym provider.Symbol) (entry, error) {
	if err := ctx.Err(); err != nil {
		return entry{}, err
	}
	e, ok := universe[sym]
	if !ok {
		return entry{}, fmt.Errorf("%w: %s", provider.ErrNotFound, sym)
	}
	return e, nil
}

// priceAt drifts within about ±3% of base, changing once a minute.
func (s *Source) priceAt(sym provider.Symbol, e entry, t time.Time) float64 {
	phase := float64(seed(sym.String())%1000) / 1000 * 2 * math.Pi
	minutes := float64(t.Unix() / 60)
	drift := 0.02*math.Sin(minutes/90+phase) + 0.01*math.Sin(minutes/7+phase*2)
	return roundPrice(sym, e.base*(1+drift))
}

// series generates candles ending at now whose last close equals the current price.
func (s *Source) series(sym provider.Symbol, e entry, rng provider.Range, iv provider.Interval, now time.Time) []provider.Candle {
	n := candleCount(rng, iv)
	step := iv.Duration()
	end := now.Truncate(step)
	rnd := rand.New(rand.NewPCG(seed(sym.String()+string(rng)+string(iv)), uint64(end.Unix()/int64(step.Seconds()))))
	vol := 0.0015 * math.Sqrt(step.Minutes()/5) // per-candle volatility grows with width

	closes := make([]float64, n)
	closes[n-1] = s.priceAt(sym, e, now)
	for i := n - 1; i > 0; i-- {
		closes[i-1] = closes[i] / (1 + (rnd.Float64()-0.5)*2*vol)
	}

	out := make([]provider.Candle, n)
	for i, c := range closes {
		o := c * (1 + (rnd.Float64()-0.5)*vol)
		if i > 0 {
			o = closes[i-1]
		}
		hi := math.Max(o, c) * (1 + rnd.Float64()*vol*0.6)
		lo := math.Min(o, c) * (1 - rnd.Float64()*vol*0.6)
		perCandle := float64(e.volume) * step.Minutes() / 390
		if !iv.Intraday() {
			perCandle = float64(e.volume) * step.Hours() / 24
		}
		out[i] = provider.Candle{
			Time:   end.Add(-time.Duration(n-1-i) * step).Unix(),
			Open:   roundPrice(sym, o),
			High:   roundPrice(sym, hi),
			Low:    roundPrice(sym, lo),
			Close:  roundPrice(sym, c),
			Volume: int64(perCandle * (0.5 + rnd.Float64())),

			AdjClose: roundPrice(sym, c), // the mock pays no dividends
		}
	}
	return out
}

// candleCount approximates the number of bars Yahoo returns (390 trading
// minutes per day applies to both NYSE and KRX).
func candleCount(rng provider.Range, iv provider.Interval) int {
	days := map[provider.Range]int{
		provider.Range1D: 1, provider.Range5D: 5, provider.Range1M: 21,
		provider.Range6M: 126, provider.Range1Y: 252, provider.Range5Y: 1260,
	}[rng]
	switch {
	case iv.Intraday():
		return days * 390 / int(iv.Duration().Minutes())
	case iv == provider.Interval1wk:
		return max(days/5, 1)
	default:
		return days
	}
}

func currency(sym provider.Symbol) string {
	if sym.Region() == provider.RegionKR {
		return "KRW"
	}
	return "USD"
}

// roundPrice: KRW stocks in whole won; USD and all index points to 2 decimals.
func roundPrice(sym provider.Symbol, v float64) float64 {
	if sym.Region() == provider.RegionKR && !sym.IsIndex() {
		return math.Round(v)
	}
	return math.Round(v*100) / 100
}

func seed(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

func sortResults(rs []provider.SearchResult) {
	slices.SortFunc(rs, func(a, b provider.SearchResult) int {
		return strings.Compare(a.Symbol.String(), b.Symbol.String())
	})
}
