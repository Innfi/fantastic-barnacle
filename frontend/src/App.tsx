import { useEffect, useState } from 'react'
import { getQuotes, healthz } from './api/client'
import type { QuotesResponse } from './types/stock'

// Milestone 6 placeholder: proves the dev proxy, API client and build wiring.
// Replaced by the watchlist / chart layout in later milestones.
const SEED = ['AAPL', 'MSFT', '005930.KS', '000660.KS']

type Load<T> = { state: 'loading' } | { state: 'ok'; data: T } | { state: 'error'; message: string }

export default function App() {
  const [health, setHealth] = useState<Load<boolean>>({ state: 'loading' })
  const [quotes, setQuotes] = useState<Load<QuotesResponse>>({ state: 'loading' })

  useEffect(() => {
    const ctl = new AbortController()
    const fail = (set: (l: { state: 'error'; message: string }) => void) => (err: unknown) => {
      if (!ctl.signal.aborted) set({ state: 'error', message: err instanceof Error ? err.message : String(err) })
    }
    healthz(ctl.signal).then((data) => setHealth({ state: 'ok', data }), fail(setHealth))
    getQuotes(SEED, ctl.signal).then((data) => setQuotes({ state: 'ok', data }), fail(setQuotes))
    return () => ctl.abort()
  }, [])

  return (
    <main className="mx-auto max-w-3xl p-6">
      <header className="mb-6 flex items-center justify-between">
        <h1 className="text-xl font-semibold">Stock Dashboard</h1>
        <span className="text-sm text-slate-400">
          backend:{' '}
          {health.state === 'loading' ? '…' : health.state === 'ok' && health.data ? (
            <span className="text-emerald-400">ok</span>
          ) : (
            <span className="text-rose-400">down</span>
          )}
        </span>
      </header>

      {quotes.state === 'loading' && <p className="text-slate-400">Loading quotes…</p>}
      {quotes.state === 'error' && <p className="text-rose-400">{quotes.message}</p>}
      {quotes.state === 'ok' && (
        <table className="w-full text-sm">
          <thead className="text-left text-slate-400">
            <tr>
              <th className="py-1">Symbol</th>
              <th>Name</th>
              <th className="text-right">Price</th>
              <th className="text-right">Change %</th>
            </tr>
          </thead>
          <tbody>
            {quotes.data.quotes.map((q) => (
              <tr key={q.symbol} className="border-t border-slate-800">
                <td className="py-1 font-mono">{q.symbol}</td>
                <td className="truncate">{q.name}</td>
                <td className="text-right tabular-nums">
                  {q.price.toLocaleString(undefined, { maximumFractionDigits: q.currency === 'KRW' ? 0 : 2 })}{' '}
                  {q.currency}
                </td>
                <td className={`text-right tabular-nums ${q.changePercent >= 0 ? 'text-emerald-400' : 'text-rose-400'}`}>
                  {q.changePercent.toFixed(2)}%
                </td>
              </tr>
            ))}
            {Object.entries(quotes.data.errors).map(([sym, msg]) => (
              <tr key={sym} className="border-t border-slate-800 text-rose-400">
                <td className="py-1 font-mono">{sym}</td>
                <td colSpan={3}>{msg}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </main>
  )
}
