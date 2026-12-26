import { useCallback } from 'react'
import { addIndicesOnce, addSymbol, loadWatchlist, MAX_SYMBOLS, removeSymbol, sanitize, saveWatchlist, STORAGE_KEY } from '../lib/watchlist'
import type { Symbol } from '../types/stock'
import { useStoredState } from './useStoredState'

const init = (s: Storage | undefined) => addIndicesOnce(s, loadWatchlist(s))

/** Watchlist persisted in localStorage and kept in sync across tabs. */
export function useWatchlist() {
  const [symbols, setSymbols] = useStoredState(STORAGE_KEY, loadWatchlist, saveWatchlist, init)

  const add = useCallback((sym: Symbol) => setSymbols((prev) => addSymbol(prev, sym)), [setSymbols])
  const remove = useCallback((sym: Symbol) => setSymbols((prev) => removeSymbol(prev, sym)), [setSymbols])
  const replace = useCallback((list: readonly Symbol[]) => setSymbols(sanitize(list)), [setSymbols])

  return { symbols, add, remove, replace, full: symbols.length >= MAX_SYMBOLS }
}

export type WatchlistState = ReturnType<typeof useWatchlist>
