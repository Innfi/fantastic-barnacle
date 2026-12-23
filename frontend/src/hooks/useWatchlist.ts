import { useCallback, useEffect, useState } from 'react'
import { addIndicesOnce, addSymbol, loadWatchlist, MAX_SYMBOLS, removeSymbol, saveWatchlist, STORAGE_KEY } from '../lib/watchlist'
import type { Symbol } from '../types/stock'

function storage(): Storage | undefined {
  try {
    return window.localStorage
  } catch {
    return undefined // blocked by browser privacy settings
  }
}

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

  return { symbols, add, remove, full: symbols.length >= MAX_SYMBOLS }
}
