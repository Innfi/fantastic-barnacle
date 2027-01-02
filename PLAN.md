# Stock Dashboard — Plan

Personal stock dashboard for **US** and **Korean (KOSPI/KOSDAQ)** equities.
Not realtime; used ~3h/day max. Polling + caching is sufficient.

## Decisions

| Area | Choice | Why |
|---|---|---|
| Data source | Yahoo Finance (unofficial endpoints) | Free, **no API key**, covers US + KRX |
| Backend | Go (stdlib `net/http`, Go 1.22+ routing) | Single binary, no framework needed |
| Frontend | React + Vite + TypeScript + Tailwind | Reuse previous stack |
| Charts | `lightweight-charts` (candlestick + volume) | Purpose-built for financial charts |
| Transport | HTTP (JSON) + **SSE** for quote push | Runs locally; network cost ~1ms vs Yahoo ~100–500ms, so protocol isn't the bottleneck. SSE removes client polling with stdlib only |
| Update model | Backend pushes quotes over SSE every 60s while a market is open and until delayed closing prices have arrived; backend TTL cache | No realtime requirement |
| Packaging | Frontend build embedded in Go binary (`embed.FS`) | One binary, one port, same origin → no CORS |

## Data source: Yahoo endpoints

All require a browser-like `User-Agent` header. Unofficial — may change or rate-limit; isolate behind a `Provider` interface.

| Purpose | Endpoint |
|---|---|
| History (OHLCV) + current price | `GET https://query1.finance.yahoo.com/v8/finance/chart/{symbol}?range=1mo&interval=1d` |
| Symbol search | `GET https://query1.finance.yahoo.com/v1/finance/search?q={query}` |

Quotes are derived from the chart endpoint's `meta` (`regularMarketPrice`, `previousClose`, `currency`, `exchangeName`, etc.), avoiding the `v7/quote` endpoint which requires cookie/crumb handling.

### Symbol format

| Market | Suffix | Example |
|---|---|---|
| US (NYSE/NASDAQ) | none | `AAPL`, `MSFT` |
| KOSPI | `.KS` | `005930.KS` (Samsung Electronics) |
| KOSDAQ | `.KQ` | `<6-digit code>.KQ` |
| Index | `^` prefix, fixed list | `^GSPC` (S&P 500), `^VIX`, `^KS11` (KOSPI), `^KQ11` (KOSDAQ) |

Indices use `Market` `IX`; their trading-hours region comes from `stock.SupportedIndices` (`Symbol.Region()`; `^GSPC`/`^VIX` → US, `^KS11`/`^KQ11` → KR). The list is fixed because every symbol needs known hours: other `^` symbols (`^N225`, `^KS200`) are rejected. The frontend mirrors the list (`INDICES` in `types/stock.ts`), shows index values as points without a currency sign, and hides the volume pane when a series has no volume (VIX). VIX is calculated ~03:15–16:15 ET but updates only in regular US hours.

Bare 6-digit Korean codes (e.g. `005930`) are resolved via Yahoo search (returns the correct `.KS`/`.KQ` listing); only if search has no match does the source probe the chart endpoint `.KS` then `.KQ`. Resolution happens only in `Provider.Search`; every other call takes strict canonical symbols (`ParseSymbol` rejects bare codes).

### Known caveats

- Korean quotes on Yahoo may be **delayed (~20 min)**. Acceptable for this use case.
- Yahoo search works best with tickers or English names; Korean-name search may be unreliable — support code entry as the primary path for KR.
- Intraday intervals have limited lookback (e.g. `1m` ≈ 7 days, `5m`/`15m` ≈ 60 days).

### Response quirks (verified live, 2026-12-10; recorded in `yahoo/testdata/`)

- **Wrong market suffix doesn't 404.** `005930.KQ` (a KOSPI stock) returns 200 with a junk `instrumentType: MUTUALFUND` record and no candles. The source treats a record whose type doesn't fit the symbol (`EQUITY`/`ETF`, or `INDEX` for an index), or whose `meta.symbol` differs, as not found. Status-code probing alone would be wrong.
- **Indices** (`^GSPC`, `^VIX`, `^KS11`, `^KQ11`) come back as `INDEX` with prices in the exchange currency field (USD/KRW) but are points. `^VIX` reports zero volume everywhere. Search for "kospi" also returns look-alikes (`^KS200`, `KOSPI.KS`, `KOSPI-26.KS`), dropped by `ParseSymbol`.
- **`chartPreviousClose` is the close before the requested range**, not yesterday's close. Use `meta.previousClose` (present for `range=1d`), else derive from `regularMarketChangePercent`.
- **`fulldayChange` includes extended hours** (AAPL: −2.69 vs regular −1.78). Not used.
- **Non-Latin search queries return 400** (`Invalid Search Query`). Mapped to empty results so the UI shows its "use the 6-digit code" hint.
- Search mixes in crypto (`005930-USD`) and foreign listings (`AAPL.TO`, `SMSN.IL`); filtered by `quoteType` and `ParseSymbol`.
- Bars can be null or have high/low not covering open/close; nulls skipped, high/low widened.
- **Daily/weekly series end with an extra in-progress bar** stamped at the last trade time (AAPL 5y/1wk: Monday week bar, then a Wednesday 16:00 bar). It is folded into the previous bar when it falls inside that bar's period (period minus 2h slack, so 167h DST weeks aren't merged).

