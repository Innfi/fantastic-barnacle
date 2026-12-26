import { useEffect, useState } from 'react'
import { storage } from '../lib/storage'

/**
 * State persisted in localStorage under key and kept in sync across tabs.
 * load and save must be stable (module-level) functions. init replaces load
 * for the first value only, e.g. to run a one-time upgrade.
 */
export function useStoredState<T>(
  key: string,
  load: (s: Storage | undefined) => T,
  save: (s: Storage | undefined, value: T) => void,
  init: (s: Storage | undefined) => T = load,
) {
  const [value, setValue] = useState<T>(() => init(storage()))

  useEffect(() => save(storage(), value), [save, value])

  useEffect(() => {
    const onStorage = (e: StorageEvent) => {
      if (e.key === key) setValue(load(storage()))
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [key, load])

  return [value, setValue] as const
}
