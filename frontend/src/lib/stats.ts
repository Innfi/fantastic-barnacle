import type { Candle, Quote } from '../types/stock'
import { applyQuote } from './candles'

export interface Stats {
  open: number | null // null until today's daily bar is known
  dayLow: number
  dayHigh: number
  prevClose: number
  volume: number
  low52: number | null
  high52: number | null
}

const YEAR = 365 * 86_400

/**
 * Tile values from the live quote plus ~1y of daily bars (for today's open and
 * the 52-week range). Daily bars may lag the quote (cached server-side), so
 * the quote is folded into the last bar first.
 */
export function computeStats(quote: Quote, daily: Candle[]): Stats {
  const bars = applyQuote(daily, quote, '1d')
  const last = bars.at(-1)
  // Today's bar: the one the quote falls into (applyQuote's period rule).
  const today = last && quote.marketTime >= last.time && quote.marketTime < last.time + 86_400 - 7200 ? last : null

  const since = quote.marketTime - YEAR
  let low52: number | null = null
  let high52: number | null = null
  for (const c of bars) {
    if (c.time < since) continue
    low52 = low52 === null ? c.low : Math.min(low52, c.low)
    high52 = high52 === null ? c.high : Math.max(high52, c.high)
  }
  if (low52 !== null && high52 !== null && quote.price > 0) {
    low52 = Math.min(low52, quote.price)
    high52 = Math.max(high52, quote.price)
  }

  return {
    open: today?.open ?? null,
    dayLow: quote.dayLow,
    dayHigh: quote.dayHigh,
    prevClose: quote.prevClose,
    volume: quote.volume,
    low52,
    high52,
  }
}
