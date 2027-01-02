# Stock Dashboard

Personal dashboard for **US** (NYSE/NASDAQ) and **Korean** (KOSPI/KOSDAQ) stocks and ETFs, plus the S&P 500, VIX, KOSPI and KOSDAQ indices: your holdings as one total in won or dollars, a live watchlist, candlestick charts and key stats. It runs as one local binary, needs no API key, and stores nothing on a server.

![Dashboard](docs/screenshot.png)
<sub>Screenshot uses the built-in mock data source.</sub>

## Features

- **My assets** (start page): enter shares and average cost (optionally the buy date) for up to 25 US and Korean holdings to see their total value, day change and gain in KRW or USD, and progress towards a goal. Saved only in this browser, so clearing its site data deletes them. Gains are price gains converted at the current USD/KRW rate: currency effects, dividends, fees and taxes are not included.
- **Watchlist**: add by ticker (`AAPL`), English name (`apple`) or 6-digit Korean code (`005930`, which resolves to `.KS`/`.KQ`). Saved in the browser. See [Symbols](#symbols).
- **Presets**: switch the whole watchlist to a built-in list (Indices, US tech, Korea) or one you saved with Presets → Save current as…. A preset is a snapshot: later watchlist edits don't change it until you save again under the same name. Saved in the browser.
- **Live quotes**: pushed over Server-Sent Events every 60s while a market you watch is open, and shortly after it closes (25 minutes for Korea, 5 for the US) to catch delayed closing prices. No polling when markets are otherwise closed or the tab is hidden.
- **Charts**: candlesticks plus volume for 1D / 5D / 1M / 6M / 1Y / 5Y, with the axis in exchange time (ET / KST).
- **Grid view**: every watchlist symbol as its own chart, two per row, sharing one range. Switch views in the header; click a chart's title to open it in Detail. Charts load when scrolled into view.
- **Compare view**: sortable table of the watchlist with 1M–1Y returns (dividends included), 6M/1Y return versus the S&P 500 or KOSPI, distance from the 52-week high and the 50/200-day averages, volatility and max drawdown. Click a column title to sort, hover it for the definition. For research, not investment advice.
- **Stats**: open, previous close, day range, volume, 52-week range.
- **Market status**: US and KRX open/closed badges with countdowns; holidays and early closes included.
- **Colours**: by market (US green-up, KR red-up/blue-down), or one convention for everything.

## Symbols

| Kind | Examples | Notes |
|---|---|---|
| US stocks and ETFs | `AAPL`, `SPY`, `QQQ` | |
| Korean stocks and ETFs | `005930.KS` (KOSPI), `247540.KQ` (KOSDAQ), `069500.KS` (KODEX 200) | Type the 6-digit code; search adds the right suffix |
| Indices | `^GSPC` (S&P 500), `^VIX`, `^KS11` (KOSPI), `^KQ11` (KOSDAQ) | Search `s&p 500`, `vix`, `kospi`, `kosdaq`, or type the symbol |

Indices are shown in points (no currency sign). Only these four are supported, because each needs known trading hours; others such as `^N225` are rejected. VIX has no volume, so its volume pane is hidden. VIX is calculated from about 03:15 ET, but the app updates it only during regular US hours (09:30–16:00 ET).

## Requirements

| Tool | Version | Needed for |
|---|---|---|
| Go | 1.25+ | building the server |
| Node.js | 20.19+ or 22.12+ | building the frontend |

The built binary needs neither.

## Build and run

```powershell
# Windows (PowerShell 5.1 or 7)
.\build.ps1            # add -Test to run all tests first
.\bin\stockdash.exe
```

```sh
# macOS / Linux / Git Bash
./build.sh             # add --test to run all tests first
./bin/stockdash
```

Then open <http://127.0.0.1:8080>.

The build installs frontend dependencies on first run, builds the frontend into `backend/web/dist`, and compiles the Go server with it embedded. The result is a single file of about 8 MB that you can copy anywhere.

## Configuration

Settings are read from environment variables:

| Variable | Default | |
|---|---|---|
| `PORT` | `8080` | |
| `ADDR` | `127.0.0.1` | Local only. There is no authentication, so think twice before using `0.0.0.0`. |
| `PROVIDER` | `yahoo` | `yahoo` or `mock` (offline fake data) |
| `HTTP_TIMEOUT` | `10s` | per upstream request |
| `STREAM_INTERVAL` | `60s` | quote push interval, minimum `5s`. Below `60s`, quotes are also cached for less time, so Yahoo is called more often |

```powershell
$env:PORT = '9000'; .\bin\stockdash.exe
```

```sh
PORT=9000 ./bin/stockdash
```

## Development

Run the backend and the Vite dev server in two terminals:

```sh
cd backend && go run ./cmd/server          # API on :8080; PROVIDER=mock to work offline
cd frontend && npm install && npm run dev  # UI on http://localhost:5173 with hot reload
```

Vite proxies `/api` to the backend, so the browser sees one origin and the live stream works the same as in production. Set `BACKEND_URL` to point the proxy somewhere other than `http://127.0.0.1:8080`.

| | Backend (`backend/`) | Frontend (`frontend/`) |
|---|---|---|
| Tests | `go test ./...` | `npm test` |
| Lint | `go vet ./...` | `npm run lint` |
| Live Yahoo check | `YAHOO_LIVE=1 go test -run Live ./internal/provider/yahoo` | |

## Data notes

- Prices come from Yahoo Finance's **unofficial** endpoints. They can change or rate-limit without notice. Responses are cached (quotes 55s, daily history 30m), and when Yahoo fails you get the last cached data with a "stale" marker instead of an error.
- **Korean quotes can be about 20 minutes delayed**; KR symbols carry a "delayed" badge.
- Korean company names are not searchable; use the 6-digit code.
- Market holidays come from a per-year table in `backend/internal/market/holidays.go`, so update it yearly. KRX 2027 lunar holidays (Seollal, Buddha's Birthday, Chuseok) are not listed until KRX publishes its calendar. On those days the app assumes KRX is open, which costs only a few redundant fetches.

## Troubleshooting

| Symptom | Cause / fix |
|---|---|
| `bind: Only one usage of each socket address…` / `address already in use` | Another process (or a second copy) is using the port. Stop it or set `PORT`. |
| Page says *frontend not built* | The server was built without the frontend (e.g. plain `go build`). Use `build.ps1` / `build.sh`. |
| "Live updates disconnected; retrying in …" | The backend is unreachable. The page retries with backoff (5s up to 60s) and reconnects by itself. |
| "data source rate limit" | Yahoo is throttling. Cached data keeps showing; it clears on its own. |
| Dev server not reachable at `127.0.0.1:5173` | On Windows Vite listens on `localhost` (IPv6). Use `http://localhost:5173`. |
| PowerShell refuses to run `build.ps1` | Execution policy. Run `powershell -ExecutionPolicy Bypass -File .\build.ps1`. |

## Project layout

```
backend/                Go server (stdlib net/http)
  cmd/server/           entry point: config, wiring, graceful shutdown
  internal/stock/       domain types: symbols, quotes, candles
  internal/provider/    data source interface; yahoo/, mock/, cached/ (TTL + singleflight + stale-on-error)
  internal/api/         REST handlers and the /api/stream SSE endpoint
  internal/analysis/    comparison metrics from daily candles (pure functions)
  internal/market/      US / KRX trading hours and holidays
  web/                  embeds the built frontend (web/dist) with SPA fallback
frontend/               React + TypeScript + Vite + Tailwind
  src/lib/              React-free logic (stream client, watchlist, formatting, chart time), unit-tested
  src/hooks/            React wrappers (useQuoteStream, useWatchlist, useHistory, ...)
  src/components/       UI
build.ps1, build.sh     one-step build
PLAN.md                 design notes and decisions
```

Design details (provider layer, caching, SSE lifecycle, Yahoo response quirks) are in [PLAN.md](PLAN.md).