## Backend (Go)

```
backend/
  go.mod
  cmd/server/main.go          # config, wiring, routes, listen
  internal/config/            # env → Config, validated
  internal/stock/             # domain vocabulary, no I/O; imports no other internal package
    stock.go                  # Quote, Candle, Series, SearchResult, bad-input errors
    symbol.go                 # canonical symbol type + parsing, markets, regions, indices
    timeframe.go              # Range / Interval whitelist + defaults
  internal/provider/
    provider.go               # Provider interface, capabilities, source errors
    batch.go                  # FetchQuotes / FetchHistories: one result per symbol
    factory.go                # Config + Factory types
    registry/
      registry.go             # name → Factory map; New(cfg). Separate pkg: avoids import cycle
    mock/
      mock.go                 # deterministic fake source (offline dev, tests)
    yahoo/
      yahoo.go                # Provider methods (canonical symbols = Yahoo symbols, no mapping)
      client.go               # HTTP client, chart validation, error mapping
      parse.go                # Yahoo JSON → domain types
      types.go                # Yahoo response JSON types
      yahoo_test.go           # parse tests against saved fixtures
      testdata/               # recorded Yahoo responses
    cached/
      cached.go               # decorator: TTL cache + singleflight + stale-on-error
    intercept/
      intercept.go            # decorator: runs interceptors (call limit, failure logging) around every upstream call
    fallback/                 # DEFERRED, not implemented: decorator trying providers in order
    providertest/
      contract.go             # shared contract tests every provider must pass
  internal/cache/
    ttl.go                    # generic map + RWMutex + expiry
  internal/api/
    router.go                 # routes, request logging
    handlers.go, insights.go  # endpoints: request → response body or error
    respond.go                # JSON adapter: deadline, errors → status + public message
    stream.go                 # /api/stream lifecycle: what to push and when
    sse.go                    # Server-Sent Events wire format
  internal/market/
    hours.go                  # US / KRX open-closed by time + holiday list
    hours_test.go
  web/
    embed.go                  # //go:embed all:dist + SPA fallback handler
    dist/                     # Vite build output (gitignored except .gitkeep)
```

### Provider interface

Unqualified domain types here and below (`Symbol`, `Quote`, `Range`, ...) are in `internal/stock`.

```go
type Provider interface {
    Name() string
    Capabilities() Capabilities
    Quote(ctx context.Context, sym Symbol) (Quote, error)                         // one symbol; batch via FetchQuotes
    History(ctx context.Context, sym Symbol, rng Range, iv Interval) (Series, error) // Series = header + []Candle, ascending
    Search(ctx context.Context, query string) ([]SearchResult, error)             // also resolves bare KR codes
}

type Quote struct {
    Symbol        string  `json:"symbol"`
    Name          string  `json:"name"`
    Exchange      string  `json:"exchange"`
    Currency      string  `json:"currency"` // USD | KRW
    Price         float64 `json:"price"`
    PrevClose     float64 `json:"prevClose"`
    Change        float64 `json:"change"`
    ChangePercent float64 `json:"changePercent"`
    DayHigh       float64 `json:"dayHigh"`
    DayLow        float64 `json:"dayLow"`
    Volume        int64   `json:"volume"`
    MarketTime    int64   `json:"marketTime"` // unix seconds
}

type Candle struct {
    Time   int64   `json:"time"` // unix seconds
    Open   float64 `json:"open"`
    High   float64 `json:"high"`
    Low    float64 `json:"low"`
    Close  float64 `json:"close"`
    Volume int64   `json:"volume"`
}
```

### Data source layer (factory)

Goal: swapping Yahoo for another source (Finnhub, Twelve Data, KIS Open API, a mock) touches **one new package + one config value**. Handlers, cache and frontend stay unchanged.

```
handlers ──► Provider (interface)
                 ▲
          cached.Provider        TTL cache + singleflight + stale-on-error
                 ▲
          intercept.New          call limit + failure logging, real upstream calls only
                 ▲
          fallback.Provider      DEFERRED: [primary, secondary, ...]
                 ▲
     yahoo │ finnhub │ mock      concrete sources, built by factory
```

**Rules**

