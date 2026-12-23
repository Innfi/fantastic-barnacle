export type View = 'detail' | 'grid'


const VIEWS: readonly { value: View; label: string }[] = [
  { value: 'detail', label: 'Detail' },
  { value: 'grid', label: 'Grid' },
]

export function ViewToggle({ value, onChange }: { value: View; onChange(v: View): void }) {
  return (
    <div role="group" aria-label="Layout" className="inline-flex rounded-md border border-slate-700 p-0.5 text-xs">
      {VIEWS.map((v) => (
        <button
          key={v.value}
          type="button"
          aria-pressed={v.value === value}
          onClick={() => onChange(v.value)}
          className={`rounded px-2.5 py-1 font-medium focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500 ${
            v.value === value ? 'bg-slate-700 text-slate-100' : 'text-slate-400 hover:text-slate-200'
          }`}
        >
          {v.label}
        </button>
      ))}
    </div>
  )
}
