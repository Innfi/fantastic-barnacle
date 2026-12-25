import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { usePresets } from '../hooks/usePresets'
import { BUILTIN, cleanName, findPreset, MAX_NAME_LENGTH, sameSymbols, type Preset } from '../lib/presets'
import type { Symbol } from '../types/stock'

interface Props {
  symbols: readonly Symbol[]
  onApply(symbols: readonly Symbol[]): void
}

type Pending = { action: 'apply' | 'delete'; preset: Preset }

const FOCUS = 'focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500'

/** Applies, saves and deletes named snapshots of the watchlist. */
export function PresetMenu({ symbols, onApply }: Props) {
  const { presets, save, remove } = usePresets()
  const [open, setOpen] = useState(false)
  const [pending, setPending] = useState<Pending | null>(null)
  const [name, setName] = useState('')
  const panelId = useId()
  const rootRef = useRef<HTMLDivElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)

  const close = () => {
    setOpen(false)
    setPending(null)
  }

  useEffect(() => {
    if (!open) return
    const onPointerDown = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) close()
    }
    document.addEventListener('pointerdown', onPointerDown)
    return () => document.removeEventListener('pointerdown', onPointerDown)
  }, [open])

  const apply = (preset: Preset) => {
    onApply(preset.symbols)
    close()
    buttonRef.current?.focus()
  }

  // Applying replaces the list, so ask first if it isn't saved anywhere.
  const requestApply = (preset: Preset) => {
    const saved = symbols.length === 0 || [...BUILTIN, ...presets].some((p) => sameSymbols(p.symbols, symbols))
    if (saved) apply(preset)
    else setPending({ action: 'apply', preset })
  }

  const confirm = () => {
    if (!pending) return
    if (pending.action === 'apply') {
      apply(pending.preset)
    } else {
      remove(pending.preset.name)
      setPending(null)
      buttonRef.current?.focus()
    }
  }

  const clean = cleanName(name)
  const reserved = findPreset(BUILTIN, clean) !== undefined
  const exists = findPreset(presets, clean) !== undefined
  const canSave = clean !== '' && !reserved && symbols.length > 0

  const onSave = (e: FormEvent) => {
    e.preventDefault()
    if (!canSave) return
    save(clean, symbols)
    setName('')
  }

  const row = (preset: Preset, deletable: boolean) => {
    const current = sameSymbols(preset.symbols, symbols)
    return (
      <li key={preset.name} className="flex items-center hover:bg-slate-800">
        <button
          type="button"
          aria-current={current || undefined}
          title={preset.symbols.join(', ')}
          onClick={() => requestApply(preset)}
          className={`flex min-w-0 flex-1 items-center gap-2 px-3 py-2 text-left ${FOCUS}`}
        >
          <span className={`min-w-0 flex-1 truncate ${current ? 'text-sky-400' : ''}`}>{preset.name}</span>
          <span className="shrink-0 text-xs text-slate-500">{preset.symbols.length}</span>
        </button>
        {deletable && (
          <button
            type="button"
            aria-label={`Delete preset ${preset.name}`}
            onClick={() => setPending({ action: 'delete', preset })}
            className={`px-3 py-2 text-slate-500 hover:text-slate-200 ${FOCUS}`}
          >
            ×
          </button>
        )}
      </li>
    )
  }

  return (
    <div
      ref={rootRef}
      className="relative"
      onKeyDown={(e) => {
        if (e.key === 'Escape' && open) {
          close()
          buttonRef.current?.focus()
        }
      }}
    >
      <button
        ref={buttonRef}
        type="button"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={() => (open ? close() : setOpen(true))}
        className={`rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-300 hover:text-slate-100 ${FOCUS}`}
      >
        Presets
      </button>
      {open && (
        <div
          id={panelId}
          role="group"
          aria-label="Watchlist presets"
          className="absolute right-0 z-20 mt-1 w-72 overflow-hidden rounded-md border border-slate-700 bg-slate-900 text-sm shadow-lg"
        >
          {pending ? (
            <div className="space-y-3 p-3">
              <p className="break-words">
                {pending.action === 'apply'
                  ? `Replace the current watchlist with “${pending.preset.name}”? Your current list isn’t saved as a preset.`
                  : `Delete preset “${pending.preset.name}”?`}
              </p>
              <div className="flex justify-end gap-2">
                <button
                  type="button"
                  autoFocus
                  onClick={() => setPending(null)}
                  className={`rounded px-2.5 py-1 text-slate-400 hover:text-slate-200 ${FOCUS}`}
                >
                  Cancel
                </button>
                <button
                  type="button"
                  onClick={confirm}
                  className={`rounded bg-slate-700 px-2.5 py-1 font-medium hover:bg-slate-600 ${FOCUS}`}
                >
                  {pending.action === 'apply' ? 'Replace' : 'Delete'}
                </button>
              </div>
            </div>
          ) : (
            <>
              <ul className="max-h-80 overflow-y-auto">
                {BUILTIN.map((p) => row(p, false))}
                {presets.map((p) => row(p, true))}
              </ul>
              <form onSubmit={onSave} className="space-y-1 border-t border-slate-700 p-3">
                <div className="flex gap-2">
                  <input
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    maxLength={MAX_NAME_LENGTH}
                    aria-label="Preset name"
                    placeholder="Save current as…"
                    autoComplete="off"
                    className="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1 placeholder:text-slate-500 focus:border-sky-500 focus:outline-none"
                  />
                  <button
                    type="submit"
                    disabled={!canSave}
                    className={`rounded bg-slate-700 px-2.5 py-1 font-medium hover:bg-slate-600 disabled:opacity-50 ${FOCUS}`}
                  >
                    {exists ? 'Overwrite' : 'Save'}
                  </button>
                </div>
                {reserved && <p className="text-xs text-amber-400">That name is a built-in preset.</p>}
              </form>
            </>
          )}
        </div>
      )}
    </div>
  )
}
