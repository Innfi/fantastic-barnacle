// Watchlist persistence (localStorage) and list operations. Pure functions;
// the React hook lives in hooks/useWatchlist.ts.
import { INDICES, type Symbol } from '../types/stock'
import { parseSymbol } from './symbol'

/** Backend cap per stream subscription (api.MaxSymbols). */
export const MAX_SYMBOLS = 25
export const SEED: readonly Symbol[] = [...Object.keys(INDICES), 'AAPL', 'MSFT', '005930.KS', '000660.KS']
export const STORAGE_KEY = 'stockdash.watchlist'
/** Set once indices were added to a list saved before they were seeded. */
export const INDICES_KEY = 'stockdash.indicesAdded'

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

/**
 * One-time upgrade for lists saved before indices were seeded: puts the
 * missing indices at the front (as room allows) and records that it ran, so
 * an index the user removes later stays removed. A first visit already gets
 * them from the seed.
 */
export function addIndicesOnce(storage: (Reader & Writer) | undefined, list: readonly Symbol[]): Symbol[] {
  try {
    if (!storage || storage.getItem(INDICES_KEY) != null) return list as Symbol[]
    storage.setItem(INDICES_KEY, '1')
  } catch {
    return list as Symbol[]
  }
  const missing = Object.keys(INDICES).filter((s) => !list.includes(s))
  const room = Math.max(0, MAX_SYMBOLS - list.length)
  if (missing.length === 0 || room === 0) return list as Symbol[]
  return [...missing.slice(0, room), ...list]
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
