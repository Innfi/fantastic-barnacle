import { useEffect, useState } from 'react'
import { getInsights } from '../api/client'
import type { Insight, Symbol } from '../types/stock'

interface Result {
  key: string
  insights: Record<Symbol, Insight>
  errors: Record<Symbol, string>
  /** The whole request failed. */
  error: string | null
}

const EMPTY: Result = { key: '', insights: {}, errors: {}, error: null }

/**
 * Comparison metrics for symbols. Metrics already loaded stay visible while a
 * changed list or a new refresh value loads, and when that load fails.
 */
export function useInsights(symbols: readonly Symbol[], refresh: unknown = null): Result & { loading: boolean } {
  const key = symbols.join(',')
  const [result, setResult] = useState<Result>(EMPTY)

  useEffect(() => {
    if (!key) return
    const ctl = new AbortController()
    getInsights(key.split(','), ctl.signal).then(
      (r) =>
        setResult({
          key,
          insights: Object.fromEntries(r.insights.map((i) => [i.symbol, i])),
          errors: r.errors,
          error: null,
        }),
      (err: unknown) => {
        if (ctl.signal.aborted) return
        const error = err instanceof Error ? err.message : String(err)
        setResult((prev) => ({ ...prev, key, errors: {}, error }))
      },
    )
    return () => ctl.abort()
  }, [key, refresh])

  return { ...result, loading: key !== '' && result.key !== key }
}
