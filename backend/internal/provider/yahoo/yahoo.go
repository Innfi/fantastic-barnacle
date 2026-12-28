// Package yahoo is a keyless data source backed by Yahoo Finance's unofficial
// chart (v8) and search (v1) endpoints. Covers US, KOSPI and KOSDAQ listings
// plus the indices in provider.SupportedIndices.
//
// Quirks handled here (verified against live responses, see testdata/):
//   - A wrong market suffix (e.g. "005930.KQ" for a KOSPI stock) returns 200
//     with a junk MUTUALFUND record and no candles, not 404. Results whose
//     instrumentType doesn't fit the symbol (EQUITY/ETF, or INDEX for an
//     index) are therefore treated as not found.
//   - meta.chartPreviousClose is the close before the requested range starts,
//     not yesterday's close. Prev close comes from meta.previousClose (present
//     for range=1d) or is derived from regularMarketChangePercent.
//   - meta.fulldayChange includes extended hours; not used.
//   - Search with non-Latin text (e.g. Korean names) returns 400; mapped to
//     "no results".
package yahoo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

const (
	name           = "yahoo"
	defaultBaseURL = "https://query1.finance.yahoo.com"
	// Yahoo rejects requests without a browser-like User-Agent.
	userAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"
	maxBodyBytes = 8 << 20
	maxQueryLen  = 64
)

// Source is the Yahoo provider.
type Source struct {
	hc      *http.Client
	base    string
	timeout time.Duration
}

// New is the registry constructor. cfg.Extra["base_url"] overrides the API
// host (tests point it at an httptest server).
func New(cfg provider.Config, hc *http.Client) (provider.Provider, error) {
	if hc == nil {
		hc = http.DefaultClient
	}
	base := defaultBaseURL
	if v := cfg.Extra["base_url"]; v != "" {
		if _, err := url.Parse(v); err != nil {
			return nil, fmt.Errorf("base_url: %w", err)
		}
		base = strings.TrimRight(v, "/")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Source{hc: hc, base: base, timeout: timeout}, nil
}

func (s *Source) Name() string { return name }

func (s *Source) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Markets:   []provider.Market{provider.MarketUS, provider.MarketKS, provider.MarketKQ, provider.MarketIX},
		Intervals: provider.AllIntervals,
		Search:    true,
	}
}

// Quote fetches range=1d&interval=5m: meta carries the live price and
// previousClose, and the candles fill in day high/low if meta lacks them.
func (s *Source) Quote(ctx context.Context, sym provider.Symbol) (provider.Quote, error) {
	q, _, err := s.QuoteAndSeries(ctx, sym)
	return q, err
}

// QuoteAndSeries implements provider.QuoteWithSeries: the quote's chart call
// is exactly the 1D/5m history request.
func (s *Source) QuoteAndSeries(ctx context.Context, sym provider.Symbol) (provider.Quote, provider.Series, error) {
	r, err := s.chart(ctx, sym, provider.Range1D, provider.Interval5m)
	if err != nil {
		return provider.Quote{}, provider.Series{}, err
	}
	q, err := buildQuote(sym, r)
	if err != nil {
		return provider.Quote{}, provider.Series{}, err
	}
	return q, provider.Series{
		Symbol:   sym,
		Currency: r.Meta.Currency,
		Range:    provider.Range1D,
		Interval: provider.Interval5m,
		Candles:  candles(r, provider.Interval5m),
		Source:   name,
	}, nil
}

var _ provider.QuoteWithSeries = (*Source)(nil)

func (s *Source) History(ctx context.Context, sym provider.Symbol, rng provider.Range, iv provider.Interval) (provider.Series, error) {
	iv, err := provider.ValidateRange(rng, iv)
	if err != nil {
		return provider.Series{}, err
	}
	r, err := s.chart(ctx, sym, rng, iv)
	if err != nil {
		return provider.Series{}, err
	}
	return provider.Series{
		Symbol:   sym,
		Currency: r.Meta.Currency,
		Range:    rng,
		Interval: iv,
		Candles:  candles(r, iv),
		Source:   name,
	}, nil
}

func (s *Source) Search(ctx context.Context, query string) ([]provider.SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" || len(q) > maxQueryLen {
		return nil, fmt.Errorf("%w: query must be 1-%d characters", provider.ErrInvalidArgument, maxQueryLen)
	}

	params := url.Values{
		"q": {q}, "quotesCount": {"10"}, "newsCount": {"0"}, "listsCount": {"0"}, "enableFuzzyQuery": {"false"},
	}
	var resp searchResponse
	err := s.get(ctx, "/v1/finance/search?"+params.Encode(), &resp)
	if errors.Is(err, provider.ErrInvalidArgument) {
		err, resp = nil, searchResponse{} // e.g. Korean text: Yahoo says "Invalid Search Query"
	}
	if err != nil {
		return nil, err
	}

	bare := provider.IsBareKRCode(q)
	code := strings.ToUpper(q)
	out := []provider.SearchResult{}
	for _, item := range resp.Quotes {
		// ParseSymbol drops foreign listings (AAPL.TO, SMSN.IL) and indices
		// outside the supported list (^KS200, KOSPI.KS).
		sym, err := provider.ParseSymbol(item.Symbol)
		if err != nil || !typeMatches(sym, item.QuoteType) {
			continue
		}
		if bare && (sym.Region() != provider.RegionKR || sym.Code != code) {
			continue
		}
		out = append(out, provider.SearchResult{
			Symbol:   sym,
			Name:     firstNonEmpty(item.LongName, item.ShortName, item.Symbol),
			Exchange: exchangeName(item.Exchange, item.ExchDisp),
			Type:     item.QuoteType,
		})
	}

	if bare && len(out) == 0 {
		return s.probeKR(ctx, code)
	}
	return out, nil
}

