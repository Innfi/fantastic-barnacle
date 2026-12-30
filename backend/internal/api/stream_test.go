package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/market"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/mock"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

type sseEvent struct {
	name string // "" for comments
	data string
}

// switchableMarket lets a test flip open/closed state.
type switchableMarket struct {
	mu sync.Mutex
	st market.Snapshot
}

func (m *switchableMarket) set(us, kr bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.st = market.Snapshot{
		stock.RegionUS: {Open: us},
		stock.RegionKR: {Open: kr},
	}
}

func (m *switchableMarket) at(time.Time) market.Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.st
}

// startStream serves the router and opens /api/stream. Events arrive on the
// returned channel; cancel closes the client connection.
func startStream(t *testing.T, p provider.Provider, mkt *switchableMarket, query string) (<-chan sseEvent, *http.Response, context.CancelFunc) {
	t.Helper()
	h := NewHandlers(p, func() time.Time { return testNow })
	h.marketAt = mkt.at
	return startStreamOn(t, h, query)
}

// startStreamOn is startStream for prepared handlers; it sets fast timing.
func startStreamOn(t *testing.T, h *Handlers, query string) (<-chan sseEvent, *http.Response, context.CancelFunc) {
	t.Helper()
	h.Stream.QuoteInterval = 30 * time.Millisecond
	h.Stream.MarketCheck = 20 * time.Millisecond
	h.Stream.Heartbeat = 25 * time.Millisecond

	srv := httptest.NewServer(LogRequests(NewRouter(h, http.NotFoundHandler())))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		done := make(chan struct{})
		go func() { srv.Close(); close(done) }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("server did not shut down: stream handler ignored client disconnect")
		}
	})

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/stream?"+query, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan sseEvent, 256)
	go func() {
		defer close(events)
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if ev != (sseEvent{}) {
					events <- ev
				}
				ev = sseEvent{}
			case strings.HasPrefix(line, ": "):
				events <- sseEvent{data: strings.TrimPrefix(line, ": ")}
			case strings.HasPrefix(line, "event: "):
				ev.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				ev.data = strings.TrimPrefix(line, "data: ")
			case strings.HasPrefix(line, "retry: "):
				events <- sseEvent{name: "retry", data: strings.TrimPrefix(line, "retry: ")}
			}
		}
	}()
	return events, resp, cancel
}

// collect reads events for d.
func collect(events <-chan sseEvent, d time.Duration) []sseEvent {
	var out []sseEvent
	deadline := time.After(d)
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return out
			}
			out = append(out, ev)
		case <-deadline:
			return out
		}
	}
}

func count(evs []sseEvent, name string) int {
	n := 0
	for _, e := range evs {
		if e.name == name {
			n++
		}
	}
	return n
}

func mockProvider() provider.Provider { return mock.NewWithClock(func() time.Time { return testNow }) }

func TestStreamInitialSnapshot(t *testing.T) {
	mkt := &switchableMarket{}
	mkt.set(false, false)
	events, resp, _ := startStream(t, mockProvider(), mkt, "symbols=AAPL,005930.KS,ZZZZ")

	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}
	evs := collect(events, 60*time.Millisecond)
	if len(evs) < 3 || evs[0].name != "retry" || evs[0].data != "5000" || evs[1].name != "market" || evs[2].name != "quotes" {
		t.Fatalf("first events = %+v", evs)
	}

	var st map[string]market.Status
	if err := json.Unmarshal([]byte(evs[1].data), &st); err != nil || len(st) != 2 {
		t.Fatalf("market payload = %s (%v)", evs[1].data, err)
	}
	var q QuotesResponse
	if err := json.Unmarshal([]byte(evs[2].data), &q); err != nil {
		t.Fatal(err)
	}
	if len(q.Quotes) != 2 || q.Errors["ZZZZ"] == "" {
		t.Fatalf("quotes payload = %s", evs[2].data)
	}
}

func TestStreamPushesOnlyWhileMarketOpen(t *testing.T) {
	mkt := &switchableMarket{}
	mkt.set(false, false)
	events, _, _ := startStream(t, mockProvider(), mkt, "symbols=AAPL")

	closed := collect(events, 200*time.Millisecond)
	if n := count(closed, "quotes"); n != 1 {
		t.Fatalf("closed market: %d quotes events, want only the initial snapshot", n)
	}
	if count(closed, "") == 0 {
		t.Fatal("no heartbeat while idle")
	}

	mkt.set(true, false)
	open := collect(events, 200*time.Millisecond)
	if count(open, "market") != 1 {
		t.Fatalf("open transition: market events = %d", count(open, "market"))
	}
	if n := count(open, "quotes"); n < 3 {
		t.Fatalf("open market: %d quotes events in 200ms at 30ms interval", n)
	}
}

func TestStreamIgnoresOtherRegionsMarket(t *testing.T) {
	mkt := &switchableMarket{}
	mkt.set(true, false) // US open, KR closed
	events, _, _ := startStream(t, mockProvider(), mkt, "symbols=005930.KS")

	if n := count(collect(events, 200*time.Millisecond), "quotes"); n != 1 {
		t.Fatalf("KR-only subscription pushed %d quotes while KR closed", n)
	}
}

