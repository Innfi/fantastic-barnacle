import { useEffect, useState } from 'react'
import { getFX } from '../api/client'
import type { FXRate } from '../types/stock'
import { useDocumentVisible } from './useDocumentVisible'

const REFRESH_MS = 5 * 60_000
const RETRY_MS = 30_000

/**
 * USD/KRW while enabled and the tab is visible. Polled rather than tied to the
 * quote stream: currencies trade while both stock markets are closed. The last
 * rate survives failed refreshes; error is set only while there is none.
 */
export function useExchangeRate(enabled: boolean): { fx: FXRate | null; error: string | null } {
  const visible = useDocumentVisible()
  const [fx, setFX] = useState<FXRate | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!enabled || !visible) return
    const ctl = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    const load = () => {
      getFX(ctl.signal).then(
        (r) => {
          if (ctl.signal.aborted) return
          setFX(r)
          setError(null)
          timer = setTimeout(load, REFRESH_MS)
        },
        (err: unknown) => {
          if (ctl.signal.aborted) return
          setError(err instanceof Error ? err.message : String(err))
          timer = setTimeout(load, RETRY_MS)
        },
      )
    }
    load()
    return () => {
      ctl.abort()
      clearTimeout(timer)
    }
  }, [enabled, visible])

  return { fx, error: fx ? null : error }
}
