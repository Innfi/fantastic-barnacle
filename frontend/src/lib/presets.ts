// Named watchlist presets: snapshots of a symbol list. Pure functions; the
// React hook lives in hooks/usePresets.ts.
import { INDICES, type Symbol } from '../types/stock'
import { sanitize } from './watchlist'

export interface Preset {
  name: string
  symbols: readonly Symbol[]
}

export const PRESETS_KEY = 'stockdash.presets'
export const MAX_NAME_LENGTH = 40

/** Always available; can't be overwritten or deleted. */
export const BUILTIN: readonly Preset[] = [
  { name: 'Indices', symbols: Object.keys(INDICES) },
  { name: 'US tech', symbols: ['AAPL', 'MSFT', 'NVDA', 'GOOGL'] },
  { name: 'Korea', symbols: ['^KS11', '^KQ11', '005930.KS', '000660.KS'] },
]

/** Trimmed, single-spaced, capped name; '' when nothing usable is left. */
export function cleanName(name: string): string {
  return name.replace(/\s+/g, ' ').trim().slice(0, MAX_NAME_LENGTH).trim()
}

/** Preset with that name, ignoring case and extra spaces. */
export function findPreset(presets: readonly Preset[], name: string): Preset | undefined {
  const key = cleanName(name).toLowerCase()
  return presets.find((p) => p.name.toLowerCase() === key)
}

/** Stored user presets, sanitized. Missing or unreadable → none. */
export function loadPresets(storage: Pick<Storage, 'getItem'> | undefined): Preset[] {
  try {
    const value: unknown = JSON.parse(storage?.getItem(PRESETS_KEY) ?? '[]')
    if (!Array.isArray(value)) return []
    let out: Preset[] = []
    for (const v of value as unknown[]) {
      if (typeof v !== 'object' || v === null) continue
      const { name, symbols } = v as Record<string, unknown>
      if (typeof name === 'string' && Array.isArray(symbols)) out = upsertPreset(out, name, symbols)
    }
    return out
  } catch {
    return []
  }
}

export function savePresets(storage: Pick<Storage, 'setItem'> | undefined, presets: readonly Preset[]): void {
  try {
    storage?.setItem(PRESETS_KEY, JSON.stringify(presets))
  } catch {
    // quota exceeded / storage disabled: presets just won't persist
  }
}

/**
 * Saves a copy of symbols under name, replacing a user preset of the same
 * name in place. Returns the same array when the name is blank or built-in,
 * or no valid symbol is left.
 */
export function upsertPreset(presets: readonly Preset[], name: string, symbols: readonly unknown[]): Preset[] {
  const preset: Preset = { name: cleanName(name), symbols: sanitize(symbols) }
  if (!preset.name || preset.symbols.length === 0 || findPreset(BUILTIN, preset.name)) return presets as Preset[]
  const existing = findPreset(presets, preset.name)
  return existing ? presets.map((p) => (p === existing ? preset : p)) : [...presets, preset]
}

export function deletePreset(presets: readonly Preset[], name: string): Preset[] {
  const existing = findPreset(presets, name)
  return existing ? presets.filter((p) => p !== existing) : (presets as Preset[])
}

/** Same symbols, in any order. Both lists must be free of duplicates. */
export function sameSymbols(a: readonly Symbol[], b: readonly Symbol[]): boolean {
  return a.length === b.length && a.every((s) => b.includes(s))
}
