import type { ComponentProps } from 'react'

/** Labelled input with its error below. */
export function Field({ label, error, ...input }: { label: string; error?: string | null } & ComponentProps<'input'>) {
  return (
    <label className="block min-w-36 flex-1 text-xs text-slate-400">
      {label}
      <input
        autoComplete="off"
        aria-invalid={error ? true : undefined}
        className={`mt-1 block w-full rounded-md border bg-slate-900 px-3 py-2 text-sm text-slate-100 tabular-nums scheme-dark placeholder:text-slate-500 focus:border-sky-500 focus:outline-none ${
          error ? 'border-rose-500' : 'border-slate-700'
        }`}
        {...input}
      />
      {error && <span className="mt-1 block text-rose-400">{error}</span>}
    </label>
  )
}

const BUTTON = 'rounded-md px-3 py-2 text-sm font-medium focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500'
const KINDS = {
  primary: 'bg-sky-600 text-white hover:bg-sky-500',
  plain: 'text-slate-400 hover:text-slate-100',
  danger: 'text-rose-400 hover:text-rose-300',
}

export function Button({ kind = 'plain', ...props }: { kind?: keyof typeof KINDS } & ComponentProps<'button'>) {
  return <button type="button" className={`${BUTTON} ${KINDS[kind]}`} {...props} />
}
