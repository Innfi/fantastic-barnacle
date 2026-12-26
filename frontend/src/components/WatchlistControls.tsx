import type { WatchlistState } from '../hooks/useWatchlist'
import type { Symbol } from '../types/stock'
import { PresetMenu } from './PresetMenu'
import { TickerSearch } from './TickerSearch'

interface Props {
  watchlist: WatchlistState
  /** Called after a symbol was added through search. */
  onAdded?(sym: Symbol): void
}

/** Symbol search and preset menu. */
export function WatchlistControls({ watchlist, onAdded }: Props) {
  const { symbols, add, replace, full } = watchlist
  return (
    <div className="flex gap-2">
      <div className="min-w-0 flex-1">
        <TickerSearch
          onAdd={(sym) => {
            add(sym)
            onAdded?.(sym)
          }}
          has={(sym) => symbols.includes(sym)}
          full={full}
        />
      </div>
      <PresetMenu symbols={symbols} onApply={replace} />
    </div>
  )
}
