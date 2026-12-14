import { useEffect, useReducer } from 'react'
import { initialStreamState, openQuoteStream, streamReducer, type StreamState } from '../lib/quoteStream'
import type { Symbol } from '../types/stock'
import { useDebouncedValue } from './useDebouncedValue'
import { useDocumentVisible } from './useDocumentVisible'

/**
 * Live quotes for symbols over /api/stream. The list is debounced (300ms), so
 * quick edits reopen the stream once; a hidden tab closes it, and showing the
 * tab again reopens it (the server sends a snapshot on connect).
 */
export function useQuoteStream(symbols: readonly Symbol[]): StreamState {
  const key = useDebouncedValue(symbols.join(','), 300)
  const visible = useDocumentVisible()
  const [state, dispatch] = useReducer(streamReducer, initialStreamState)

  useEffect(() => {
    if (!key) {
      dispatch({ type: 'idle' })
      return
    }
    if (!visible) {
      dispatch({ type: 'paused' })
      return
    }
    return openQuoteStream(key.split(','), dispatch)
  }, [key, visible])

  return state
}
