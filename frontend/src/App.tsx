import { useEffect, useMemo, useState } from 'react'
import { PriceChart } from './components/PriceChart'
import { RangeToggle } from './components/RangeToggle'
import { StreamStatus } from './components/StreamStatus'
import { TickerSearch } from './components/TickerSearch'
import { Watchlist } from './components/Watchlist'
import { useHistory } from './hooks/useHistory'
import { useQuoteStream } from './hooks/useQuoteStream'
import { useWatchlist } from './hooks/useWatchlist'
import { applyQuote, isIntraday } from './lib/candles'
import { MARKET_TZ } from './lib/chartTime'
import { formatChange, formatPercent, formatPrice } from './lib/format'
import { RANGES, regionOf, type RangeLabel } from './types/stock'

const RANGE_KEY = 'stockdash.range'

function loadRange(): RangeLabel {
  try {
    const v = localStorage.getItem(RANGE_KEY)
    return RANGES.find((r) => r.label === v)?.label ?? '1M'
  } catch {
    return '1M'
  }
}

export default function App() {
  const { symbols, add, remove, full } = useWatchlist()
  const stream = useQuoteStream(symbols)
  const [picked, setPicked] = useState<string | null>(null)
  // Fall back to the first symbol when nothing is picked or it was removed.
  const selected = picked && symbols.includes(picked) ? picked : (symbols[0] ?? null)
  const quote = selected ? stream.quotes[selected] : undefined
  const banner = stream.connError ?? stream.batchError

  const [rangeLabel, setRangeLabel] = useState<RangeLabel>(loadRange)
  useEffect(() => {
    try {
      localStorage.setItem(RANGE_KEY, rangeLabel)
    } catch {
      // not persisted
    }
  }, [rangeLabel])
  const { range, interval } = RANGES.find((r) => r.label === rangeLabel)!
  const intraday = isIntraday(interval)
  // Intraday charts refetch on every stream snapshot (server-cached; 1D comes
  // from the same upstream call as the quote). Daily+ follow the live quote.
  const history = useHistory(selected, range, interval, intraday ? stream.asOf : null)
  const series = history.series
  const candles = useMemo(() => {
    if (!series) return []
    // While a new request loads, the previous series is still shown: only
    // apply a quote that belongs to it.
    const live = series.symbol === selected && series.interval === interval ? quote : undefined
    return applyQuote(series.candles, live, series.interval)
  }, [series, selected, interval, quote])

  return (
    <div className="mx-auto flex min-h-screen max-w-6xl flex-col p-4">
      <header className="mb-4 flex items-center justify-between">
        <h1 className="text-lg font-semibold">Stock Dashboard</h1>
        <StreamStatus state={stream} />
      </header>

      {banner && (
        <p role="alert" className="mb-4 rounded-md border border-amber-900 bg-amber-950/50 px-3 py-2 text-sm text-amber-300">
          {banner}
        </p>
      )}

      <div className="grid flex-1 gap-4 md:grid-cols-[22rem_1fr]">
        <aside className="flex flex-col gap-2">
          <TickerSearch
            onAdd={(sym) => {
              add(sym)
              setPicked(sym)
            }}
            has={(sym) => symbols.includes(sym)}
            full={full}
          />
          <div className="rounded-md border border-slate-800">
            <Watchlist
              symbols={symbols}
              quotes={stream.quotes}
              errors={stream.errors}
              selected={selected}
              onSelect={setPicked}
              onRemove={remove}
            />
          </div>
        </aside>

        <section className="flex flex-col rounded-md border border-slate-800 p-4">
          {selected ? (
            <>
              <div className="flex items-baseline justify-between gap-4">
                <div className="min-w-0">
                  <h2 className="font-mono text-xl font-semibold">{selected}</h2>
                  <p className="truncate text-sm text-slate-400">
                    {quote ? `${quote.name} · ${quote.exchange}` : (stream.errors[selected] ?? ' ')}
                  </p>
                </div>
                {quote && (
                  <div className="text-right tabular-nums">
                    <div className="text-2xl">{formatPrice(quote.price, quote.currency)}</div>
                    <div className={quote.change > 0 ? 'text-emerald-400' : quote.change < 0 ? 'text-rose-400' : 'text-slate-400'}>
                      {formatChange(quote.change, quote.currency)} ({formatPercent(quote.changePercent)})
                    </div>
                  </div>
                )}
              </div>
              <div className="mt-4 mb-2 flex items-center justify-between gap-2">
                <RangeToggle value={rangeLabel} onChange={setRangeLabel} />
                {series?.stale && !history.loading && (
                  <span className="text-xs text-amber-400" title="Data source unavailable; showing cached data">
                    stale
                  </span>
                )}
              </div>
              <div className="min-h-96 flex-1">
                <PriceChart
                  candles={candles}
                  currency={series?.currency ?? quote?.currency ?? ''}
                  tz={MARKET_TZ[regionOf(series?.symbol ?? selected)]}
                  intraday={series ? isIntraday(series.interval) : intraday}
                  viewKey={series ? `${series.symbol}|${series.range}|${series.interval}` : ''}
                  loading={history.loading}
                  error={history.error}
                />
              </div>
            </>
          ) : (
            <p className="text-sm text-slate-500">Add a symbol to get started.</p>
          )}
        </section>
      </div>
    </div>
  )
}
