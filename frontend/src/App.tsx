import { useMemo, useState } from 'react'
import { ChartTile } from './components/ChartTile'
import { ColorSetting } from './components/ColorSetting'
import { MarketStatus } from './components/MarketStatus'
import { PresetMenu } from './components/PresetMenu'
import { PriceChart } from './components/PriceChart'
import { RangeToggle } from './components/RangeToggle'
import { StatTiles } from './components/StatTiles'
import { StreamStatus } from './components/StreamStatus'
import { SymbolHeader } from './components/SymbolHeader'
import { TickerSearch } from './components/TickerSearch'
import { ViewToggle, type View } from './components/ViewToggle'
import { Watchlist } from './components/Watchlist'
import { useHistory } from './hooks/useHistory'
import { usePersistentState } from './hooks/usePersistentState'
import { useQuoteStream } from './hooks/useQuoteStream'
import { useWatchlist } from './hooks/useWatchlist'
import { applyQuote, isIntraday } from './lib/candles'
import { MARKET_TZ } from './lib/chartTime'
import { isConvention, palette } from './lib/colors'
import { computeStats } from './lib/stats'
import { displayCurrency, RANGES, regionOf, type RangeLabel } from './types/stock'

const isRangeLabel = (v: unknown): v is RangeLabel => RANGES.some((r) => r.label === v)
const isView = (v: unknown): v is View => v === 'detail' || v === 'grid'

// Daily bars for the stat tiles (open, 52-week range) are refetched at most
// every 30 minutes of stream time; the live quote covers the gap.
const STATS_REFRESH_SECONDS = 1800

