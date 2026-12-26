import { RANGES, type RangeLabel } from '../types/stock'
import { SegmentedToggle } from './SegmentedToggle'

const OPTIONS = RANGES.map(({ label }) => ({ value: label, label }))

export function RangeToggle({ value, onChange }: { value: RangeLabel; onChange(r: RangeLabel): void }) {
  return <SegmentedToggle label="Chart range" options={OPTIONS} value={value} onChange={onChange} />
}