1. **Handlers depend only on `provider.Provider`.** No source-specific types, URLs or JSON outside the source's own package.
2. **Canonical symbols.** The app uses one format everywhere: `AAPL`, `005930.KS`, `<code>.KQ`. Each source maps canonical ↔ its own format internally (e.g. Yahoo: identity; Finnhub: `AAPL` only, no KRX; KIS: `005930` + market code).
   ```go
   type Market string // "US" | "KS" | "KQ"
   type Symbol struct { Code string; Market Market }
   func ParseSymbol(s string) (Symbol, error)
   func (s Symbol) String() string // canonical form
   ```
3. **Normalized errors.** Sources translate their failures into sentinels so handlers map them to HTTP status uniformly:
   ```go
   var (
       ErrInvalidSymbol   = errors.New("invalid symbol")     // → 400
       ErrInvalidArgument = errors.New("invalid argument")   // → 400 (bad range/interval, empty query)
       ErrNotFound    = errors.New("symbol not found")      // → 404
       ErrUnsupported = errors.New("not supported by source") // → 501 / try fallback
       ErrRateLimited = errors.New("rate limited")          // → 503 / try fallback
       ErrUpstream    = errors.New("upstream failure")      // → 502 / try fallback
   )
   ```
4. **Capabilities.** Each source declares what it can do; fallback routing and validation use it.
   ```go
   type Capabilities struct {
       Markets   []Market   // e.g. Yahoo: US, KS, KQ; Finnhub free: US
       Intervals []string   // supported candle intervals
       Search    bool
       QuoteDelay map[Region]time.Duration // e.g. Yahoo: KR 20 min
   }
   // added to the Provider interface:
   Name() string
   Capabilities() Capabilities
   ```
5. **Cross-cutting concerns live in decorators, not sources.** Caching, singleflight, stale-on-error, call limits, failure logging and fallback wrap *any* `Provider`, so a new source gets them for free.

**Factory / registry**

```go
type Config struct {
    Name    string            // "yahoo", "finnhub", "mock"
    Timeout time.Duration
    Extra   map[string]string // source-specific options
}

type Factory func(cfg Config, hc *http.Client) (Provider, error)

// package registry (separate: sources import provider, so provider can't import them)
var sources = map[string]provider.Factory{
    "yahoo": yahoo.New,
    "mock":  mock.New,
    // "finnhub": finnhub.New,  // added when needed
}

func New(cfg provider.Config, hc *http.Client) (provider.Provider, error) // unknown name → error at startup
```

Explicit map (not `init()` self-registration) so available sources are visible in one place.

**Wiring in `main.go`**

```go
if cfg.FallbackProvider != "" {
    return errors.New("FALLBACK_PROVIDER is not implemented yet; unset it")
}
source, err := registry.New(provider.Config{Name: cfg.Provider, Timeout: cfg.HTTPTimeout}, hc)
// ...
source = intercept.New(source, intercept.Limit(maxUpstreamCalls), intercept.LogFailures(nil)) // below the cache: real upstream calls only
p := cached.New(source, cached.DefaultTTLs().ForStreamInterval(cfg.StreamInterval), nil) // outermost: cache wraps everything
handlers := api.NewHandlers(p, nil)
```

**Fallback behaviour** (`fallback.Provider`) — **deferred, not implemented.** Design for when a second real source exists; it would wrap the sources inside `cached`.

