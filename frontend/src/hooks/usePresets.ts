import { useCallback, useEffect, useState } from 'react'
import { deletePreset, loadPresets, PRESETS_KEY, savePresets, upsertPreset, type Preset } from '../lib/presets'
import { storage } from '../lib/storage'
import type { Symbol } from '../types/stock'

/** User presets persisted in localStorage and kept in sync across tabs. */
export function usePresets() {
  const [presets, setPresets] = useState<Preset[]>(() => loadPresets(storage()))

  useEffect(() => savePresets(storage(), presets), [presets])

  useEffect(() => {
    const onStorage = (e: StorageEvent) => {
      if (e.key === PRESETS_KEY) setPresets(loadPresets(storage()))
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [])

  const save = useCallback(
    (name: string, symbols: readonly Symbol[]) => setPresets((prev) => upsertPreset(prev, name, symbols)),
    [],
  )
  const remove = useCallback((name: string) => setPresets((prev) => deletePreset(prev, name)), [])

  return { presets, save, remove }
}
