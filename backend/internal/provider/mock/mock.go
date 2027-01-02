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
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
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
var universe = map[stock.Symbol]entry{
	stock.MustParseSymbol("AAPL"):      {"Apple Inc.", "NASDAQ", "EQUITY", 231.40, 48_000_000},
	stock.MustParseSymbol("MSFT"):      {"Microsoft Corp.", "NASDAQ", "EQUITY", 428.15, 20_000_000},
	stock.MustParseSymbol("NVDA"):      {"NVIDIA Corp.", "NASDAQ", "EQUITY", 138.72, 230_000_000},
	stock.MustParseSymbol("SPY"):       {"SPDR S&P 500 ETF", "NYSE Arca", "ETF", 590.10, 45_000_000},
	stock.MustParseSymbol("005930.KS"): {"Samsung Electronics", "KOSPI", "EQUITY", 71300, 14_000_000},
	stock.MustParseSymbol("000660.KS"): {"SK hynix", "KOSPI", "EQUITY", 182400, 3_000_000},
	stock.MustParseSymbol("999990.KQ"): {"Mock KOSDAQ Corp.", "KOSDAQ", "EQUITY", 15250, 800_000},
	stock.MustParseSymbol("^GSPC"):     {"S&P 500", "S&P", "INDEX", 6050.25, 2_800_000_000},
	stock.MustParseSymbol("^VIX"):      {"CBOE Volatility Index", "Cboe", "INDEX", 17.40, 0}, // no volume, like Yahoo
	stock.MustParseSymbol("^KS11"):     {"KOSPI Composite Index", "KOSPI", "INDEX", 2480.12, 450_000},
	stock.MustParseSymbol("^KQ11"):     {"KOSDAQ Composite Index", "KOSDAQ", "INDEX", 690.55, 900_000},
	stock.USDKRW:                       {"USD/KRW", "CCY", "CURRENCY", 1400, 0},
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
		Markets:   []stock.Market{stock.MarketUS, stock.MarketKS, stock.MarketKQ, stock.MarketIX, stock.MarketFX},
		Intervals: stock.AllIntervals,
		Search:    true,
	}
}

func (s *Source) Quote(ctx context.Context, sym stock.Symbol) (stock.Quote, error) {
	e, err := s.lookup(ctx, sym)
	if err != nil {
		return stock.Quote{}, err
	}
	now := s.now()
	price := s.priceAt(sym, e, now)
	prev := roundPrice(sym, e.base)
	day := s.series(sym, e, stock.Range1D, stock.Interval5m, now)
	hi, lo := price, price
	for _, c := range day {
		hi, lo = math.Max(hi, c.High), math.Min(lo, c.Low)
	}
	return stock.Quote{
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

func (s *Source) History(ctx context.Context, sym stock.Symbol, rng stock.Range, iv stock.Interval) (stock.Series, error) {
	iv, err := stock.ValidateRange(rng, iv)
	if err != nil {
		return stock.Series{}, err
	}
	e, err := s.lookup(ctx, sym)
	if err != nil {
		return stock.Series{}, err
	}
	return stock.Series{
		Symbol:   sym,
		Currency: currency(sym),
		Range:    rng,
		Interval: iv,
		Candles:  s.series(sym, e, rng, iv, s.now()),
		Source:   name,
	}, nil
}

func (s *Source) Search(ctx context.Context, query string) ([]stock.SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	q := strings.ToUpper(strings.TrimSpace(query))
	if q == "" {
		return nil, fmt.Errorf("%w: empty query", stock.ErrInvalidArgument)
	}
	bare := stock.IsBareKRCode(q)
	var out []stock.SearchResult
	for sym, e := range universe {
		if sym.Market == stock.MarketFX {
			continue // not something to watch or hold
		}
		match := strings.Contains(sym.String(), q) || strings.Contains(strings.ToUpper(e.name), q)
		if bare {
			match = sym.Region() == stock.RegionKR && sym.Code == q
		}
		if match {
			out = append(out, stock.SearchResult{Symbol: sym, Name: e.name, Exchange: e.exchange, Type: e.typ})
		}
	}
	sortResults(out)
	return out, nil
}

func (s *Source) lookup(ctx context.Context, sym stock.Symbol) (entry, error) {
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
func (s *Source) priceAt(sym stock.Symbol, e entry, t time.Time) float64 {
	phase := float64(seed(sym.String())%1000) / 1000 * 2 * math.Pi
	minutes := float64(t.Unix() / 60)
	drift := 0.02*math.Sin(minutes/90+phase) + 0.01*math.Sin(minutes/7+phase*2)
	return roundPrice(sym, e.base*(1+drift))
}

// series generates candles ending at now whose last close equals the current price.
func (s *Source) series(sym stock.Symbol, e entry, rng stock.Range, iv stock.Interval, now time.Time) []stock.Candle {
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

	out := make([]stock.Candle, n)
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
		out[i] = stock.Candle{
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
func candleCount(rng stock.Range, iv stock.Interval) int {
	days := map[stock.Range]int{
		stock.Range1D: 1, stock.Range5D: 5, stock.Range1M: 21,
		stock.Range6M: 126, stock.Range1Y: 252, stock.Range5Y: 1260,
	}[rng]
	switch {
	case iv.Intraday():
		return days * 390 / int(iv.Duration().Minutes())
	case iv == stock.Interval1wk:
		return max(days/5, 1)
	default:
		return days
	}
}

func currency(sym stock.Symbol) string {
	if sym.Region() == stock.RegionKR || sym.Market == stock.MarketFX {
		return "KRW"
	}
	return "USD"
}

// roundPrice: KRW stocks in whole won; USD and all index points to 2 decimals.
func roundPrice(sym stock.Symbol, v float64) float64 {
	if sym.Region() == stock.RegionKR && !sym.IsIndex() {
		return math.Round(v)
	}
	return math.Round(v*100) / 100
}

func seed(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

func sortResults(rs []stock.SearchResult) {
	slices.SortFunc(rs, func(a, b stock.SearchResult) int {
		return strings.Compare(a.Symbol.String(), b.Symbol.String())
	})
}
