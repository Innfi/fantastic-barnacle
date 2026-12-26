import { useMemo } from 'react'
import { useHistory } from '../hooks/useHistory'
import { useLiveCandles } from '../hooks/useLiveCandles'
import type { WatchlistState } from '../hooks/useWatchlist'
import { isIntraday } from '../lib/candles'
import { MARKET_TZ } from '../lib/chartTime'
import { palette, type Convention } from '../lib/colors'
import type { StreamState } from '../lib/quoteStream'
import { computeStats } from '../lib/stats'
import { displayCurrency, rangeOf, regionOf, type RangeLabel, type Symbol } from '../types/stock'
import { PriceChart } from './PriceChart'
import { RangeToggle } from './RangeToggle'
import { StatTiles } from './StatTiles'
import { SymbolHeader } from './SymbolHeader'
import { Watchlist } from './Watchlist'
import { WatchlistControls } from './WatchlistControls'

// Daily bars for the stat tiles (open, 52-week range) are refetched at most
// every 30 minutes of stream time; the live quote covers the gap.
const STATS_REFRESH_SECONDS = 1800

interface Props {
  watchlist: WatchlistState
  stream: StreamState
  convention: Convention
  rangeLabel: RangeLabel
  onRangeChange(r: RangeLabel): void
  selected: Symbol | null
  onSelect(sym: Symbol): void
}

/** Watchlist beside the selected symbol's stats and chart. */
export function DetailView({ watchlist, stream, convention, rangeLabel, onRangeChange, selected, onSelect }: Props) {
  const quote = selected ? stream.quotes[selected] : undefined
  const error = selected ? stream.errors[selected] : undefined
  const { range, interval } = rangeOf(rangeLabel)

  // Intraday charts refetch on every stream snapshot (server-cached; 1D comes
  // from the same upstream call as the quote). Daily+ follow the live quote.
  const { series, chart } = useLiveCandles(selected, quote, range, interval, isIntraday(interval) ? stream.asOf : null)

  const yearly = useHistory(selected, '1y', '1d', stream.asOf && Math.floor(stream.asOf / STATS_REFRESH_SECONDS))
  const stats = useMemo(() => {
    if (!quote) return null
    const own = yearly.series?.symbol === quote.symbol ? yearly.series.candles : []
    return computeStats(quote, own)
  }, [quote, yearly.series])

  // The previous symbol's chart stays up while the next one loads.
  const chartSymbol = series?.symbol ?? selected ?? ''
  const region = regionOf(chartSymbol)
  const colors = useMemo(() => palette(convention, region), [convention, region])

  return (
    <div className="grid flex-1 gap-4 md:grid-cols-[22rem_1fr]">
      <aside className="flex flex-col gap-2">
        <WatchlistControls watchlist={watchlist} onAdded={onSelect} />
        <div className="rounded-md border border-slate-800">
          <Watchlist
            symbols={watchlist.symbols}
            quotes={stream.quotes}
            errors={stream.errors}
            selected={selected}
            onSelect={onSelect}
            onRemove={watchlist.remove}
            convention={convention}
          />
        </div>
      </aside>

      <section className="flex min-w-0 flex-col gap-4 rounded-md border border-slate-800 p-4">
        {selected ? (
          <>
            <SymbolHeader symbol={selected} quote={quote} error={error} convention={convention} />
            <StatTiles
              stats={error ? null : stats}
              currency={displayCurrency(selected, quote?.currency ?? '')}
              price={quote?.price ?? null}
            />
            <div className="flex items-center justify-between gap-2">
              <RangeToggle value={rangeLabel} onChange={onRangeChange} />
              {series?.stale && !chart.loading && (
                <span className="text-xs text-amber-400" title="Data source unavailable; showing cached data">
                  stale chart data
                </span>
              )}
            </div>
            <div className="min-h-96 flex-1">
              <PriceChart
                {...chart}
                currency={displayCurrency(chartSymbol, series?.currency ?? quote?.currency ?? '')}
                tz={MARKET_TZ[region]}
                colors={colors}
              />
            </div>
          </>
        ) : (
          <p className="text-sm text-slate-500">Add a symbol to get started.</p>
        )}
      </section>
    </div>
  )
}
