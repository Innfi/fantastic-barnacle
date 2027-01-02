import { useState } from 'react'
import { AssetsView } from './components/AssetsView'
import { ColorSetting } from './components/ColorSetting'
import { CompareView } from './components/CompareView'
import { DetailView } from './components/DetailView'
import { GridView } from './components/GridView'
import { MarketStatus } from './components/MarketStatus'
import { StreamStatus } from './components/StreamStatus'
import { ViewToggle, type View } from './components/ViewToggle'
import { usePersistentState } from './hooks/usePersistentState'
import { usePortfolio } from './hooks/usePortfolio'
import { useQuoteStream } from './hooks/useQuoteStream'
import { useWatchlist } from './hooks/useWatchlist'
import { isConvention } from './lib/colors'
import { RANGES, type RangeLabel, type Symbol } from './types/stock'

const isRangeLabel = (v: unknown): v is RangeLabel => RANGES.some((r) => r.label === v)
const isView = (v: unknown): v is View => v === 'assets' || v === 'detail' || v === 'grid' || v === 'compare'

export default function App() {
  const watchlist = useWatchlist()
  const { symbols } = watchlist
  const assets = usePortfolio()
  const { holdings } = assets.portfolio
  const [view, setView] = usePersistentState<View>('stockdash.view', 'assets', isView)
  // One subscription at a time keeps each list within the server's symbol cap.
  // Without holdings the watchlist stays subscribed, for the market badges.
  const stream = useQuoteStream(view === 'assets' && holdings.length > 0 ? holdings.map((h) => h.symbol) : symbols)
  const banner = stream.connError ?? stream.batchError

  const [picked, setPicked] = useState<Symbol | null>(null)
  // Fall back to the first symbol when nothing is picked or it was removed.
  const selected = picked && symbols.includes(picked) ? picked : (symbols[0] ?? null)

  const [convention, setConvention] = usePersistentState('stockdash.colors', 'auto', isConvention)
  const [rangeLabel, setRangeLabel] = usePersistentState<RangeLabel>('stockdash.range', '1M', isRangeLabel)
  const openDetail = (sym: Symbol) => {
    setPicked(sym)
    setView('detail')
  }
  const shared = { watchlist, stream, convention, rangeLabel, onRangeChange: setRangeLabel }

  return (
    <div className={`mx-auto flex min-h-screen flex-col p-4 ${view === 'detail' || view === 'assets' ? 'max-w-6xl' : 'max-w-[96rem]'}`}>
      <header className="mb-4 flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <h1 className="text-lg font-semibold">Stock Dashboard</h1>
          <MarketStatus market={stream.market} />
        </div>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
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

      {view === 'assets' ? (
        <AssetsView state={assets} stream={stream} convention={convention} />
      ) : view === 'grid' ? (
        <GridView {...shared} onOpen={openDetail} />
      ) : view === 'compare' ? (
        <CompareView watchlist={watchlist} stream={stream} convention={convention} onOpen={openDetail} />
      ) : (
        <DetailView {...shared} selected={selected} onSelect={setPicked} />
      )}
    </div>
  )
}
