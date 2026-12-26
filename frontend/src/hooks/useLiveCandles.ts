import { useMemo } from 'react'
import { applyQuote, isIntraday } from '../lib/candles'
import type { Interval, Quote, Range, Symbol } from '../types/stock'
import { useHistory } from './useHistory'

/**
 * History for symbol with the live quote folded into the last bar. `chart`
 * holds the PriceChart props that follow from it. While a new request loads,
 * series (and so chart) still describe the previous one.
 */
export function useLiveCandles(
  symbol: Symbol | null,
  quote: Quote | undefined,
  range: Range,
  interval: Interval,
  refresh: unknown = null,
) {
  const { series, loading, error } = useHistory(symbol, range, interval, refresh)
  const candles = useMemo(() => {
    if (!series) return []
    // Only apply a quote that belongs to the series shown.
    const live = series.symbol === symbol && series.interval === interval ? quote : undefined
    return applyQuote(series.candles, live, series.interval)
  }, [series, symbol, interval, quote])

  return {
    series,
    chart: {
      candles,
      loading,
      error,
      intraday: isIntraday(series?.interval ?? interval),
      viewKey: series ? `${series.symbol}|${series.range}|${series.interval}` : '',
    },
  }
}
