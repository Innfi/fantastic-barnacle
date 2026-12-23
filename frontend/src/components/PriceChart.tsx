import {
  CandlestickSeries,
  ColorType,
  createChart,
  CrosshairMode,
  HistogramSeries,
  type IChartApi,
  type ISeriesApi,
  type UTCTimestamp,
} from 'lightweight-charts'
import { useEffect, useMemo, useRef, useState } from 'react'
import { formatChartTime, toChartTime } from '../lib/chartTime'
import { formatAmount, formatPercent, formatVolume } from '../lib/format'
import type { Palette } from '../lib/colors'
import type { Candle } from '../types/stock'

const GRID = '#1e293b' // slate-800
const BORDER = '#334155' // slate-700
const TEXT = '#94a3b8' // slate-400

interface Props {
  candles: Candle[]
  currency: string
  /** Exchange timezone; the axis shows exchange-local time. */
  tz: string
  intraday: boolean
  /** Changes when symbol or range changes: the view is re-fitted then, not on live updates. */
  viewKey: string
  loading: boolean
  error: string | null
  colors: Palette
  /** Grid tile: no volume pane, close-only legend, no minimum height. */
  compact?: boolean
}

interface Api {
  chart: IChartApi
  bars: ISeriesApi<'Candlestick'>
  volume: ISeriesApi<'Histogram'>
}

/** Candlesticks with a volume pane below and an OHLCV legend for the hovered (or last) bar. */
export function PriceChart({ candles, currency, tz, intraday, viewKey, loading, error, colors, compact = false }: Props) {
  const container = useRef<HTMLDivElement>(null)
  const api = useRef<Api | null>(null)
  const fittedKey = useRef<string | null>(null)
  const [hover, setHover] = useState<number | null>(null)

  useEffect(() => {
    const chart = createChart(container.current!, {
      autoSize: true,
      layout: {
        background: { type: ColorType.Solid, color: 'transparent' },
        textColor: TEXT,
        fontFamily: 'inherit',
        attributionLogo: false,
        panes: { separatorColor: GRID, separatorHoverColor: BORDER },
      },
      grid: { vertLines: { color: GRID }, horzLines: { color: GRID } },
      rightPriceScale: { borderColor: BORDER },
      timeScale: { borderColor: BORDER, rightOffset: 2 },
      crosshair: { mode: CrosshairMode.Normal },
      // Axis tick labels otherwise follow the OS locale.
      localization: { locale: 'en-GB' },
    })
    const bars = chart.addSeries(CandlestickSeries, { borderVisible: false })
    const volume = chart.addSeries(
      HistogramSeries,
      { priceFormat: { type: 'volume' }, priceLineVisible: false, lastValueVisible: false },
      1,
    )
    const [pricePane, volumePane] = chart.panes()
    pricePane.setStretchFactor(4)
    volumePane?.setStretchFactor(1)

    // Logical index == position in candles (data starts at index 0).
    chart.subscribeCrosshairMove((p) => setHover(p.logical ?? null))

    api.current = { chart, bars, volume }
    return () => {
      chart.remove()
      api.current = null
      fittedKey.current = null
    }
  }, [])

  useEffect(() => {
    const a = api.current
    if (!a) return
    a.chart.applyOptions({
      timeScale: { timeVisible: intraday, secondsVisible: false },
      localization: { locale: 'en-GB', timeFormatter: (t: unknown) => formatChartTime(t as number, intraday) },
    })
    // Custom so KRW gets thousands separators; set per series so the volume
    // pane keeps its compact format.
    a.bars.applyOptions({
      priceFormat: {
        type: 'custom',
        minMove: currency === 'KRW' ? 1 : 0.01,
        formatter: (p: number) => formatAmount(p, currency),
      },
    })
  }, [currency, intraday])

  useEffect(() => {
    api.current?.bars.applyOptions({
      upColor: colors.up,
      downColor: colors.down,
      wickUpColor: colors.up,
      wickDownColor: colors.down,
    })
  }, [colors])

  // Some series carry no volume at all (VIX): hide the empty pane.
  const hasVolume = !compact && candles.some((c) => c.volume > 0)

  useEffect(() => {
    api.current?.chart.panes()[1]?.setVisible(hasVolume)
  }, [hasVolume])

  useEffect(() => {
    const a = api.current
    if (!a) return
    const time = (c: Candle) => toChartTime(c.time, tz) as UTCTimestamp
    a.bars.setData(candles.map((c) => ({ time: time(c), open: c.open, high: c.high, low: c.low, close: c.close })))
    a.volume.setData(
      candles.map((c) => ({ time: time(c), value: c.volume, color: (c.close >= c.open ? colors.up : colors.down) + '80' })),
    )
    if (fittedKey.current !== viewKey && candles.length > 0) {
      a.chart.timeScale().fitContent()
      fittedKey.current = viewKey
    }
  }, [candles, tz, viewKey, colors])

  const shown = (hover !== null ? candles[Math.round(hover)] : undefined) ?? candles.at(-1)
  const legend = useMemo(() => {
    if (!shown) return null
    const pct = shown.open > 0 ? ((shown.close - shown.open) / shown.open) * 100 : 0
    return { c: shown, pct, label: formatChartTime(toChartTime(shown.time, tz), intraday) }
  }, [shown, tz, intraday])

  const overlay = error
    ? { text: error, tone: 'text-rose-400' }
    : !loading && candles.length === 0
      ? { text: 'No data for this range yet.', tone: 'text-slate-500' }
      : null

  return (
    <div className={`relative h-full ${compact ? '' : 'min-h-96'}`}>
      {legend && (
        <div className="pointer-events-none absolute top-1 left-2 z-10 flex flex-wrap gap-x-3 text-xs tabular-nums text-slate-400">
          <span className="text-slate-300">{legend.label}</span>
          {!compact && (
            <>
              <span>O {formatAmount(legend.c.open, currency)}</span>
              <span>H {formatAmount(legend.c.high, currency)}</span>
              <span>L {formatAmount(legend.c.low, currency)}</span>
            </>
          )}
          <span className={legend.c.close >= legend.c.open ? colors.upText : colors.downText}>
            C {formatAmount(legend.c.close, currency)} ({formatPercent(legend.pct)})
          </span>
          {hasVolume && <span>Vol {formatVolume(legend.c.volume)}</span>}
        </div>
      )}
      <div
        ref={container}
        className={`absolute inset-0 transition-opacity ${loading || overlay ? 'opacity-40' : ''}`}
        onMouseLeave={() => setHover(null)}
      />
      {(loading || overlay) && (
        <div className={`absolute inset-0 grid place-items-center text-sm ${overlay?.tone ?? 'text-slate-400'}`}>
          {overlay?.text ?? <span className="animate-pulse">Loading…</span>}
        </div>
      )}
    </div>
  )
}
