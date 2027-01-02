package yahoo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/providertest"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// Fixtures in testdata/ are real Yahoo responses recorded 2026-12-10.

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeYahoo serves recorded fixtures and counts requests.
func fakeYahoo(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if !strings.Contains(r.UserAgent(), "Mozilla") {
			http.Error(w, "missing UA", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		if sym, ok := strings.CutPrefix(r.URL.Path, "/v8/finance/chart/"); ok {
			rng := r.URL.Query().Get("range")
			file := map[string]string{
				"AAPL":      "chart_AAPL_1d.json",
				"005930.KS": "chart_005930.KS_1d.json",
				"247540.KQ": "chart_247540.KQ_1d.json",
				"005930.KQ": "chart_005930.KQ_bogus.json",
				"^GSPC":     "chart_GSPC_1d.json",
				"^VIX":      "chart_VIX_1d.json",
				"^KS11":     "chart_KS11_1d.json",
				"KRW=X":     "chart_USDKRW_1d.json",
				"SPXX":      "chart_GSPC_1d.json", // equity symbol answered with an index record
			}[sym]
			switch {
			case sym == "AAPL" && (rng == "5y" || rng == "1y" || rng == "6mo"):
				file = "chart_AAPL_5y.json"
			case sym == "005930.KS" && rng == "1mo":
				file = "chart_005930.KS_1mo.json"
			case file == "":
				w.WriteHeader(http.StatusNotFound)
				file = "chart_notfound.json"
			}
			_, _ = w.Write(fixture(t, file))
			return
		}

		if r.URL.Path == "/v1/finance/search" {
			q := r.URL.Query().Get("q")
			for _, c := range q {
				if c > 127 {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write(fixture(t, "search_invalid.json"))
					return
				}
			}
			file := map[string]string{"samsung": "search_samsung.json", "005930": "search_005930.json", "aapl": "search_aapl.json", "vix": "search_vix.json", "kospi": "search_kospi.json"}[strings.ToLower(q)]
			if file == "" {
				_, _ = w.Write([]byte(`{"quotes":[]}`))
				return
			}
			_, _ = w.Write(fixture(t, file))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func newSource(t *testing.T, baseURL string, timeout time.Duration) *Source {
	t.Helper()
	p, err := New(provider.Config{Name: name, Timeout: timeout, Extra: map[string]string{"base_url": baseURL}}, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	return p.(*Source)
}

func TestContract(t *testing.T) {
	srv, _ := fakeYahoo(t)
	providertest.Run(t, newSource(t, srv.URL, 0), providertest.Fixture{
		Known: []stock.Symbol{
			stock.MustParseSymbol("AAPL"),
			stock.MustParseSymbol("005930.KS"),
			stock.MustParseSymbol("247540.KQ"),
		},
		Unknown:      stock.MustParseSymbol("ZZZZ"),
		SearchQuery:  "samsung",
		SearchExpect: stock.MustParseSymbol("005930.KS"),
		BareKRCode:   "005930",
		BareKRExpect: stock.MustParseSymbol("005930.KS"),
	})
}

func TestQuoteValues(t *testing.T) {
	srv, _ := fakeYahoo(t)
	s := newSource(t, srv.URL, 0)

	q, err := s.Quote(context.Background(), stock.MustParseSymbol("005930.KS"))
	if err != nil {
		t.Fatal(err)
	}
	// From fixture meta: price 186900, previousClose 182400 (NOT chartPreviousClose of the 1mo range).
	if q.Price != 186900 || q.PrevClose != 182400 || q.Change != 4500 || q.ChangePercent != 2.47 {
		t.Errorf("price/prev/change/pct = %v/%v/%v/%v", q.Price, q.PrevClose, q.Change, q.ChangePercent)
	}
	if q.Currency != "KRW" || q.Exchange != "KOSPI" || q.Name != "Samsung Electronics Co., Ltd." {
		t.Errorf("currency/exchange/name = %q/%q/%q", q.Currency, q.Exchange, q.Name)
	}
	if q.DayHigh != 191700 || q.DayLow != 184100 || q.Volume <= 0 || q.MarketTime <= 0 {
		t.Errorf("hi/lo/vol/time = %v/%v/%v/%v", q.DayHigh, q.DayLow, q.Volume, q.MarketTime)
	}

	us, err := s.Quote(context.Background(), stock.MustParseSymbol("AAPL"))
	if err != nil {
		t.Fatal(err)
	}
	// AAPL fixture: price 352.27, previousClose 354.05, regularMarketChangePercent -0.503.
	if us.PrevClose != 354.05 || us.ChangePercent != -0.5 || us.Exchange != "NASDAQ" {
		t.Errorf("AAPL prev/pct/exchange = %v/%v/%q", us.PrevClose, us.ChangePercent, us.Exchange)
	}
}

func TestPrevCloseFromChangePercent(t *testing.T) {
	pct := 2.467
	r := chartResult{Meta: chartMeta{Symbol: "005930.KS", Currency: "KRW", InstrumentType: "EQUITY",
		RegularMarketPrice: 186900, RegularMarketChangePercent: &pct}}
	q, err := buildQuote(stock.MustParseSymbol("005930.KS"), r)
	if err != nil {
		t.Fatal(err)
	}
	if q.PrevClose < 182399 || q.PrevClose > 182401 {
		t.Fatalf("derived prev close = %v, want ≈182400", q.PrevClose)
	}

	r.Meta.RegularMarketChangePercent = nil
	if _, err := buildQuote(stock.MustParseSymbol("005930.KS"), r); !errors.Is(err, provider.ErrUpstream) {
		t.Fatalf("no prev close info: err = %v, want ErrUpstream", err)
	}
}

func TestWrongMarketSuffixIsNotFound(t *testing.T) {
	srv, _ := fakeYahoo(t)
	_, err := newSource(t, srv.URL, 0).Quote(context.Background(), stock.MustParseSymbol("005930.KQ"))
	if !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound (Yahoo returns a junk MUTUALFUND record)", err)
	}
}

func TestSearch(t *testing.T) {
	srv, _ := fakeYahoo(t)
	s := newSource(t, srv.URL, 0)
	ctx := context.Background()

	t.Run("filters to supported equities and ETFs", func(t *testing.T) {
		rs, err := s.Search(ctx, "AAPL")
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, r := range rs {
			got[r.Symbol.String()] = true
		}
		// Fixture also has AAPL.TO and AAPL.NE (foreign listings): must be dropped.
		if !got["AAPL"] || got["AAPL.TO"] || got["AAPL.NE"] {
			t.Errorf("results = %v", got)
		}
	})

	t.Run("bare code keeps only the exact KR match", func(t *testing.T) {
		rs, err := s.Search(ctx, "005930")
		if err != nil {
			t.Fatal(err)
		}
		// Fixture also has 005930-USD (crypto): must be dropped.
		if len(rs) != 1 || rs[0].Symbol.String() != "005930.KS" || rs[0].Exchange != "KOSPI" {
			t.Errorf("results = %+v", rs)
		}
	})

	t.Run("bare code missing from search is probed KS then KQ", func(t *testing.T) {
		rs, err := s.Search(ctx, "247540")
		if err != nil {
			t.Fatal(err)
		}
		if len(rs) != 1 || rs[0].Symbol.String() != "247540.KQ" || rs[0].Exchange != "KOSDAQ" {
			t.Errorf("results = %+v", rs)
		}
	})

	t.Run("korean text returns empty, not error", func(t *testing.T) {
		rs, err := s.Search(ctx, "삼성전자")
		if err != nil || len(rs) != 0 {
			t.Errorf("results = %+v, err = %v", rs, err)
		}
	})

	t.Run("too long query", func(t *testing.T) {
		if _, err := s.Search(ctx, strings.Repeat("a", 65)); !errors.Is(err, stock.ErrInvalidArgument) {
			t.Errorf("err = %v", err)
		}
	})
}

// A failed probe must not look like "no such code": the cache would keep the
// empty result for an hour.
func TestSearchProbeFailureIsReported(t *testing.T) {
	probe := func(t *testing.T, ksStatus int, kqFile string) ([]stock.SearchResult, error) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/finance/search":
				_, _ = w.Write([]byte(`{"quotes":[]}`))
			case "/v8/finance/chart/247540.KQ":
				if kqFile != "" {
					_, _ = w.Write(fixture(t, kqFile))
					return
				}
				http.NotFound(w, r)
			default:
				w.WriteHeader(ksStatus)
			}
		}))
		t.Cleanup(srv.Close)
		return newSource(t, srv.URL, 0).Search(context.Background(), "247540")
	}

	if rs, err := probe(t, http.StatusTooManyRequests, ""); !errors.Is(err, provider.ErrRateLimited) {
		t.Errorf("rate limited: results = %+v, err = %v", rs, err)
	}
	if rs, err := probe(t, http.StatusNotFound, ""); err != nil || len(rs) != 0 {
		t.Errorf("unknown code: results = %+v, err = %v", rs, err)
	}
	if rs, err := probe(t, http.StatusTooManyRequests, "chart_247540.KQ_1d.json"); err != nil || len(rs) != 1 {
		t.Errorf("KOSPI probe failed, KOSDAQ matched: results = %+v, err = %v", rs, err)
	}
}