export default function App() {
  const { symbols, add, remove, replace, full } = useWatchlist()
  const stream = useQuoteStream(symbols)
  const [picked, setPicked] = useState<string | null>(null)
  // Fall back to the first symbol when nothing is picked or it was removed.
  const selected = picked && symbols.includes(picked) ? picked : (symbols[0] ?? null)
  const quote = selected ? stream.quotes[selected] : undefined
  const banner = stream.connError ?? stream.batchError

  const [convention, setConvention] = usePersistentState('stockdash.colors', 'auto', isConvention)
  const [rangeLabel, setRangeLabel] = usePersistentState<RangeLabel>('stockdash.range', '1M', isRangeLabel)
  const { range, interval } = RANGES.find((r) => r.label === rangeLabel)!
  const intraday = isIntraday(interval)
  const [view, setView] = usePersistentState<View>('stockdash.view', 'detail', isView)
  const grid = view === 'grid'

  // Intraday charts refetch on every stream snapshot (server-cached; 1D comes
  // from the same upstream call as the quote). Daily+ follow the live quote.
  const history = useHistory(grid ? null : selected, range, interval, intraday ? stream.asOf : null)
  const series = history.series
  const candles = useMemo(() => {
    if (!series) return []
    // While a new request loads, the previous series is still shown: only
    // apply a quote that belongs to it.
    const live = series.symbol === selected && series.interval === interval ? quote : undefined
    return applyQuote(series.candles, live, series.interval)
  }, [series, selected, interval, quote])

  const yearly = useHistory(grid ? null : selected, '1y', '1d', stream.asOf && Math.floor(stream.asOf / STATS_REFRESH_SECONDS))
  const stats = useMemo(() => {
    if (!quote) return null
    const own = yearly.series?.symbol === quote.symbol ? yearly.series.candles : []
    return computeStats(quote, own)
  }, [quote, yearly.series])

  const chartSymbol = series?.symbol ?? selected
  const chartColors = useMemo(
    () => palette(convention, regionOf(chartSymbol ?? '')),
    [convention, chartSymbol],
  )

  return (
    <div className={`mx-auto flex min-h-screen flex-col p-4 ${grid ? 'max-w-[96rem]' : 'max-w-6xl'}`}>
      <header className="mb-4 flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <h1 className="text-lg font-semibold">Stock Dashboard</h1>
          <MarketStatus market={stream.market} />
        </div>
        <div className="flex items-center gap-4">
          <ViewToggle value={view} onChange={setView} />
          <ColorSetting value={convention} onChange={setConvention} />
          <StreamStatus state={stream} />
        </div>
      </header>

      {banner && (
        <p role="alert" className="mb-4 rounded-md border border-amber-900 bg-amber-950/50 px-3 py-2 text-sm text-amber-300">
          {banner}
        </p>
      )}

      {grid ? (
        <div className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex w-full gap-2 sm:w-96">
              <div className="min-w-0 flex-1">
                <TickerSearch onAdd={add} has={(sym) => symbols.includes(sym)} full={full} />
              </div>
              <PresetMenu symbols={symbols} onApply={replace} />
            </div>
            <RangeToggle value={rangeLabel} onChange={setRangeLabel} />
          </div>
          {symbols.length === 0 ? (
            <p className="py-6 text-center text-sm text-slate-500">Watchlist is empty. Search to add symbols.</p>
          ) : (
            <div className="grid gap-4 lg:grid-cols-2">
              {symbols.map((sym) => (
                <ChartTile
                  key={sym}
                  symbol={sym}
                  quote={stream.quotes[sym]}
                  error={stream.errors[sym]}
                  range={range}
                  interval={interval}
                  asOf={stream.asOf}
                  convention={convention}
                  onOpen={(s) => {
                    setPicked(s)
                    setView('detail')
                  }}
                  onRemove={remove}
                />
              ))}
            </div>
          )}
        </div>
      ) : (
        <div className="grid flex-1 gap-4 md:grid-cols-[22rem_1fr]">
          <aside className="flex flex-col gap-2">
            <div className="flex gap-2">
              <div className="min-w-0 flex-1">
                <TickerSearch
                  onAdd={(sym) => {
                    add(sym)
                    setPicked(sym)
                  }}
                  has={(sym) => symbols.includes(sym)}
                  full={full}
                />
              </div>
              <PresetMenu symbols={symbols} onApply={replace} />
            </div>
            <div className="rounded-md border border-slate-800">
              <Watchlist
                symbols={symbols}
                quotes={stream.quotes}
                errors={stream.errors}
                selected={selected}
                onSelect={setPicked}
                onRemove={remove}
                convention={convention}
              />
            </div>
          </aside>

          <section className="flex min-w-0 flex-col gap-4 rounded-md border border-slate-800 p-4">
            {selected ? (
              <>
                <SymbolHeader symbol={selected} quote={quote} error={stream.errors[selected]} convention={convention} />
                <StatTiles
                  stats={stream.errors[selected] ? null : stats}
                  currency={displayCurrency(selected, quote?.currency ?? '')}
                  price={quote?.price ?? null}
                />
                <div className="flex items-center justify-between gap-2">
                  <RangeToggle value={rangeLabel} onChange={setRangeLabel} />
                  {series?.stale && !history.loading && (
                    <span className="text-xs text-amber-400" title="Data source unavailable; showing cached data">
                      stale chart data
                    </span>
                  )}
                </div>
                <div className="min-h-96 flex-1">
                  <PriceChart
                    candles={candles}
                    currency={displayCurrency(chartSymbol ?? '', series?.currency ?? quote?.currency ?? '')}
                    tz={MARKET_TZ[regionOf(chartSymbol ?? '')]}
                    intraday={series ? isIntraday(series.interval) : intraday}
                    viewKey={series ? `${series.symbol}|${series.range}|${series.interval}` : ''}
                    loading={history.loading}
                    error={history.error}
                    colors={chartColors}
                  />
                </div>
              </>
            ) : (
              <p className="text-sm text-slate-500">Add a symbol to get started.</p>
            )}
          </section>
        </div>
      )}
    </div>
  )
}
