import { useEffect, useState } from 'react'

function read<T extends string>(key: string, fallback: T, valid: (v: unknown) => v is T): T {
  try {
    const v = localStorage.getItem(key)
    return valid(v) ? v : fallback
  } catch {
    return fallback
  }
}

/** String setting kept in localStorage; invalid or missing values fall back. */
export function usePersistentState<T extends string>(key: string, fallback: T, valid: (v: unknown) => v is T) {
  const [value, setValue] = useState<T>(() => read(key, fallback, valid))
  useEffect(() => {
    try {
      localStorage.setItem(key, value)
    } catch {
      // storage unavailable: setting lasts for this session only
    }
  }, [key, value])
  return [value, setValue] as const
}
