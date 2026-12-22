// Number formatting. USD: 2 decimals; KRW: 0 decimals.
const formatters = new Map<string, Intl.NumberFormat>()

function fmt(key: string, make: () => Intl.NumberFormat): Intl.NumberFormat {
  let f = formatters.get(key)
  if (!f) {
    f = make()
    formatters.set(key, f)
  }
  return f
}

function digitsFor(currency: string): number {
  return currency === 'KRW' ? 0 : 2
}

/** `$235.63`, `₩71,000`. No or unknown currency (e.g. index points) → plain number. */
export function formatPrice(value: number, currency: string): string {
  const d = digitsFor(currency)
  if (!currency) return formatNumber(value, d)
  try {
    return fmt(`p:${currency}`, () =>
      new Intl.NumberFormat('en-US', {
        style: 'currency',
        currency,
        minimumFractionDigits: d,
        maximumFractionDigits: d,
      }),
    ).format(value)
  } catch {
    return formatNumber(value, d)
  }
}

/** Signed change without currency symbol: `+4.23`, `-1,500`, `0.00`. */
export function formatChange(value: number, currency: string): string {
  const d = digitsFor(currency)
  return fmt(`c:${d}`, () =>
    new Intl.NumberFormat('en-US', {
      minimumFractionDigits: d,
      maximumFractionDigits: d,
      signDisplay: 'exceptZero',
    }),
  ).format(value)
}

/** `+1.83%`, `-0.40%`, `0.00%`. Input is already a percentage. */
export function formatPercent(value: number): string {
  return (
    fmt('pct', () =>
      new Intl.NumberFormat('en-US', {
        minimumFractionDigits: 2,
        maximumFractionDigits: 2,
        signDisplay: 'exceptZero',
      }),
    ).format(value) + '%'
  )
}

function formatNumber(value: number, digits: number): string {
  return fmt(`n:${digits}`, () =>
    new Intl.NumberFormat('en-US', { minimumFractionDigits: digits, maximumFractionDigits: digits }),
  ).format(value)
}

/** Browser-local `HH:MM:SS` for a unix-seconds timestamp (fixed format, not the OS locale's). */
export function formatClock(unixSeconds: number): string {
  return fmtTime().format(new Date(unixSeconds * 1000))
}

let time: Intl.DateTimeFormat | undefined
function fmtTime(): Intl.DateTimeFormat {
  time ??= new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' })
  return time
}

/** Plain amount in the currency's precision, no symbol: `235.63`, `71,000`. */
export function formatAmount(value: number, currency: string): string {
  return formatNumber(value, digitsFor(currency))
}

/** Compact volume: `48.2M`, `830K`, `950`. */
export function formatVolume(value: number): string {
  return fmt('vol', () => new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })).format(value)
}
