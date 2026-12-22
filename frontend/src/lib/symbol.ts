// Client-side mirror of backend provider.ParseSymbol, so bad entries never
// reach the stream (one invalid symbol makes /api/stream reject the batch).
import { isIndex, type Symbol } from '../types/stock'

const US_CODE = /^[A-Z]{1,5}(-[A-Z]{1,2})?$/
const KR_CODE = /^[0-9][0-9A-Z]{5}$/ // 6 chars; newer listings may include letters

/**
 * Canonical form (`AAPL`, `005930.KS`, `^GSPC`) or null. Bare KR codes are
 * rejected (they need search), and so are indices outside the supported list.
 */
export function parseSymbol(input: string): Symbol | null {
  const s = input.trim().toUpperCase()
  if (s.startsWith('^')) return isIndex(s) ? s : null
  const dot = s.lastIndexOf('.')
  if (dot >= 0) {
    const suffix = s.slice(dot + 1)
    if (suffix === 'KS' || suffix === 'KQ') {
      return KR_CODE.test(s.slice(0, dot)) ? s : null
    }
  }
  if (KR_CODE.test(s)) return null
  return US_CODE.test(s) ? s : null
}

/** `005930` without .KS/.KQ: resolvable only through search. */
export function isBareKRCode(input: string): boolean {
  return KR_CODE.test(input.trim().toUpperCase())
}
