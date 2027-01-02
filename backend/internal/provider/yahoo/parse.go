package yahoo

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

func buildQuote(sym stock.Symbol, r chartResult) (stock.Quote, error) {
	m := r.Meta
	price := m.RegularMarketPrice
	prev := m.PreviousClose
	if prev <= 0 && m.RegularMarketChangePercent != nil && *m.RegularMarketChangePercent > -100 {
		prev = price / (1 + *m.RegularMarketChangePercent/100)
	}
	if prev <= 0 {
		return stock.Quote{}, fmt.Errorf("%w: %s: no previous close", provider.ErrUpstream, sym)
	}

	hi, lo, vol := m.RegularMarketDayHigh, m.RegularMarketDayLow, m.RegularMarketVolume
	if hi <= 0 || lo <= 0 {
		hi, lo = price, price
		for _, c := range candles(r, stock.Interval5m) {
			hi, lo = math.Max(hi, c.High), math.Min(lo, c.Low)
		}
	}

	change := price - prev
	return stock.Quote{
		Symbol:        sym,
		Name:          firstNonEmpty(m.LongName, m.ShortName, sym.String()),
		Exchange:      exchangeName(m.ExchangeName, m.FullExchangeName),
		Currency:      m.Currency,
		Price:         price,
		PrevClose:     round(prev, 4),
		Change:        round(change, 4),
		ChangePercent: round(change/prev*100, 2),
		DayHigh:       hi,
		DayLow:        lo,
		Volume:        vol,
		MarketTime:    m.RegularMarketTime,
		Source:        name,
	}, nil
}

// periodSlack absorbs DST shifts when deciding whether a bar starts a new
// period (a week across a DST change is 167h or 169h).
const periodSlack = 2 * time.Hour

// candles converts parallel arrays to bars, skipping null bars, enforcing
// ascending time, and widening high/low to cover open/close (Yahoo data quirk).
//
// For daily and weekly intervals, Yahoo appends the in-progress session as an
// extra bar stamped at the last trade time (e.g. a Wednesday 16:00 bar after
// that week's Monday bar). It falls inside the previous bar's period, so it is
// folded into that bar instead of drawing the period twice.
func candles(r chartResult, iv stock.Interval) []stock.Candle {
	if len(r.Indicators.Quote) == 0 {
		return []stock.Candle{}
	}
	q := r.Indicators.Quote[0]
	var adj []*float64
	if len(r.Indicators.AdjClose) > 0 {
		adj = r.Indicators.AdjClose[0].AdjClose
	}
	out := make([]stock.Candle, 0, len(r.Timestamp))
	for i, ts := range r.Timestamp {
		o, h, l, c := at(q.Open, i), at(q.High, i), at(q.Low, i), at(q.Close, i)
		if o == nil || h == nil || l == nil || c == nil || *o <= 0 || *c <= 0 {
			continue
		}
		if n := len(out); n > 0 && ts <= out[n-1].Time {
			continue
		}
		var ac float64
		if p := at(adj, i); p != nil && *p > 0 {
			ac = *p
		}
		if n := len(out); n > 0 && !iv.Intraday() &&
			ts < out[n-1].Time+int64((iv.Duration()-periodSlack).Seconds()) {
			last := &out[n-1]
			last.Close = *c
			last.AdjClose = ac
			last.High = math.Max(last.High, math.Max(*h, *c))
			last.Low = math.Min(last.Low, math.Min(*l, *c))
			continue
		}
		var v int64
		if p := at(q.Volume, i); p != nil && *p > 0 {
			v = int64(*p)
		}
		out = append(out, stock.Candle{
			Time:     ts,
			Open:     *o,
			High:     math.Max(*h, math.Max(*o, *c)),
			Low:      math.Min(*l, math.Min(*o, *c)),
			Close:    *c,
			Volume:   v,
			AdjClose: ac,
		})
	}
	return out
}

func at(xs []*float64, i int) *float64 {
	if i < len(xs) {
		return xs[i]
	}
	return nil
}

// typeMatches reports whether Yahoo's quote/instrument type fits the symbol:
// indices must be INDEX, currency pairs CURRENCY, everything else a stock or ETF.
func typeMatches(sym stock.Symbol, typ string) bool {
	if sym.Market == stock.MarketFX {
		return typ == "CURRENCY"
	}
	if sym.IsIndex() {
		return typ == "INDEX"
	}
	return typ == "EQUITY" || typ == "ETF"
}

var exchanges = map[string]string{
	"NMS": "NASDAQ", "NGM": "NASDAQ", "NCM": "NASDAQ", "NAS": "NASDAQ",
	"NYQ": "NYSE", "ASE": "NYSE American", "PCX": "NYSE Arca", "BTS": "Cboe BZX",
	"PNK": "OTC", "OQB": "OTC", "OQX": "OTC",
	"KSC": "KOSPI", "KOE": "KOSDAQ",
	"SNP": "S&P", "CXI": "Cboe", // index publishers
}

func exchangeName(code, fallback string) string {
	if v, ok := exchanges[code]; ok {
		return v
	}
	return firstNonEmpty(fallback, code)
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}
