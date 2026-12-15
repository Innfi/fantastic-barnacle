// lightweight-charts renders timestamps as UTC. To show exchange-local time on
// the axis (KR daily bars are stamped 00:00 UTC = 09:00 KST, US intraday bars
// would otherwise read 14:30), times are shifted by the exchange's UTC offset
// and then formatted as UTC.
import type { Region } from '../types/stock'

export const MARKET_TZ: Record<Region, string> = {
  US: 'America/New_York',
  KR: 'Asia/Seoul',
}

const partsFormatters = new Map<string, Intl.DateTimeFormat>()

function partsFormatter(tz: string): Intl.DateTimeFormat {
  let f = partsFormatters.get(tz)
  if (!f) {
    f = new Intl.DateTimeFormat('en-US', {
      timeZone: tz,
      hourCycle: 'h23',
      year: 'numeric',
      month: 'numeric',
      day: 'numeric',
      hour: 'numeric',
      minute: 'numeric',
      second: 'numeric',
    })
    partsFormatters.set(tz, f)
  }
  return f
}

/** UTC offset of tz at the instant, in seconds (New York in winter: -18000). */
export function tzOffsetSeconds(unixSeconds: number, tz: string): number {
  const p: Record<string, number> = {}
  for (const { type, value } of partsFormatter(tz).formatToParts(new Date(unixSeconds * 1000))) {
    if (type !== 'literal') p[type] = Number(value)
  }
  const wall = Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second) / 1000
  return wall - Math.floor(unixSeconds)
}

/** Timestamp whose UTC wall clock equals tz's wall clock at unixSeconds. */
export function toChartTime(unixSeconds: number, tz: string): number {
  return unixSeconds + tzOffsetSeconds(unixSeconds, tz)
}

const intradayLabel = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'UTC',
  weekday: 'short',
  day: 'numeric',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
})
const dailyLabel = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'UTC',
  weekday: 'short',
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})

/** Crosshair / legend label for a shifted chart time: `Wed 9 Dec, 14:35` or `Wed 9 Dec 2026`. */
export function formatChartTime(chartTime: number, intraday: boolean): string {
  return (intraday ? intradayLabel : dailyLabel).format(new Date(chartTime * 1000))
}