// probeKR resolves a bare KRX code when search has no match: try KOSPI, then
// KOSDAQ. A wrong suffix returns a junk 200, so chart() validation decides.
// If neither matches but a probe failed, that error is returned: the code may
// exist, and an empty result would be cached.
func (s *Source) probeKR(ctx context.Context, code string) ([]provider.SearchResult, error) {
	var failed error
	for _, m := range []provider.Market{provider.MarketKS, provider.MarketKQ} {
		sym := provider.Symbol{Code: code, Market: m}
		r, err := s.chart(ctx, sym, provider.Range5D, provider.Interval15m)
		if err != nil {
			if failed == nil && !errors.Is(err, provider.ErrNotFound) {
				failed = err
			}
			continue
		}
		if len(r.Timestamp) == 0 {
			continue
		}
		return []provider.SearchResult{{
			Symbol:   sym,
			Name:     firstNonEmpty(r.Meta.LongName, r.Meta.ShortName, sym.String()),
			Exchange: exchangeName(r.Meta.ExchangeName, r.Meta.FullExchangeName),
			Type:     r.Meta.InstrumentType,
		}}, nil
	}
	if failed != nil {
		return nil, failed
	}
	return []provider.SearchResult{}, nil
}

// chart fetches and validates one chart result.
func (s *Source) chart(ctx context.Context, sym provider.Symbol, rng provider.Range, iv provider.Interval) (chartResult, error) {
	params := url.Values{"range": {string(rng)}, "interval": {string(iv)}, "includePrePost": {"false"}}
	var resp chartResponse
	if err := s.get(ctx, "/v8/finance/chart/"+url.PathEscape(sym.String())+"?"+params.Encode(), &resp); err != nil {
		return chartResult{}, fmt.Errorf("%s: %w", sym, err)
	}
	if e := resp.Chart.Error; e != nil {
		if strings.EqualFold(e.Code, "Not Found") {
			return chartResult{}, fmt.Errorf("%w: %s", provider.ErrNotFound, sym)
		}
		return chartResult{}, fmt.Errorf("%w: %s: %s: %s", provider.ErrUpstream, sym, e.Code, e.Description)
	}
	if len(resp.Chart.Result) == 0 {
		return chartResult{}, fmt.Errorf("%w: %s", provider.ErrNotFound, sym)
	}
	r := resp.Chart.Result[0]
	if !strings.EqualFold(r.Meta.Symbol, sym.String()) || !typeMatches(sym, r.Meta.InstrumentType) {
		return chartResult{}, fmt.Errorf("%w: %s (yahoo returned %s %s)", provider.ErrNotFound, sym, r.Meta.Symbol, r.Meta.InstrumentType)
	}
	if r.Meta.RegularMarketPrice <= 0 {
		return chartResult{}, fmt.Errorf("%w: %s: no price", provider.ErrUpstream, sym)
	}
	return r, nil
}

// get performs a GET with timeout and maps HTTP failures to sentinel errors.
func (s *Source) get(ctx context.Context, pathAndQuery string, v any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(cctx, http.MethodGet, s.base+pathAndQuery, nil)
	if err != nil {
		return fmt.Errorf("%w: build request: %v", provider.ErrUpstream, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := s.hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err() // caller canceled: not an upstream fault
		}
		return fmt.Errorf("%w: %v", provider.ErrUpstream, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return fmt.Errorf("%w: read body: %v", provider.ErrUpstream, err)
	}

	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusNotFound:
		// Body still carries {"chart":{"error":{"code":"Not Found"}}}; decode below if possible.
		if json.Unmarshal(body, v) == nil {
			return nil
		}
		return provider.ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("%w: yahoo HTTP 429", provider.ErrRateLimited)
	case resp.StatusCode == http.StatusBadRequest:
		return fmt.Errorf("%w: yahoo HTTP 400: %s", provider.ErrInvalidArgument, snippet(body))
	default:
		return fmt.Errorf("%w: yahoo HTTP %d: %s", provider.ErrUpstream, resp.StatusCode, snippet(body))
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("%w: decode: %v", provider.ErrUpstream, err)
	}
	return nil
}

func buildQuote(sym provider.Symbol, r chartResult) (provider.Quote, error) {
	m := r.Meta
	price := m.RegularMarketPrice
	prev := m.PreviousClose
	if prev <= 0 && m.RegularMarketChangePercent != nil && *m.RegularMarketChangePercent > -100 {
		prev = price / (1 + *m.RegularMarketChangePercent/100)
	}
	if prev <= 0 {
		return provider.Quote{}, fmt.Errorf("%w: %s: no previous close", provider.ErrUpstream, sym)
	}

	hi, lo, vol := m.RegularMarketDayHigh, m.RegularMarketDayLow, m.RegularMarketVolume
	if hi <= 0 || lo <= 0 {
		hi, lo = price, price
		for _, c := range candles(r, "") {
			hi, lo = math.Max(hi, c.High), math.Min(lo, c.Low)
		}
	}

	change := price - prev
	return provider.Quote{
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
func candles(r chartResult, iv provider.Interval) []provider.Candle {
	if len(r.Indicators.Quote) == 0 {
		return []provider.Candle{}
	}
	q := r.Indicators.Quote[0]
	var adj []*float64
	if len(r.Indicators.AdjClose) > 0 {
		adj = r.Indicators.AdjClose[0].AdjClose
	}
	out := make([]provider.Candle, 0, len(r.Timestamp))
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
		out = append(out, provider.Candle{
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
// indices must be INDEX, everything else a stock or ETF.
func typeMatches(sym provider.Symbol, typ string) bool {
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

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}
