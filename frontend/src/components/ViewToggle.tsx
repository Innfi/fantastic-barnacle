import { SegmentedToggle } from './SegmentedToggle'

export type View = 'detail' | 'grid'

const OPTIONS: readonly { value: View; label: string }[] = [
  { value: 'detail', label: 'Detail' },
  { value: 'grid', label: 'Grid' },
]

export function ViewToggle({ value, onChange }: { value: View; onChange(v: View): void }) {
  return <SegmentedToggle label="Layout" options={OPTIONS} value={value} onChange={onChange} />
}