func TestStreamFinalQuotesOnClose(t *testing.T) {
	mkt := &switchableMarket{}
	mkt.set(false, true)
	events, _, _ := startStream(t, mockProvider(), mkt, "symbols=005930.KS")
	collect(events, 50*time.Millisecond)

	mkt.set(false, false)
	evs := collect(events, 100*time.Millisecond)
	var sawMarket bool
	for _, e := range evs {
		if e.name == "market" {
			sawMarket = true
			continue
		}
		if sawMarket && e.name == "quotes" {
			return // closing quotes followed the market event
		}
	}
	t.Fatalf("no quotes after close transition: %+v", evs)
}

// delayedKR is a source whose Korean quotes lag 20 minutes, like Yahoo's.
type delayedKR struct{ provider.Provider }

func (d delayedKR) Capabilities() provider.Capabilities {
	c := d.Provider.Capabilities()
	c.QuoteDelay = map[stock.Region]time.Duration{stock.RegionKR: 20 * time.Minute}
	return c
}

// With delayed quotes the closing price only shows up well after the close.
// Uses the real KRX hours (close 15:30 KST).
func TestStreamKeepsPushingUntilDelayedCloseArrives(t *testing.T) {
	kst := time.FixedZone("KST", 9*60*60)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 11, h, m, 0, 0, kst) } // a Friday

	for _, tc := range []struct {
		name, symbols string
		source        provider.Provider
		now           time.Time
		push          bool
	}{
		{"before the close", "005930.KS", delayedKR{mockProvider()}, at(15, 29), true},
		{"tab opened after the close", "005930.KS", delayedKR{mockProvider()}, at(15, 52), true},
		{"delay has passed", "005930.KS", delayedKR{mockProvider()}, at(15, 56), false},
		{"other region", "AAPL", delayedKR{mockProvider()}, at(15, 52), false},
		{"source without delay", "005930.KS", mockProvider(), at(15, 52), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandlers(tc.source, func() time.Time { return tc.now })
			events, _, _ := startStreamOn(t, h, "symbols="+tc.symbols)
			n := count(collect(events, 200*time.Millisecond), "quotes")
			if tc.push && n < 3 || !tc.push && n != 1 {
				t.Errorf("%d quotes events, want repeated pushes = %v", n, tc.push)
			}
		})
	}
}

func TestStreamErrorEventKeepsStreamOpen(t *testing.T) {
	mkt := &switchableMarket{}
	mkt.set(true, true)
	p := failing{mockProvider(), fmt.Errorf("%w: down", provider.ErrUpstream)}
	events, _, _ := startStream(t, p, mkt, "symbols=AAPL")

	evs := collect(events, 150*time.Millisecond)
	if count(evs, "error") < 2 {
		t.Fatalf("want repeated error events on an open stream, got %+v", evs)
	}
	for _, e := range evs {
		if e.name == "error" && !strings.Contains(e.data, "data source unavailable") {
			t.Fatalf("error payload = %s", e.data)
		}
	}
}

func TestStreamBadInput(t *testing.T) {
	h := mockRouter()
	for _, q := range []string{"", "symbols=005930", "symbols=" + manySymbols(MaxSymbols+1)} {
		rec := serve(h, http.MethodGet, "/api/stream?"+q)
		if rec.Code != http.StatusBadRequest || rec.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%q: %d %s", q, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}

func TestStreamEndsOnClientDisconnect(t *testing.T) {
	mkt := &switchableMarket{}
	mkt.set(true, true)
	events, _, cancel := startStream(t, mockProvider(), mkt, "symbols=AAPL")
	collect(events, 50*time.Millisecond)
	cancel()
	// t.Cleanup fails the test if the server can't shut down (handler still running).
}

func TestStreamSurvivesServerWriteTimeout(t *testing.T) {
	mkt := &switchableMarket{}
	mkt.set(true, true)
	h := NewHandlers(mockProvider(), func() time.Time { return testNow })
	h.marketAt = mkt.at
	h.Stream = StreamConfig{QuoteInterval: 50 * time.Millisecond, MarketCheck: time.Second, Heartbeat: time.Second, Retry: time.Second}

	srv := httptest.NewUnstartedServer(LogRequests(NewRouter(h, http.NotFoundHandler())))
	srv.Config.WriteTimeout = 100 * time.Millisecond
	srv.Start()
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/stream?symbols=AAPL", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	sc := bufio.NewScanner(resp.Body)
	start, quotes := time.Now(), 0
	for sc.Scan() && time.Since(start) < 500*time.Millisecond {
		if sc.Text() == "event: quotes" {
			quotes++
		}
	}
	if quotes < 5 {
		t.Fatalf("only %d quotes events in 500ms; stream likely cut by WriteTimeout", quotes)
	}
}

func TestRegionsOfIndices(t *testing.T) {
	got := regionsOf([]stock.Symbol{stock.MustParseSymbol("^KS11"), stock.MustParseSymbol("^VIX")})
	if !slices.Contains(got, stock.RegionKR) || !slices.Contains(got, stock.RegionUS) || len(got) != 2 {
		t.Errorf("regionsOf = %v", got)
	}
	if got := regionsOf([]stock.Symbol{stock.MustParseSymbol("^KQ11")}); slices.Contains(got, stock.RegionUS) {
		t.Errorf("^KQ11 counted as US: %v", got)
	}
}

func TestShutdownEndsStreams(t *testing.T) {
	h := NewHandlers(mock.NewWithClock(func() time.Time { return testNow }), nil)
	srv := httptest.NewUnstartedServer(NewRouter(h, http.NotFoundHandler()))
	srv.Config.RegisterOnShutdown(h.CloseStreams)
	srv.Start()
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/stream?symbols=AAPL")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Config.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown with an open stream: %v", err)
	}
}
