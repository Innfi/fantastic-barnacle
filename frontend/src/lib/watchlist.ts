// Watchlist persistence (localStorage) and list operations. Pure functions;
// the React hook lives in hooks/useWatchlist.ts.
import type { Symbol } from '../types/stock'
import { parseSymbol } from './symbol'

/** Backend cap per stream subscription (api.MaxSymbols). */
export const MAX_SYMBOLS = 25
export const SEED: readonly Symbol[] = ['AAPL', 'MSFT', '005930.KS', '000660.KS']
export const STORAGE_KEY = 'stockdash.watchlist'

type Reader = Pick<Storage, 'getItem'>
type Writer = Pick<Storage, 'setItem'>

/** Stored list, sanitized. Nothing stored (first visit) or unreadable → seed. */
export function loadWatchlist(storage: Reader | undefined): Symbol[] {
  try {
    const raw = storage?.getItem(STORAGE_KEY)
    if (raw == null) return [...SEED]
    const value: unknown = JSON.parse(raw)
    return Array.isArray(value) ? sanitize(value) : [...SEED]
  } catch {
    return [...SEED]
  }
}

export function saveWatchlist(storage: Writer | undefined, list: readonly Symbol[]): void {
  try {
    storage?.setItem(STORAGE_KEY, JSON.stringify(list))
  } catch {
    // quota exceeded / storage disabled: the list just won't persist
  }
}

/** Canonical, de-duplicated, capped. Drops anything that isn't a valid symbol. */
export function sanitize(values: readonly unknown[]): Symbol[] {
  let out: Symbol[] = []
  for (const v of values) {
    if (typeof v === 'string') out = addSymbol(out, v)
  }
  return out
}

/** Appends sym in canonical form. Returns the same array when nothing changes. */
export function addSymbol(list: readonly Symbol[], sym: string): Symbol[] {
  const canon = parseSymbol(sym)
  if (!canon || list.includes(canon) || list.length >= MAX_SYMBOLS) return list as Symbol[]
  return [...list, canon]
}

export function removeSymbol(list: readonly Symbol[], sym: Symbol): Symbol[] {
  return list.includes(sym) ? list.filter((s) => s !== sym) : (list as Symbol[])
}
