import { useCallback, useEffect, useState } from 'react'
import { addIndicesOnce, addSymbol, loadWatchlist, MAX_SYMBOLS, removeSymbol, sanitize, saveWatchlist, STORAGE_KEY } from '../lib/watchlist'
import { storage } from '../lib/storage'
import type { Symbol } from '../types/stock'

/** Watchlist persisted in localStorage and kept in sync across tabs. */
export function useWatchlist() {
  const [symbols, setSymbols] = useState<Symbol[]>(() => addIndicesOnce(storage(), loadWatchlist(storage())))

  useEffect(() => saveWatchlist(storage(), symbols), [symbols])

  useEffect(() => {
    const onStorage = (e: StorageEvent) => {
      if (e.key === STORAGE_KEY) setSymbols(loadWatchlist(storage()))
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [])

  const add = useCallback((sym: Symbol) => setSymbols((prev) => addSymbol(prev, sym)), [])
  const remove = useCallback((sym: Symbol) => setSymbols((prev) => removeSymbol(prev, sym)), [])
  const replace = useCallback((list: readonly Symbol[]) => setSymbols(sanitize(list)), [])

  return { symbols, add, remove, replace, full: symbols.length >= MAX_SYMBOLS }
}
