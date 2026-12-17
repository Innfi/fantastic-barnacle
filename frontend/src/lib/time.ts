// Exchange-local time display and countdowns.
import type { Region } from '../types/stock'
import { MARKET_TZ } from './chartTime'

export const TZ_ABBR: Record<Region, string> = { US: 'ET', KR: 'KST' }

const formatters = new Map<string, Intl.DateTimeFormat>()

/** `Wed 9 Dec, 16:00 ET`, in the exchange's own timezone. */
export function formatMarketTime(unixSeconds: number, region: Region): string {
  let f = formatters.get(region)
  if (!f) {
    f = new Intl.DateTimeFormat('en-GB', {
      timeZone: MARKET_TZ[region],
      weekday: 'short',
      day: 'numeric',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
    })
    formatters.set(region, f)
  }
  return `${f.format(new Date(unixSeconds * 1000))} ${TZ_ABBR[region]}`
}

/** Coarse countdown: `<1m`, `45m`, `3h 12m`, `2d 4h`. */
export function formatDuration(seconds: number): string {
  if (seconds < 60) return '<1m'
  const m = Math.floor(seconds / 60)
  if (m < 60) return `${m}m`
  const h = Math.floor(m / 60)
  if (h < 24) return `${h}h ${m % 60}m`
  return `${Math.floor(h / 24)}d ${h % 24}h`
}
