import { formatClock } from '../lib/format'
import type { StreamState } from '../lib/quoteStream'

const LABEL: Record<StreamState['status'], { text: string; dot: string }> = {
  idle: { text: 'Idle', dot: 'bg-slate-500' },
  connecting: { text: 'Connecting…', dot: 'bg-amber-400 animate-pulse' },
  live: { text: 'Live', dot: 'bg-emerald-400' },
  reconnecting: { text: 'Reconnecting…', dot: 'bg-amber-400 animate-pulse' },
  paused: { text: 'Paused', dot: 'bg-slate-500' },
  error: { text: 'Disconnected', dot: 'bg-rose-500' },
}

/** Connection indicator + last snapshot time. */
export function StreamStatus({ state }: { state: StreamState }) {
  const { text, dot } = LABEL[state.status]
  return (
    <div className="flex items-center gap-3 text-xs text-slate-400" role="status">
      <span className="flex items-center gap-1.5" title={state.connError ?? undefined}>
        <span className={`inline-block size-2 rounded-full ${dot}`} />
        {text}
      </span>
      {state.asOf !== null && <span className="tabular-nums">Updated {formatClock(state.asOf)}</span>}
    </div>
  )
}
