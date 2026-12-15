import { useEffect, useState } from 'react'
import { getHistory } from '../api/client'
import type { Interval, Range, Series, Symbol } from '../types/stock'

interface Result {
  key: string
  series?: Series
  error?: string
}

export interface HistoryState {
  /** Series for the request, or the previous one while it loads (null at first). */
  series: Series | null
  /** True until data or an error arrives for the current request. */
  loading: boolean
  error: string | null
}

/**
 * Candles for symbol at range/interval. Changing refresh refetches without
 * clearing the chart (used to follow live intraday data); a failed refresh
 * keeps the data already shown.
 */
export function useHistory(
  symbol: Symbol | null,
  range: Range,
  interval: Interval,
  refresh: unknown = null,
): HistoryState {
  const key = symbol ? `${symbol}|${range}|${interval}` : null
  const [result, setResult] = useState<Result | null>(null)

  useEffect(() => {
    if (!symbol || !key) return
    const ctl = new AbortController()
    getHistory(symbol, range, interval, ctl.signal).then(
      (series) => setResult({ key, series }),
      (err: unknown) => {
        if (ctl.signal.aborted) return
        const error = err instanceof Error ? err.message : String(err)
        setResult((prev) => (prev?.key === key && prev.series ? prev : { key, error }))
      },
    )
    return () => ctl.abort()
  }, [key, symbol, range, interval, refresh])

  if (!key) return { series: null, loading: false, error: null }
  const current = result?.key === key ? result : null
  return {
    series: current ? (current.series ?? null) : (result?.series ?? null),
    loading: current === null,
    error: current?.error ?? null,
  }
}
