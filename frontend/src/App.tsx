import { useState } from 'react'
import { StreamStatus } from './components/StreamStatus'
import { TickerSearch } from './components/TickerSearch'
import { Watchlist } from './components/Watchlist'
import { useQuoteStream } from './hooks/useQuoteStream'
import { useWatchlist } from './hooks/useWatchlist'
import { formatChange, formatPercent, formatPrice } from './lib/format'

export default function App() {
  const { symbols, add, remove, full } = useWatchlist()
  const stream = useQuoteStream(symbols)
  const [picked, setPicked] = useState<string | null>(null)
  // Fall back to the first symbol when nothing is picked or it was removed.
  const selected = picked && symbols.includes(picked) ? picked : (symbols[0] ?? null)
  const quote = selected ? stream.quotes[selected] : undefined
  const banner = stream.connError ?? stream.batchError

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

        <section className="rounded-md border border-slate-800 p-4">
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
              <div className="mt-4 grid h-80 place-items-center rounded border border-dashed border-slate-800 text-sm text-slate-500">
                Chart (milestone 8)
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
