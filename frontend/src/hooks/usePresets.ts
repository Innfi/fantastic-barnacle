import { useCallback } from 'react'
import { deletePreset, loadPresets, PRESETS_KEY, savePresets, upsertPreset } from '../lib/presets'
import type { Symbol } from '../types/stock'
import { useStoredState } from './useStoredState'

/** User presets persisted in localStorage and kept in sync across tabs. */
export function usePresets() {
  const [presets, setPresets] = useStoredState(PRESETS_KEY, loadPresets, savePresets)

  const save = useCallback(
    (name: string, symbols: readonly Symbol[]) => setPresets((prev) => upsertPreset(prev, name, symbols)),
    [setPresets],
  )
  const remove = useCallback((name: string) => setPresets((prev) => deletePreset(prev, name)), [setPresets])

  return { presets, save, remove }
}
