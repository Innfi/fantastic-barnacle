import type { Candle, Interval, Quote } from '../types/stock'

const INTERVAL_SECONDS: Record<Interval, number> = {
  '5m': 300,
  '15m': 900,
  '1d': 86_400,
  '1wk': 7 * 86_400,
}

// For daily and weekly bars. Same DST slack as the backend's candle folding (a week can be 167h).
const PERIOD_SLACK = 2 * 3600

export function isIntraday(iv: Interval): boolean {
  return INTERVAL_SECONDS[iv] < 86_400
}

/** Whether the instant falls inside the bar starting at barTime. */
export function inBar(unixSeconds: number, barTime: number, iv: Interval): boolean {
  return unixSeconds >= barTime && unixSeconds < barTime + INTERVAL_SECONDS[iv] - PERIOD_SLACK
}

/**
 * Updates the last daily/weekly bar with a live quote so the chart moves with
 * the watchlist between history refreshes (daily history is cached for 30m).
 * Intraday series are refetched instead. Returns the input when the quote
 * doesn't belong to the last bar's period.
 */
export function applyQuote(candles: Candle[], quote: Quote | undefined, iv: Interval): Candle[] {
  const last = candles.at(-1)
  if (!last || !quote || isIntraday(iv) || quote.price <= 0) return candles
  if (!inBar(quote.marketTime, last.time, iv)) return candles

  const next: Candle = {
    ...last,
    close: quote.price,
    high: Math.max(last.high, quote.price, quote.dayHigh || 0),
    low: Math.min(last.low, quote.price, quote.dayLow > 0 ? quote.dayLow : Infinity),
    // A daily bar's volume is the session volume; a weekly bar's isn't.
    volume: iv === '1d' ? Math.max(last.volume, quote.volume) : last.volume,
  }
  if (next.close === last.close && next.high === last.high && next.low === last.low && next.volume === last.volume) {
    return candles
  }
  return [...candles.slice(0, -1), next]
}