func TestHistoryCandles(t *testing.T) {
	srv, _ := fakeYahoo(t)
	s, err := newSource(t, srv.URL, 0).History(context.Background(), stock.MustParseSymbol("005930.KS"), stock.Range1M, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Candles) != 23 || s.Interval != stock.Interval1d {
		t.Fatalf("candles = %d, interval = %s", len(s.Candles), s.Interval)
	}
	if c := s.Candles[0]; c.Open != 199400 || c.High != 201500 || c.Low != 196400 || c.Close != 198900 || c.Volume != 15289184 {
		t.Errorf("first candle = %+v", c)
	}
}

func TestCandlesSkipNullsAndFixOrder(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	var r chartResult
	r.Timestamp = []int64{100, 200, 200, 300}
	r.Indicators.Quote = append(r.Indicators.Quote, struct {
		Open   []*float64 `json:"open"`
		High   []*float64 `json:"high"`
		Low    []*float64 `json:"low"`
		Close  []*float64 `json:"close"`
		Volume []*float64 `json:"volume"`
	}{
		Open:   []*float64{f(10), nil, f(11), f(12)},
		High:   []*float64{f(9), nil, f(12), f(13)}, // high below open: widened
		Low:    []*float64{f(8), nil, f(10), f(11)},
		Close:  []*float64{f(9.5), nil, f(11.5), f(12.5)},
		Volume: []*float64{f(100), nil, nil, f(300)},
	})
	cs := candles(r, stock.Interval5m)
	if len(cs) != 3 || cs[0].Time != 100 || cs[1].Time != 200 || cs[2].Time != 300 {
		t.Fatalf("candles = %+v", cs)
	}
	if cs[0].High != 10 || cs[1].Volume != 0 {
		t.Errorf("candle fixes wrong: %+v", cs)
	}
}

