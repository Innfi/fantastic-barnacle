import { SegmentedToggle } from './SegmentedToggle'

export type View = 'assets' | 'detail' | 'grid' | 'compare'

const OPTIONS: readonly { value: View; label: string }[] = [
  { value: 'assets', label: 'My assets' },
  { value: 'detail', label: 'Detail' },
  { value: 'grid', label: 'Grid' },
  { value: 'compare', label: 'Compare' },
]

export function ViewToggle({ value, onChange }: { value: View; onChange(v: View): void }) {
  return <SegmentedToggle label="Layout" options={OPTIONS} value={value} onChange={onChange} />
}
