import { useMemo, useRef, useState } from 'react'
import { useHistory } from '../hooks/useHistory'
import { useInView } from '../hooks/useInView'
import { applyQuote, isIntraday } from '../lib/candles'
import { MARKET_TZ } from '../lib/chartTime'
import { palette, toneClass, type Convention } from '../lib/colors'
import { formatChange, formatPercent, formatPrice } from '../lib/format'
import { displayCurrency, isIndex, regionOf, type Interval, type Quote, type Range, type Symbol } from '../types/stock'
import { PriceChart } from './PriceChart'
import { StaleDot } from './StaleDot'

interface Props {
  symbol: Symbol
  quote: Quote | undefined
  error: string | undefined
  range: Range
  interval: Interval
  /** Stream snapshot time: intraday tiles on screen refetch when it changes. */
  asOf: number | null
  convention: Convention
  onOpen(sym: Symbol): void
  onRemove(sym: Symbol): void
}

/** One watchlist symbol as a compact chart. Fetches only once scrolled into view. */
export function ChartTile({ symbol, quote, error, range, interval, asOf, convention, onOpen, onRemove }: Props) {
  const ref = useRef<HTMLElement>(null)
  const inView = useInView(ref)

  // Latch: once seen, keep the chart; while off screen, stop following the stream.
  const [seen, setSeen] = useState(inView)
  if (inView && !seen) setSeen(true)
  const live = isIntraday(interval) ? asOf : null
  const [held, setHeld] = useState(live)
  if (inView && held !== live) setHeld(live)

  const history = useHistory(seen ? symbol : null, range, interval, inView ? live : held)
  const series = history.series
  const candles = useMemo(() => {
    if (!series) return []
    const ok = series.symbol === symbol && series.interval === interval
    return applyQuote(series.candles, ok ? quote : undefined, series.interval)
  }, [series, symbol, interval, quote])

  const region = regionOf(symbol)
  const colors = useMemo(() => palette(convention, region), [convention, region])
  const cur = displayCurrency(symbol, quote?.currency ?? series?.currency ?? '')
  const tone = quote ? toneClass(colors, quote.change) : 'text-slate-400'

  return (
    <article ref={ref} className="group flex min-w-0 flex-col rounded-md border border-slate-800">
      <header className="flex items-start gap-2 border-b border-slate-800">
        <button
          type="button"
          onClick={() => onOpen(symbol)}
          title={`Open ${symbol}`}
          className="flex min-w-0 flex-1 items-baseline gap-3 px-3 py-2 text-left hover:bg-slate-900 focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500 focus-visible:ring-inset"
        >
          <span className="min-w-0 flex-1">
            <span className="flex items-center gap-1.5 font-mono text-sm font-medium">
              {symbol}
              {isIndex(symbol) && (
                <span className="rounded bg-slate-800 px-1 font-sans text-[10px] font-normal text-slate-400">index</span>
              )}
              {quote?.stale && <StaleDot />}
            </span>
            <span className="block truncate text-xs text-slate-400">
              {error ? <span className="text-rose-400">{error}</span> : (quote?.name ?? ' ')}
            </span>
          </span>
          {quote && (
            <span className="text-right tabular-nums">
              <span className="block text-base">{formatPrice(quote.price, cur)}</span>
              <span className={`block text-xs ${tone}`}>
                {formatChange(quote.change, cur)} ({formatPercent(quote.changePercent)})
              </span>
            </span>
          )}
        </button>
        <button
          type="button"
          onClick={() => onRemove(symbol)}
          aria-label={`Remove ${symbol}`}
          title={`Remove ${symbol}`}
          className="mt-1 mr-1 rounded px-2 py-1 text-slate-500 opacity-0 group-hover:opacity-100 hover:text-rose-400 focus:opacity-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500"
        >
          ×
        </button>
      </header>
      <div className="h-80 p-2">
        <PriceChart
          compact
          candles={candles}
          currency={cur}
          tz={MARKET_TZ[region]}
          intraday={series ? isIntraday(series.interval) : isIntraday(interval)}
          viewKey={series ? `${series.symbol}|${series.range}|${series.interval}` : ''}
          loading={!seen || history.loading}
          error={history.error}
          colors={colors}
        />
      </div>
    </article>
  )
}