func TestWeeklyTrailingBarFolded(t *testing.T) {
	srv, _ := fakeYahoo(t)
	s, err := newSource(t, srv.URL, 0).History(context.Background(), stock.MustParseSymbol("AAPL"), stock.Range5Y, stock.Interval1wk)
	if err != nil {
		t.Fatal(err)
	}
	// Fixture ends Mon 2026-12-07 (week bar) + Wed 2026-12-09 16:00 (in-progress bar).
	n := len(s.Candles)
	if n != 262 {
		t.Fatalf("candles = %d, want 262 (trailing bar folded)", n)
	}
	last := s.Candles[n-1]
	if got := time.Unix(last.Time, 0).In(time.UTC).Weekday(); got != time.Monday {
		t.Errorf("last bar starts %s, want Monday", got)
	}
	if last.Close != 352.2699890136719 {
		t.Errorf("last close = %v", last.Close)
	}
	for i := 1; i < n; i++ {
		if d := s.Candles[i].Time - s.Candles[i-1].Time; d < int64((7*24*time.Hour - periodSlack).Seconds()) {
			t.Fatalf("bars %d,%d only %ds apart", i-1, i, d)
		}
	}
}

func TestCandlesFoldKeepsDSTWeeks(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	var r chartResult
	// Mondays 00:00 New York around the 2026-03-08 spring-forward: 167h apart.
	mar2 := time.Date(2026, 3, 2, 0, 0, 0, 0, mustNY(t)).Unix()
	mar9 := time.Date(2026, 3, 9, 0, 0, 0, 0, mustNY(t)).Unix()
	r.Timestamp = []int64{mar2, mar9, mar9 + 2*86400 + 16*3600}
	r.Indicators.Quote = append(r.Indicators.Quote, struct {
		Open   []*float64 `json:"open"`
		High   []*float64 `json:"high"`
		Low    []*float64 `json:"low"`
		Close  []*float64 `json:"close"`
		Volume []*float64 `json:"volume"`
	}{
		Open:   []*float64{f(10), f(11), f(12)},
		High:   []*float64{f(11), f(12), f(15)},
		Low:    []*float64{f(9), f(10), f(8)},
		Close:  []*float64{f(10.5), f(11.5), f(13)},
		Volume: []*float64{f(1), f(2), f(3)},
	})
	cs := candles(r, stock.Interval1wk)
	if len(cs) != 2 || cs[1].Time != mar9 {
		t.Fatalf("candles = %+v", cs)
	}
	if c := cs[1]; c.Close != 13 || c.High != 15 || c.Low != 8 || c.Open != 11 || c.Volume != 2 {
		t.Errorf("folded bar = %+v", c)
	}
}

