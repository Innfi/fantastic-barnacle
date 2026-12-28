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
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

const (
	name           = "yahoo"
	defaultBaseURL = "https://query1.finance.yahoo.com"
	maxQueryLen    = 64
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
