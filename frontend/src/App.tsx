import { useState } from 'react'
import { ColorSetting } from './components/ColorSetting'
import { DetailView } from './components/DetailView'
import { GridView } from './components/GridView'
import { MarketStatus } from './components/MarketStatus'
import { StreamStatus } from './components/StreamStatus'
import { ViewToggle, type View } from './components/ViewToggle'
import { usePersistentState } from './hooks/usePersistentState'
import { useQuoteStream } from './hooks/useQuoteStream'
import { useWatchlist } from './hooks/useWatchlist'
import { isConvention } from './lib/colors'
import { RANGES, type RangeLabel, type Symbol } from './types/stock'

const isRangeLabel = (v: unknown): v is RangeLabel => RANGES.some((r) => r.label === v)
const isView = (v: unknown): v is View => v === 'detail' || v === 'grid'

export default function App() {
  const watchlist = useWatchlist()
  const { symbols } = watchlist
  const stream = useQuoteStream(symbols)
  const banner = stream.connError ?? stream.batchError

  const [picked, setPicked] = useState<Symbol | null>(null)
  // Fall back to the first symbol when nothing is picked or it was removed.
  const selected = picked && symbols.includes(picked) ? picked : (symbols[0] ?? null)

  const [convention, setConvention] = usePersistentState('stockdash.colors', 'auto', isConvention)
  const [rangeLabel, setRangeLabel] = usePersistentState<RangeLabel>('stockdash.range', '1M', isRangeLabel)
  const [view, setView] = usePersistentState<View>('stockdash.view', 'detail', isView)
  const shared = { watchlist, stream, convention, rangeLabel, onRangeChange: setRangeLabel }

  return (
    <div className={`mx-auto flex min-h-screen flex-col p-4 ${view === 'grid' ? 'max-w-[96rem]' : 'max-w-6xl'}`}>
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

      {view === 'grid' ? (
        <GridView
          {...shared}
          onOpen={(sym) => {
            setPicked(sym)
            setView('detail')
          }}
        />
      ) : (
        <DetailView {...shared} selected={selected} onSelect={setPicked} />
      )}
    </div>
  )
}