func mustNY(t *testing.T) *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestIndices(t *testing.T) {
	srv, _ := fakeYahoo(t)
	s := newSource(t, srv.URL, 0)
	ctx := context.Background()

	tests := []struct {
		sym              string
		price, prev, vol float64
		currency         string
	}{
		{"^GSPC", 7349.16, 7301.33, 2973489000, "USD"},
		{"^VIX", 18.12, 17.39, 0, "USD"}, // VIX has no volume
		{"^KS11", 5173.41, 5290.34, 169452, "KRW"},
	}
	for _, tc := range tests {
		q, err := s.Quote(ctx, stock.MustParseSymbol(tc.sym))
		if err != nil {
			t.Fatalf("%s: %v", tc.sym, err)
		}
		if q.Price != tc.price || q.PrevClose != tc.prev || float64(q.Volume) != tc.vol || q.Currency != tc.currency || q.Name == "" {
			t.Errorf("%s quote = %+v", tc.sym, q)
		}
	}

	// An equity symbol answered with an INDEX record is not that symbol.
	if _, err := s.Quote(ctx, stock.MustParseSymbol("SPXX")); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("SPXX err = %v, want ErrNotFound", err)
	}

	for q, want := range map[string]string{"vix": "^VIX", "kospi": "^KS11"} {
		rs, err := s.Search(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range rs {
			got = append(got, r.Symbol.String())
		}
		// Unsupported indices (^VVIX, ^KS200, KOSPI.KS) are dropped; ETFs stay.
		if len(rs) == 0 || got[0] != want || rs[0].Type != "INDEX" || slices.ContainsFunc(got[1:], func(s string) bool { return strings.HasPrefix(s, "^") || strings.HasPrefix(s, "KOSPI") }) {
			t.Errorf("Search(%q) = %v", q, got)
		}
	}
}

func TestTypeMatches(t *testing.T) {
	idx, eq := stock.MustParseSymbol("^GSPC"), stock.MustParseSymbol("AAPL")
	for _, tc := range []struct {
		sym  stock.Symbol
		typ  string
		want bool
	}{
		{idx, "INDEX", true}, {idx, "EQUITY", false}, {idx, "ETF", false},
		{eq, "EQUITY", true}, {eq, "ETF", true}, {eq, "INDEX", false}, {eq, "MUTUALFUND", false},
	} {
		if got := typeMatches(tc.sym, tc.typ); got != tc.want {
			t.Errorf("typeMatches(%s, %s) = %v", tc.sym, tc.typ, got)
		}
	}
}