- Per symbol: route to the first provider whose `Capabilities().Markets` covers the symbol's market.
- On `ErrUpstream` / `ErrRateLimited` / `ErrUnsupported`: try the next eligible provider.
- On `ErrNotFound`: return immediately (don't mask bad symbols).
- Quotes already carry a `source` field in the API; the UI does not display it yet (only useful with more than one source).

**Testing**

- `providertest.Run(t, p)` — shared contract suite (symbol round-trip, error sentinels, candle ordering ascending by time, no zero-price quotes). Every source runs it against fixtures.
- `mock` provider: deterministic fake data, used for frontend dev offline and handler tests.

**Adding a new source — checklist**

1. Create `internal/provider/<name>/` implementing `Provider`.
2. Map canonical ↔ source symbols; translate errors to sentinels.
3. Declare `Capabilities`.
4. Record fixtures; pass `providertest` contract suite.
5. Add one line to `registry`.
6. If it needs a key: load `<SOURCE>_API_KEY` in `config` and pass it through a new `provider.Config` field.
7. Set `PROVIDER=<name>`.

### API

| Method | Path | Notes |
|---|---|---|
| GET | `/api/stream?symbols=AAPL,005930.KS` | **SSE**. Main quote channel; see below |
| GET | `/api/quotes?symbols=AAPL,005930.KS` | One-shot snapshot (debugging, curl, fallback). Max ~25 symbols; fetched concurrently (at most 5 upstream calls at once, shared by all requests) |
| GET | `/api/history/{symbol}?range=1mo&interval=1d` | Whitelist `range`/`interval` values |
| GET | `/api/insights?symbols=AAPL,005930.KS` | Comparison metrics from 1Y daily bars; same symbol limit as quotes. See [Insights](#insights-apiinsights) |
| GET | `/api/fx` | USD/KRW rate (`{base, quote, rate, time, stale}`), cached like a quote |
| GET | `/api/search?q=samsung` | Filter to US + KRX equities/ETFs |
| GET | `/healthz` | Liveness |
| GET | `/*` | Embedded frontend (SPA fallback to `index.html`) |

Errors: JSON `{"error": "..."}` with proper status (400 bad input, 404 unknown symbol, 502 upstream failure, 504 timeout). Every endpoint except the stream has a 25s deadline, so slow batches answer with partial or stale results before the 30s write timeout. Upstream error text is logged, never sent to clients.

### SSE stream (`/api/stream`)

One connection per open tab. Single user, so a per-connection loop is enough (no pub/sub hub); the `cached` provider + singleflight dedupes upstream calls across connections.

**Lifecycle**

1. Validate `symbols` (same rules as `/api/quotes`). Bad input → normal 400 JSON, no stream.
2. Set headers: `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `Connection: keep-alive`. Clear the write deadline for this response (`http.NewResponseController(w).SetWriteDeadline(time.Time{})`) so the server's global `WriteTimeout` doesn't kill the stream.
3. Send `retry: 5000` (browser reconnect delay).
4. Send `market` + `quotes` snapshot **immediately**.
5. Loop on `select`:
   - `ctx.Done()` (client disconnected) → return.
   - quote ticker (`STREAM_INTERVAL`, 60s): if **any** requested symbol's market is open, or was open within the source's `QuoteDelay` for that region plus 5 min (Yahoo: 25 min for KR, 5 min for US; delayed quotes show the closing price late) → fetch via provider, send `quotes`. Otherwise skip.
   - market ticker (1 min): recompute open/closed; on change send `market` (+ an immediate `quotes` on close).
   - heartbeat ticker (30s): send `: ping` comment to detect dead connections.
6. `Flush()` after every event.

**Events**

```
event: quotes
data: {"asOf":1765200000,"quotes":[{...Quote, "source":"yahoo","stale":false}],"errors":{"BAD.KS":"not found"}}

event: market
data: {"US":{"open":false,"nextOpen":1765204200},"KR":{"open":true,"nextClose":1765171800}}

: ping
```

- Per-symbol errors go in `errors`, never close the stream.
- Upstream failure for the whole batch → stale cache via `cached` decorator; if no cache, send `event: error` with message and keep the stream open.

**Market hours (`internal/market`)**

- US: 09:30–16:00 `America/New_York`; KRX: 09:00–15:30 `Asia/Seoul`; weekdays only.
- Holiday list: static per-year table (US NYSE + KRX) in `internal/market/holidays.go`, plus US early closes (13:00 ET). Missing year → assume open on weekdays.
- **List only confirmed closures.** A missing holiday costs a few redundant fetches of an unchanged price; a wrongly listed one freezes prices on a real trading day. KRX 2027 lunar holidays (Seollal, Buddha's Birthday, Chuseok) are deliberately absent until KRX publishes its 2027 calendar.
- Import `time/tzdata` so timezone lookup works on Windows without a system tz database.
- Symbol → market: `Market` from canonical `Symbol` (`US` → US hours, `KS`/`KQ` → KRX hours).

### Caching

| Data | TTL |
|---|---|
| Quotes | 55s (just under the 60s stream tick, so each tick gets fresh data); shorter when `STREAM_INTERVAL` is below 60s |
| Not-found symbols (negative cache) | 10m |
| History (intraday) | 2m |
| History (daily+) | 30m |
| Search | 1h |
| Expired entries kept for stale fallback | 24h |

- **Quote doubles as 1D chart**: sources implementing the optional `provider.QuoteWithSeries` (Yahoo) return the quote and the 1D/5m series from one call; the cache stores both.
- Upstream calls are detached from the requesting client's cancellation, so one client disconnecting mid-flight doesn't fail others sharing the same singleflight call.

Implemented in the `cached` decorator, so it applies to any source:

- **singleflight** (`golang.org/x/sync/singleflight`): concurrent misses for the same key share one upstream call.
- **stale-on-error**: if upstream fails, or the request deadline passes, and an expired entry exists, serve it with `stale: true`.
- Cache keys are canonical symbols, so switching sources doesn't need a different key format.

### Config (env vars)

| Var | Default |
|---|---|
| `PORT` | `8080` |
| `ADDR` | `127.0.0.1` (local only; don't expose on LAN by default) |
| `HTTP_TIMEOUT` | `10s` (upstream calls) |
| `STREAM_INTERVAL` | `60s` |
| `PROVIDER` | `yahoo` (`yahoo` \| `mock`) |
| `FALLBACK_PROVIDER` | empty. **Deferred**: any value fails at startup |
| `<SOURCE>_API_KEY` | **Deferred**: not read yet; add with the first source that needs one (e.g. `FINNHUB_API_KEY`) |

No secrets required with the default (`yahoo`). Any future keys are backend env vars, never in the frontend. `.env` files are gitignored but the server does not load them.

## Frontend

```
frontend/src/
  api/client.ts               # fetch wrappers for /api/*
  types/stock.ts              # Quote, Candle, SearchResult
  lib/
    quoteStream.ts            # stream reducer + EventSource wiring (React-free, tested with a fake EventSource)
    watchlist.ts              # localStorage load/save, add/remove, sanitize
    portfolio.ts              # holdings + goal: load/save, currency conversion, valuation
    presets.ts                # built-in + saved watchlist snapshots
    storage.ts                # localStorage, or undefined when blocked
    symbol.ts                 # client mirror of backend ParseSymbol
    format.ts                 # price / change / percent / clock formatting
    chartTime.ts              # shift unix times to exchange-local wall clock for the chart
    candles.ts                # applyQuote: live quote → last daily/weekly bar
    stats.ts                  # stat tiles: today's open + 52w range from 1Y daily bars + quote
    colors.ts                 # up/down palettes: auto (per market) | us | kr
    time.ts                   # exchange-local time (ET / KST), countdowns
  hooks/useQuoteStream.ts     # React wrapper: debounce, tab visibility
  hooks/useWatchlist.ts       # persisted list, cross-tab sync
  hooks/usePortfolio.ts       # persisted holdings, goal, display currency; cross-tab sync
  hooks/useExchangeRate.ts    # polls /api/fx every 5 min while needed and visible
  hooks/usePresets.ts         # saved presets, cross-tab sync
  hooks/useStoredState.ts     # localStorage state + cross-tab sync, used by the three above
  hooks/useHistory.ts
  hooks/useLiveCandles.ts     # history + live quote → PriceChart props
  components/
    AssetsView.tsx            # total, goal and holdings table (HoldingForm, GoalBar, Field)
    DetailView.tsx            # watchlist beside the selected symbol's stats and chart
    GridView.tsx              # one ChartTile per watchlist symbol
    WatchlistControls.tsx     # TickerSearch + PresetMenu
    QuotePrice.tsx            # price + coloured change (list, tile, header)
    StaleDot.tsx, RemoveButton.tsx, SegmentedToggle.tsx  # small shared pieces
    Watchlist.tsx             # rows: symbol, name, price, change, % change
    TickerSearch.tsx          # search + add; accepts bare KR codes
    PresetMenu.tsx            # apply / save / delete presets
    PriceChart.tsx            # lightweight-charts candlestick + volume histogram
    RangeToggle.tsx           # 1D | 5D | 1M | 6M | 1Y | 5Y
    ViewToggle.tsx            # My assets | Detail | Grid | Compare
    ChartTile.tsx             # grid tile: quote header + compact PriceChart
    StatTiles.tsx             # open, high, low, prev close, volume, 52w range
    MarketStatus.tsx          # US / KRX open-closed badges
    StreamStatus.tsx          # live / reconnecting / paused / disconnected + last update
    SymbolHeader.tsx          # price, change, as-of (exchange time), delayed / stale badges
    ColorSetting.tsx          # up/down color convention select
```

### Range → Yahoo params

| UI | `range` | `interval` |
|---|---|---|
| 1D | `1d` | `5m` |
| 5D | `5d` | `15m` |
| 1M | `1mo` | `1d` |
| 6M | `6mo` | `1d` |
| 1Y | `1y` | `1d` |
| 5Y | `5y` | `1wk` |

### Quote stream (`useQuoteStream`)

- Opens `new EventSource('/api/stream?symbols=...')`; listens for `quotes`, `market`, `error`.
- Watchlist change → close and reopen with the new symbol list (debounced ~300ms). Simple; no subscribe/unsubscribe protocol.
- Tab hidden (`visibilitychange`) → close; visible again → reopen (server sends a snapshot immediately).
- Browser auto-reconnects on drop (`retry: 5000`); show a "reconnecting" indicator while `readyState === CONNECTING`.
- A refused connection (non-200, e.g. backend down behind the Vite proxy) makes the browser give up (`CLOSED`): the client retries itself with backoff (5s → 60s) and meanwhile fetches `/api/quotes` once for data and an error reason.
- The server's `event: error` and the connection's own `error` event share one listener; only the former carries `data`.
- History (`useHistory`) stays plain `fetch` on `/api/history` — on-demand, cached server-side. The previous series stays on screen (dimmed) while the next loads.
- Chart freshness: 1D/5D refetch history on every stream snapshot (`asOf`); daily/weekly patch the last bar with the live quote (`applyQuote`) since their history is cached 30m.

### UX details

- **Layout**: watchlist (left) · chart + stat tiles (right); stacks on mobile. Grid view (`stockdash.view`): one compact chart tile per watchlist symbol, 2 columns from `lg`, shared range; tiles fetch once scrolled into view and follow the stream only while on screen.
- **My assets** (`stockdash.portfolio`, default view): one average cost per symbol, no trade log. The stream subscribes to the holdings in this view and to the watchlist in the others, so each list keeps the full symbol cap. The total shows a skeleton until every quote and the rate have arrived or failed, then names any holding it leaves out. Cost and day change are converted at the current rate (the rate at purchase is unknown), so currency gains are excluded. The goal keeps the currency it was set in. `buyDate` is stored for a later value-over-time chart.
- **Watchlist persistence**: `localStorage`; seed with `^GSPC`, `^VIX`, `^KS11`, `^KQ11`, `AAPL`, `MSFT`, `005930.KS`, `000660.KS`. Lists saved before indices existed get the missing ones prepended once (`stockdash.indicesAdded` flag).
- **Presets** (`stockdash.presets`): named snapshots; applying one replaces the watchlist, with a confirmation if the current list matches no preset. Built-ins are read-only and their names reserved.
- **Currency formatting**: `Intl.NumberFormat` — USD with 2 decimals, KRW with 0 decimals.
- **Up/down colors**: setting toggle — US convention (green up / red down) vs Korean convention (red up / blue down). Default per market or global preference.
- **Timezones**: show market-local time (US: `America/New_York`, KR: `Asia/Seoul`); chart x-axis in market-local time.
- **Market status**: badges driven by the stream's `market` event (backend owns market-hours logic; frontend doesn't duplicate it).
- **States**: loading skeletons, per-row error, "data delayed" note for KR symbols, "stale" marker, "reconnecting" indicator, last-updated timestamp (`asOf`).

## Build & run

| Mode | How | Notes |
|---|---|---|
| Dev | `go run ./cmd/server` + `npm run dev` | Vite on :5173 proxies `/api` → :8080 (SSE works through the proxy). Same-origin from browser's view → no CORS |
| Prod / daily use | `build.ps1` (Windows) / `build.sh` → `bin/stockdash(.exe)` | Single binary; open `http://127.0.0.1:8080` |

- Vite `build.outDir: '../backend/web/dist'`, `emptyOutDir: true`.
- `backend/web/dist/.gitkeep` committed; `//go:embed all:dist` so the build compiles before the first frontend build.
- Root scripts `build.ps1` (Windows PowerShell 5.1+) and `build.sh` (POSIX sh, also Git Bash): `npm ci` if `node_modules` is missing → `npm run build` → `go build -trimpath -ldflags '-s -w'` into `bin/`. `-Test` / `--test` runs both test suites first. A failing step exits non-zero.

## Milestones

1. **Backend skeleton** — `go mod init`, server bound to `127.0.0.1`, `/healthz`, config, embed placeholder.
2. **Provider layer** — interface, canonical `Symbol`, sentinel errors, `Capabilities`, factory registry, `mock` source, `providertest` contract suite.
3. **Yahoo source** — chart + search parsing, symbol mapping, KR code resolution, fixtures, passes contract suite (offline fixtures + opt-in live run: `YAHOO_LIVE=1 go test -run Live ./internal/provider/yahoo`).
4. **Decorators + REST handlers** — `cached` (TTL + singleflight + stale-on-error + negative cache), `/api/quotes`, `/api/history`, `/api/search`, wired in `main`. (`fallback` deferred until a second real source exists; setting `FALLBACK_PROVIDER` fails at startup until then.) `golang.org/x/sync` pinned to v0.18.0: later versions require Go 1.26.
5. **Market hours + SSE** — `internal/market` with tests, `/api/stream` (snapshot, ticker, market events, heartbeat, disconnect handling). Stream tests run over real HTTP connections, including a regression test that fails if the per-response write-deadline reset is removed.
6. **Frontend scaffold** — Vite + React + TS + Tailwind, API client, types, Vite proxy, build to `backend/web/dist`. Vite 8 / React 19 / TS 7 / Tailwind 4 (`@tailwindcss/vite`), Vitest for client tests. `emptyOutDir` wipes `web/dist/.gitkeep`, so a small Vite plugin rewrites it after each build. Dev proxy target overridable with `BACKEND_URL`; Vite dev server listens on `localhost` (IPv6 `::1` on Windows), not `127.0.0.1`.
7. **Watchlist + search** — `useQuoteStream`, localStorage, add/remove. Symbols are validated client-side (mirror of `ParseSymbol`) because one bad symbol makes `/api/stream` reject the whole list; an unknown but well-formed ticker can still be added and shows a per-row "symbol not found". Search: Enter picks the highlighted result, or adds a typed canonical symbol without waiting; non-Latin queries show the "use the 6-digit code" hint. Verified in headless Chrome against the mock provider (add/remove, persistence across reload, backend restart recovery).
8. **Candlestick chart** — `lightweight-charts`, volume pane, range toggle. lightweight-charts v5 (panes: candles 4 : volume 1). It renders timestamps as UTC, so candle times are shifted by the exchange's UTC offset (`chartTime.ts`) and the axis reads exchange-local time; chart locale pinned to `en-GB` so ticks don't follow the OS locale. KRW axis uses a custom price formatter (thousands separators, no decimals). OHLCV legend follows the crosshair. Range persisted in localStorage (default 1M). Backend fix: Yahoo's trailing in-progress bar folded (see quirks).
9. **Polish** — stat tiles, market status, currency/color/timezone handling, stale/reconnecting/error states. Tiles: open, prev close, day range, volume, 52W range with position marker; open and 52W come from a separate 1Y/1d history fetch (refetched every 30 min of stream time; the live quote is folded in between). Colors setting `By market` (default: US green-up, KR red-up/blue-down) / `Green up` / `Red up`, persisted, applied to rows, header, legend and chart. Market badges show a countdown to next open/close (exchange time on hover). KR symbols carry a "delayed ~20m" badge; stale quotes get a marker on the row and a header badge. Note: the mock source's daily bars and quote day range are generated independently, so open can fall outside the day range under `PROVIDER=mock`.
10. **Packaging** — embed + SPA fallback, build script, root README, `.gitignore` (`node_modules`, `web/dist/*` except `.gitkeep`, binaries, `.env`). Embed/SPA fallback and ignore rules landed in milestones 1 and 6; this adds `build.ps1` / `build.sh`, `bin/` in `.gitignore`, `README.md` (+ `docs/screenshot.png`). Verified: PS 5.1 build with tests, failure propagation, a fresh clone building from nothing via `build.sh`, and the packaged binary serving UI, SPA fallback, assets and API. Binary ≈ 8 MB.
10a. **ETFs and indices** (after milestone 10) — ETFs (US and KR) already worked; added the four indices above end to end (symbol parsing both sides, Yahoo `INDEX` handling, mock entries, points formatting, hidden empty volume pane, "index" badge). Fixed a search bug found while testing: Enter pressed before the results for the typed text arrived used the stale list or added the text as a US ticker ("kospi" → `KOSPI`); Enter now waits for the matching results. Verified against live Yahoo in headless Chrome.

## Next: investment candidates

Goal: answer "which stocks deserve research time, and why?" with a ranked shortlist whose reasons are visible. Not buy/sell signals.

Assumptions (revisit if they change): long-term, fundamentals-led style; US first for fundamentals, then KR; personal use only (public use would raise data licensing and investment-advice regulation questions).

11. **Compare watchlist** (done) — `internal/analysis` (pure, no I/O) turns 1Y daily bars into returns, volatility, drawdown and trend metrics; `/api/insights`; sortable Compare view. See [Insights](#insights-apiinsights).
11a. **My assets** (done) — holdings, total, goal bar and USD/KRW conversion. The pair is `stock.USDKRW` (Yahoo `KRW=X`, type `CURRENCY`): it goes through the normal provider and cache layers, but `ParseSymbol` rejects it so it can't be watched or held. Next candidates: value over time against an index, allocation, export/import.
12. **Fundamentals** — separate `FundamentalsProvider` interface; `Provider` stays price-only. US: SEC EDGAR (official, no key). KR: OpenDART (official, free key). Start with P/E, P/B, ROE, revenue growth, operating margin, debt/equity. Store the filing date with every value (milestone 15 needs it). Hardest step, because accounting tags vary by company: prototype 5 US + 5 KR companies before committing.
13. **Screener** — SQLite plus a nightly job after each market closes, over a fixed universe (~100 US + ~100 KR large caps). Never scan live through Yahoo (rate limits). Filters first (e.g. ROE > 15%, debt/equity < 1, above the 200-day average), saved like presets. Save daily metric snapshots from day one; they can't be recreated honestly later.
14. **Score + explanation** — percentile rank within the same market, ideally the same sector, grouped into value, quality, growth, momentum and risk. Always show the breakdown; missing data shows as missing, never as zero. Candidate notes: thesis, risks, status (researching / rejected / bought).
15. **Validate** — compare the top-ranked group with the index after costs. Avoid look-ahead bias (use filing dates, not quarter ends) and survivorship bias (today's large caps already won).

### Insights (`/api/insights`)

Computed per request from the cached 1Y/1d history (30m TTL), so it adds no cache of its own. Percentages; `null` means not enough history.

- **Returns** (1M/3M/6M/1Y) use dividend-adjusted closes (Yahoo `adjclose`, kept in `Candle.AdjClose`, not sent to clients). If any bar lacks one, the whole series falls back to plain closes and `adjusted` is false; mixing the two would create false jumps.
- **Lookback** is calendar months: the last bar on or before the target day. Yahoo's 1Y range starts at the first session after "a year ago", so a first bar up to 7 days late is accepted.
- **Excess return** (6M/1Y) is price only on both sides, because `^GSPC` and `^KS11` exclude dividends. KOSDAQ stocks are also compared with `^KS11`, so all KR stocks share one benchmark. Indices have none. A failed benchmark leaves these `null` and is reported in `errors`.
- **Volatility** (annualized) and **max drawdown** need at least 60 daily returns; moving averages need their full 50 / 200 bars.
- The mock source makes one bar per calendar day, so its 252-bar "year" covers about 8 months and 1Y metrics are `null` under `PROVIDER=mock`.

### Fundamentals prototype: US findings (2026-12-28)

Tested SEC `companyfacts` with AAPL, MSFT, JPM, XOM, NVDA, plus GOOGL and BRK for multiple share classes. Verdict: feasible for US with the rules below. KR is not tested yet (OpenDART needs a key).

- **Endpoint**: `https://data.sec.gov/api/xbrl/companyfacts/CIK{10 digits}.json`, no key, ~0.2-0.6 MB compressed, max 10 requests/s. It accepts a generic `User-Agent`; `www.sec.gov` (home of the ticker → CIK file `company_tickers.json`) returned 403 for the same one. SEC asks for a contact email there.
- **Tags change over time**: pick the candidate tag with the newest period end, never the first that exists. On ties prefer `Revenues` over `RevenueFromContractWithCustomerExcludingAssessedTax` (BRK: 395B vs 270B, same period). JPM needs `RevenuesNetOfInterestExpense`.
- **Trailing 12 months** = last fiscal year + current year-to-date − same period a year earlier. Worked for revenue and net income at all seven. Match periods by dates with ~10 days of tolerance (52/53-week years). For duplicates of one period use the latest `filed`; milestone 15 needs the value as first filed, so keep every filing.
- **Operating margin** is missing for JPM, XOM and BRK (no `OperatingIncomeLoss`): show `null`, don't approximate.
- **Debt** is the least uniform: total tags, noncurrent + current pairs and lease-inclusive variants all occur. Only combine values with the same balance-sheet date; return `null` when a part is missing. Debt/equity is not comparable for banks.
- **Share count** is absent or years old for multi-class companies on the `dei` tag (GOOGL absent, BRK 2011). Fall back to `CommonStockSharesOutstanding` when current (GOOGL works; BRK unresolved). P/E and P/B were not computed: they also need the price.
- **A ticker can move to a new CIK**: XOM became a new holding company on 2026-07-01. The old CIK (34088) no longer lists the ticker, and its facts end at 2026-03-31. Treat facts older than ~6 months as stale, and allow several CIKs per symbol.

## Open items

- **`fallback` decorator** — deferred until a second real source exists (with only Yahoo and the mock, it could only fall back to fake prices).
- **API key loading** (`<SOURCE>_API_KEY`) — deferred until a source needs one.
- **KRX 2027 lunar holidays** — add once KRX publishes its calendar. Checked 2026-12-28: no official KRX list found. Expected weekday closures to confirm: Feb 8–9 (Seollal), May 3 (Labor Day substitute), May 13 (Buddha's Birthday), Jul 19 (Constitution Day substitute), Sep 14–16 (Chuseok).

## Out of scope (for now)

- Tick-level realtime data / WebSocket (SSE at 60s is enough)
- Desktop packaging (Wails) — possible later; provider/cache layers are unaffected
- Trade log, realized P&L, currency gains, dividends, taxes, broker sync
- News feeds
- Auth / multi-user
- Deployment

## Risks

| Risk | Mitigation |
|---|---|
| Yahoo changes/blocks unofficial endpoints | Factory layer: add new source package + flip `PROVIDER`; fixture tests catch format changes; `fallback` decorator (deferred) for partial coverage (e.g. Finnhub for US, KIS for KR) |
| Rate limiting | TTL cache, singleflight, concurrency limit; stream skips fetches when markets closed; frontend closes stream when tab hidden |
| Long-lived SSE killed by server timeouts | Per-response write-deadline reset; heartbeat every 30s |
| Holiday table goes stale | Unknown year → assume open on weekdays (extra fetches, not missing data); yearly update. **TODO: add KRX 2027 lunar holidays** |
| KR data delay | Display "delayed" indicator |
