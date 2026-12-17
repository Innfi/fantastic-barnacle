// Up/down color conventions. US: green up / red down. Korea: red up / blue down.
import type { Region } from '../types/stock'

export type Convention = 'auto' | 'us' | 'kr'

export const CONVENTIONS: readonly { value: Convention; label: string }[] = [
  { value: 'auto', label: 'By market' },
  { value: 'us', label: 'Green up' },
  { value: 'kr', label: 'Red up' },
]

export interface Palette {
  up: string // chart hex
  down: string
  upText: string // Tailwind class (static strings so Tailwind keeps them)
  downText: string
}

const WESTERN: Palette = { up: '#10b981', down: '#f43f5e', upText: 'text-emerald-400', downText: 'text-rose-400' }
const KOREAN: Palette = { up: '#ef4444', down: '#3b82f6', upText: 'text-red-400', downText: 'text-blue-400' }

/** Palette for a symbol's region; "auto" follows the market's own convention. */
export function palette(convention: Convention, region: Region): Palette {
  return convention === 'kr' || (convention === 'auto' && region === 'KR') ? KOREAN : WESTERN
}

/** Text class for a signed change. */
export function toneClass(p: Palette, delta: number): string {
  return delta > 0 ? p.upText : delta < 0 ? p.downText : 'text-slate-400'
}

export function isConvention(v: unknown): v is Convention {
  return v === 'auto' || v === 'us' || v === 'kr'
}
