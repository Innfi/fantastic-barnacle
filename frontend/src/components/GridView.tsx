import type { WatchlistState } from '../hooks/useWatchlist'
import type { Convention } from '../lib/colors'
import type { StreamState } from '../lib/quoteStream'
import { rangeOf, type RangeLabel, type Symbol } from '../types/stock'
import { ChartTile } from './ChartTile'
import { RangeToggle } from './RangeToggle'
import { WatchlistControls } from './WatchlistControls'

interface Props {
  watchlist: WatchlistState
  stream: StreamState
  convention: Convention
  rangeLabel: RangeLabel
  onRangeChange(r: RangeLabel): void
  onOpen(sym: Symbol): void
}

/** Every watchlist symbol as its own chart, sharing one range. */
export function GridView({ watchlist, stream, convention, rangeLabel, onRangeChange, onOpen }: Props) {
  const { symbols, remove } = watchlist
  const { range, interval } = rangeOf(rangeLabel)
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="w-full sm:w-96">
          <WatchlistControls watchlist={watchlist} />
        </div>
        <RangeToggle value={rangeLabel} onChange={onRangeChange} />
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
              onOpen={onOpen}
              onRemove={remove}
            />
          ))}
        </div>
      )}
    </div>
  )
}