func TestHTTPErrorMapping(t *testing.T) {
	tests := map[int]error{
		http.StatusTooManyRequests:     provider.ErrRateLimited,
		http.StatusInternalServerError: provider.ErrUpstream,
		http.StatusUnauthorized:        provider.ErrUpstream,
		http.StatusBadGateway:          provider.ErrUpstream,
		http.StatusBadRequest:          provider.ErrUpstream, // our request was wrong, not the user's
	}
	for code, want := range tests {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "nope", code)
		}))
		_, err := newSource(t, srv.URL, 0).Quote(context.Background(), stock.MustParseSymbol("AAPL"))
		srv.Close()
		if !errors.Is(err, want) {
			t.Errorf("HTTP %d: err = %v, want %v", code, err, want)
		}
		if errors.Is(err, stock.ErrInvalidArgument) {
			t.Errorf("HTTP %d blames the caller, so its text would be shown to the client: %v", code, err)
		}
	}
}

func TestMalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"chart": [`))
	}))
	defer srv.Close()
	_, err := newSource(t, srv.URL, 0).Quote(context.Background(), stock.MustParseSymbol("AAPL"))
	if !errors.Is(err, provider.ErrUpstream) {
		t.Fatalf("err = %v", err)
	}
}

func TestTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	start := time.Now()
	_, err := newSource(t, srv.URL, 100*time.Millisecond).Quote(context.Background(), stock.MustParseSymbol("AAPL"))
	if !errors.Is(err, provider.ErrUpstream) || time.Since(start) > 2*time.Second {
		t.Fatalf("err = %v after %s", err, time.Since(start))
	}
}

func TestCallerCancelIsNotUpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	_, err := newSource(t, srv.URL, 5*time.Second).Quote(ctx, stock.MustParseSymbol("AAPL"))
	if !errors.Is(err, context.Canceled) || errors.Is(err, provider.ErrUpstream) {
		t.Fatalf("err = %v, want context.Canceled only", err)
	}
}

// TestLive hits the real Yahoo API. Run with: YAHOO_LIVE=1 go test -run Live ./internal/provider/yahoo
func TestLive(t *testing.T) {
	if os.Getenv("YAHOO_LIVE") == "" {
		t.Skip("set YAHOO_LIVE=1 to run against the real API")
	}
	p, _ := New(provider.Config{Name: name, Timeout: 10 * time.Second}, http.DefaultClient)
	providertest.Run(t, p, providertest.Fixture{
		Known: []stock.Symbol{
			stock.MustParseSymbol("AAPL"),
			stock.MustParseSymbol("005930.KS"),
			stock.MustParseSymbol("247540.KQ"),
			stock.MustParseSymbol("^GSPC"),
			stock.MustParseSymbol("^VIX"),
			stock.MustParseSymbol("^KS11"),
			stock.MustParseSymbol("^KQ11"),
		},
		Unknown:      stock.MustParseSymbol("ZZZZQ"),
		SearchQuery:  "samsung",
		SearchExpect: stock.MustParseSymbol("005930.KS"),
		BareKRCode:   "247540",
		BareKRExpect: stock.MustParseSymbol("247540.KQ"),
	})
}

func TestCandlesAdjustedClose(t *testing.T) {
	var resp chartResponse
	if err := json.Unmarshal(fixture(t, "chart_AAPL_5y.json"), &resp); err != nil {
		t.Fatal(err)
	}
	cs := candles(resp.Chart.Result[0], stock.Interval1wk)
	first, last := cs[0], cs[len(cs)-1]
	if first.AdjClose <= 0 || first.AdjClose >= first.Close {
		t.Errorf("first bar: adjusted %v should be below close %v (dividends since)", first.AdjClose, first.Close)
	}
	// The folded in-progress bar replaces the adjusted close too.
	if last.AdjClose != last.Close {
		t.Errorf("last bar: adjusted %v != close %v", last.AdjClose, last.Close)
	}
}

func TestExchangeRate(t *testing.T) {
	srv, _ := fakeYahoo(t)
	s := newSource(t, srv.URL, time.Second)
	q, err := s.Quote(context.Background(), stock.USDKRW)
	if err != nil {
		t.Fatal(err)
	}
	if q.Currency != "KRW" || q.Price < 500 || q.Price > 3000 {
		t.Errorf("USD/KRW = %v %s", q.Price, q.Currency)
	}
}
