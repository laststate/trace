/** LastState chart primitives — pure SVG, real data only, no chart library. */

import { useId, useState, type MouseEvent } from 'react'

export const COLORS = {
  blue: '#2f6bff',
  lime: '#e6ff5c',
  violet: '#7757f7',
  cyan: '#22d3ee',
  gray: '#9b9b9b',
  ok: '#5aa982',
  warn: '#d3a546',
  fatal: '#e06a5a',
  grid: 'rgba(255,255,255,0.08)',
  text: '#8a8a8a',
  // aliases kept so existing call sites keep working
  purple: '#7757f7',
  pink: '#e6ff5c',
  green: '#5aa982',
  yellow: '#d3a546',
  orange: '#d3a546',
  red: '#e06a5a',
  nwOk: '#5aa982',
  nwWarn: '#d3a546',
  nwErr: '#e06a5a',
  nwAvg: '#9b9b9b',
  nwMax: '#e06a5a',
  nwHandled: '#6b7280',
  nwUnhandled: '#e06a5a',
}

export const PALETTE = [COLORS.blue, COLORS.lime, COLORS.violet, COLORS.cyan, COLORS.gray]

export type SeriesPoint = { x: string; y: number }
type Pt = { x: number; y: number; label: string; value: number }
export type StackedBar = { x: string; segments: { key: string; y: number }[] }

const W = 640

function chartId(prefix: string, id: string) {
  return `${prefix}${id.replace(/[^a-zA-Z0-9]/g, '')}`
}

function maxOf(values: number[]) {
  // reduce avoids RangeError on large series that Math.max(...values) would spread.
  return values.reduce((m, v) => Math.max(m, v), 1)
}

function toPts(data: SeriesPoint[], padL: number, padT: number, innerW: number, innerH: number, max: number): Pt[] {
  return data.map((d, i) => ({
    x: padL + (data.length === 1 ? innerW / 2 : (i / (data.length - 1)) * innerW),
    y: padT + innerH - (d.y / max) * innerH,
    label: d.x,
    value: d.y,
  }))
}

function smoothPath(pts: { x: number; y: number }[]) {
  if (!pts.length) return ''
  if (pts.length < 2) return `M ${pts[0].x} ${pts[0].y}`
  let d = `M ${pts[0].x} ${pts[0].y}`
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[i === 0 ? i : i - 1]
    const p1 = pts[i]
    const p2 = pts[i + 1]
    const p3 = pts[i + 2] || p2
    d += ` C ${p1.x + (p2.x - p0.x) / 6} ${p1.y + (p2.y - p0.y) / 6}, ${p2.x - (p3.x - p1.x) / 6} ${p2.y - (p3.y - p1.y) / 6}, ${p2.x} ${p2.y}`
  }
  return d
}

export function fmtCompact(n: number): string {
  if (n >= 1_000_000) return (n / 1_000_000).toFixed(1).replace(/\.0$/, '') + 'M'
  if (n >= 1000) return (n / 1000).toFixed(1).replace(/\.0$/, '') + 'K'
  return String(Math.round(n))
}

function useHover(count: number, padL: number, padR: number) {
  const [index, setIndex] = useState<number | null>(null)
  const onMove = (e: MouseEvent<SVGSVGElement>) => {
    if (!count) return
    const rect = e.currentTarget.getBoundingClientRect()
    const x = ((e.clientX - rect.left) / rect.width) * W
    const inner = W - padL - padR
    const t = inner > 0 ? (x - padL) / inner : 0
    setIndex(Math.max(0, Math.min(count - 1, Math.round(t * (count - 1)))))
  }
  const onLeave = () => setIndex(null)
  return { index, onMove, onLeave }
}

type TipLine = { label: string; value: string; color: string }

function ChartTip({ index, count, padL, padR, lines, label }: {
  index: number | null; count: number; padL: number; padR: number; lines: TipLine[]; label?: string
}) {
  if (index === null || !count) return null
  const inner = W - padL - padR
  const x = padL + (count === 1 ? inner / 2 : (index / (count - 1)) * inner)
  // Clamp so the centred tooltip stays inside the chart container at both edges.
  const pct = Math.max(12, Math.min(88, (x / W) * 100))
  return (
    <div className="ls-chart-tip" role="tooltip" style={{ left: `${pct}%` }}>
      {label && <div className="ls-chart-tip-label">{label}</div>}
      {lines.map((line, i) => (
        <div className="ls-chart-tip-row" key={i}>
          <i style={{ background: line.color }} />
          <span>{line.label}</span>
          <strong>{line.value}</strong>
        </div>
      ))}
    </div>
  )
}

function EmptyChart() {
  return <div className="nw-empty">No data in this window</div>
}

/** Smooth area + line for continuous series. */
export function AreaChart({
  series, height = 180, color = COLORS.blue, fillId, showDots = false, yLabel, thresholds = [],
}: {
  series: SeriesPoint[]; height?: number; color?: string; fillId?: string; showDots?: boolean; yLabel?: string
  thresholds?: { value: number; color: string; label: string }[]
}) {
  const generated = useId()
  const gid = chartId('area', fillId || generated)
  const data = series
  const hover = useHover(data.length, 28, 6)
  if (!data.length) return <EmptyChart />
  const padL = 28, padR = 6, padT = 8, padB = 20
  const h = height, innerW = W - padL - padR, innerH = h - padT - padB
  const max = maxOf([...data.map(d => d.y), ...thresholds.map(t => t.value)])
  const pts = toPts(data, padL, padT, innerW, innerH, max)
  const line = smoothPath(pts)
  const area = `${line} L ${pts[pts.length - 1].x} ${padT + innerH} L ${pts[0].x} ${padT + innerH} Z`
  const gridYs = [0, 0.5, 1].map(t => padT + innerH * (1 - t))
  const step = Math.max(1, Math.ceil(pts.length / 7))
  const latest = data[data.length - 1]

  return (
    <div className="nw-chart" style={{ ['--chart-h' as string]: `${h}px` }}>
      <svg viewBox={`0 0 ${W} ${h}`} className="nw-svg" preserveAspectRatio="none" role="img"
        aria-label={yLabel || `Area chart, ${data.length} pontos, último valor ${latest.y}`}
        onMouseMove={hover.onMove} onMouseLeave={hover.onLeave}>
        <defs>
          <linearGradient id={gid} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={color} stopOpacity="0.32" />
            <stop offset="100%" stopColor={color} stopOpacity="0" />
          </linearGradient>
        </defs>
        {gridYs.map((gy, i) => (
          <g key={i}>
            <line x1={padL} x2={W - padR} y1={gy} y2={gy} stroke={COLORS.grid} />
            <text x={padL - 6} y={gy + 3} textAnchor="end" fill={COLORS.text} fontSize="9">{fmtCompact(max * (1 - i / 2))}</text>
          </g>
        ))}
        {thresholds.map(t => {
          const gy = padT + innerH - (t.value / max) * innerH
          return (
            <g key={t.label}>
              <line x1={padL} x2={W - padR} y1={gy} y2={gy} stroke={t.color} strokeWidth="1" strokeDasharray="4 4" opacity="0.7" />
              <text x={W - padR} y={gy - 3} textAnchor="end" fill={t.color} fontSize="9" fontFamily="monospace">{t.label}</text>
            </g>
          )
        })}
        <path d={area} fill={`url(#${gid})`} />
        <path d={line} fill="none" stroke={color} strokeWidth="2" strokeLinecap="round" />
        {showDots && pts.map((p, i) => <circle key={i} cx={p.x} cy={p.y} r="2.5" fill="#000" stroke={color} strokeWidth="1.5" />)}
        {pts.filter((_, i) => i % step === 0 || i === pts.length - 1).map((p, i) => (
          <text key={i} x={p.x} y={h - 5} textAnchor="middle" fill={COLORS.text} fontSize="9">{(p.label || '').slice(-5)}</text>
        ))}
      </svg>
      <ChartTip index={hover.index} count={data.length} padL={padL} padR={padR}
        label={hover.index !== null ? data[hover.index].x : undefined}
        lines={[{ label: yLabel || 'value', value: hover.index !== null ? fmtCompact(data[hover.index].y) : '', color }]} />
    </div>
  )
}

/** Two lines on one shared scale; no filled overlap. */
export function DualLineChart({
  a, b, labelA = 'A', labelB = 'B', height = 140, colorA = COLORS.gray, colorB = COLORS.blue,
}: {
  a: SeriesPoint[]; b: SeriesPoint[]; labelA?: string; labelB?: string; height?: number; colorA?: string; colorB?: string
}) {
  const n = Math.max(a.length, b.length)
  const hover = useHover(n, 4, 4)
  if (!n) return <EmptyChart />
  const padL = 4, padR = 4, padT = 8, padB = 18
  const h = height, innerW = W - padL - padR, innerH = h - padT - padB
  const max = maxOf([...a, ...b].map(d => d.y))
  const pa = toPts(a, padL, padT, innerW, innerH, max)
  const pb = toPts(b, padL, padT, innerW, innerH, max)
  const labels = a.length ? a : b
  const step = Math.max(1, Math.ceil(labels.length / 4))
  return (
    <div className="nw-chart" style={{ ['--chart-h' as string]: `${h}px` }}>
      <svg viewBox={`0 0 ${W} ${h}`} className="nw-svg" preserveAspectRatio="none" role="img"
        aria-label={`${labelA} e ${labelB}, escala compartilhada`}
        onMouseMove={hover.onMove} onMouseLeave={hover.onLeave}>
        <path d={smoothPath(pa)} fill="none" stroke={colorA} strokeWidth="1.75" strokeLinecap="round" />
        <path d={smoothPath(pb)} fill="none" stroke={colorB} strokeWidth="2" strokeLinecap="round" />
        {labels.filter((_, i) => i % step === 0 || i === labels.length - 1).map((d, i) => {
          const idx = labels.indexOf(d)
          const x = padL + (labels.length === 1 ? innerW / 2 : (idx / (labels.length - 1)) * innerW)
          return <text key={i} x={x} y={h - 4} textAnchor="middle" fill={COLORS.text} fontSize="9">{(d.x || '').slice(-10)}</text>
        })}
      </svg>
      <ChartTip index={hover.index} count={n} padL={padL} padR={padR}
        label={hover.index !== null ? (a[hover.index] || b[hover.index])?.x : undefined}
        lines={[
          { label: labelA, value: hover.index !== null ? fmtCompact(a[hover.index]?.y ?? 0) : '', color: colorA },
          { label: labelB, value: hover.index !== null ? fmtCompact(b[hover.index]?.y ?? 0) : '', color: colorB },
        ]} />
    </div>
  )
}

/** Two small multiples with a shared scale — replaces misleading overlapping areas. */
export function DualAreaChart({
  a, b, labelA = 'A', labelB = 'B', height = 180, colorA = COLORS.blue, colorB = COLORS.lime,
}: {
  a: SeriesPoint[]; b: SeriesPoint[]; labelA?: string; labelB?: string; height?: number; colorA?: string; colorB?: string
}) {
  const gidA = chartId('duala', useId())
  const gidB = chartId('dualb', useId())
  const n = Math.max(a.length, b.length)
  const hover = useHover(n, 28, 6)
  if (!n) return <EmptyChart />
  const padL = 28, padR = 6, padT = 6, padB = 18
  const h = height, plotH = (h - padT - padB - 10) / 2
  const innerW = W - padL - padR
  const max = maxOf([...a, ...b].map(d => d.y))
  const plots = [{ data: a, color: colorA, label: labelA, id: gidA, top: padT }, { data: b, color: colorB, label: labelB, id: gidB, top: padT + plotH + 10 }]
  return (
    <div className="nw-chart nw-chart-stack" style={{ ['--chart-h' as string]: `${h + 24}px` }}>
      <div className="nw-legend">
        <span><i style={{ background: colorA }} />{labelA}</span>
        <span><i style={{ background: colorB }} />{labelB}</span>
      </div>
      <svg viewBox={`0 0 ${W} ${h}`} className="nw-svg" preserveAspectRatio="none" role="img"
        aria-label={`${labelA} e ${labelB} em painéis separados, mesma escala até ${fmtCompact(max)}`}
        onMouseMove={hover.onMove} onMouseLeave={hover.onLeave}>
        <defs>
          {plots.map(p => (
            <linearGradient key={p.id} id={p.id} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={p.color} stopOpacity="0.3" />
              <stop offset="100%" stopColor={p.color} stopOpacity="0" />
            </linearGradient>
          ))}
        </defs>
        {plots.map(p => {
          const pts = toPts(p.data, padL, p.top, innerW, plotH, max)
          if (!pts.length) return null
          const line = smoothPath(pts)
          const area = `${line} L ${pts[pts.length - 1].x} ${p.top + plotH} L ${pts[0].x} ${p.top + plotH} Z`
          return (
            <g key={p.label}>
              <line x1={padL} x2={W - padR} y1={p.top + plotH} y2={p.top + plotH} stroke={COLORS.grid} />
              <text x={padL - 6} y={p.top + 8} textAnchor="end" fill={COLORS.text} fontSize="9">{p.label}</text>
              <path d={area} fill={`url(#${p.id})`} />
              <path d={line} fill="none" stroke={p.color} strokeWidth="2" />
            </g>
          )
        })}
      </svg>
      <ChartTip index={hover.index} count={n} padL={padL} padR={padR}
        label={hover.index !== null ? (a[hover.index] || b[hover.index])?.x : undefined}
        lines={[
          { label: labelA, value: hover.index !== null ? fmtCompact(a[hover.index]?.y ?? 0) : '', color: colorA },
          { label: labelB, value: hover.index !== null ? fmtCompact(b[hover.index]?.y ?? 0) : '', color: colorB },
        ]} />
    </div>
  )
}

/** Stacked bars for discrete buckets. */
export function StackedBarChart({ bars, colors, height = 140, gap = 2.5 }: {
  bars: StackedBar[]; colors: Record<string, string>; height?: number; gap?: number
}) {
  const data = bars
  const hover = useHover(data.length, 0, 0)
  if (!data.length) return <EmptyChart />
  const padL = 0, padR = 0, padT = 4, padB = 16
  const h = height, innerW = W - padL - padR, innerH = h - padT - padB
  const keys = Object.keys(colors)
  const totals = data.map(b => b.segments.reduce((s, seg) => s + seg.y, 0))
  const max = maxOf(totals)
  const barW = Math.max(2, innerW / data.length - gap)
  const step = Math.max(1, Math.ceil(data.length / 4))
  const hovered = hover.index !== null ? data[hover.index] : null
  return (
    <div className="nw-chart" style={{ ['--chart-h' as string]: `${h}px` }}>
      <svg viewBox={`0 0 ${W} ${h}`} className="nw-svg" preserveAspectRatio="none" role="img"
        aria-label={`Barras empilhadas, ${data.length} buckets, máximo ${fmtCompact(max)}`}
        onMouseMove={hover.onMove} onMouseLeave={hover.onLeave}>
        {data.map((bar, i) => {
          const bx = padL + (i / data.length) * innerW + gap / 2
          let y = padT + innerH
          return (
            <g key={i}>
              {keys.map(key => {
                const seg = bar.segments.find(s => s.key === key)
                const value = seg?.y || 0
                const bh = (value / max) * innerH
                y -= bh
                if (bh < 0.5) return null
                return <rect key={key} x={bx} y={y} width={barW} height={Math.max(bh, 1)} fill={colors[key] || COLORS.gray} />
              })}
              {totals[i] === 0 && <rect x={bx} y={padT + innerH - 1} width={barW} height="1" fill={COLORS.grid} />}
              {(i % step === 0 || i === data.length - 1) && bar.x && (
                <text x={bx + barW / 2} y={h - 3} textAnchor="middle" fill={COLORS.text} fontSize="9">{(bar.x || '').slice(-10)}</text>
              )}
            </g>
          )
        })}
      </svg>
      <ChartTip index={hover.index} count={data.length} padL={padL} padR={padR}
        label={hovered?.x}
        lines={hovered ? keys.map(key => ({
          label: key, value: fmtCompact(hovered.segments.find(s => s.key === key)?.y || 0), color: colors[key],
        })) : []} />
    </div>
  )
}

export function MiniBarSpark({ values, colors = [COLORS.gray, COLORS.warn, COLORS.fatal] }: {
  values: number[]; colors?: string[]
}) {
  if (!values?.length) return null
  const h = 36, max = maxOf(values), gap = 1.5, barW = Math.max(1.5, 120 / values.length - gap)
  return (
    <svg viewBox={`0 0 120 ${h}`} className="nw-spark" preserveAspectRatio="none" aria-hidden>
      {values.map((v, i) => {
        const bh = Math.max(1, (v / max) * (h - 2))
        return <rect key={i} x={i * (barW + gap)} y={h - bh} width={barW} height={bh} fill={colors[i % colors.length]} />
      })}
    </svg>
  )
}

export function Sparkline({ data, color = COLORS.blue }: { data: number[]; color?: string }) {
  const id = chartId('spark', useId())
  if (!data?.length) return null
  const h = 36, max = maxOf(data)
  const pts = data.map((v, i) => ({ x: data.length === 1 ? 60 : (i / (data.length - 1)) * 120, y: h - 2 - (v / max) * (h - 4) }))
  const line = smoothPath(pts)
  return (
    <svg viewBox={`0 0 120 ${h}`} className="nw-spark" preserveAspectRatio="none" aria-hidden>
      <defs><linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
        <stop offset="0%" stopColor={color} stopOpacity="0.4" /><stop offset="100%" stopColor={color} stopOpacity="0" />
      </linearGradient></defs>
      <path d={`${line} L 120 ${h} L 0 ${h} Z`} fill={`url(#${id})`} />
      <path d={line} fill="none" stroke={color} strokeWidth="1.75" />
    </svg>
  )
}

export function HBarList({ items, nameKey, valueKey }: { items: any[]; nameKey: string; valueKey: string }) {
  if (!items?.length) return <EmptyChart />
  const max = maxOf(items.map(i => Number(i[valueKey]) || 0))
  return (
    <div className="hbar">
      {items.map((it, i) => {
        const v = Number(it[valueKey]) || 0
        return (
          <div key={i} className="hbar-row">
            <span className="meta" style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>{it[nameKey]}</span>
            <div className="hbar-track"><div className="hbar-fill" style={{ width: `${(v / max) * 100}%`, background: PALETTE[i % PALETTE.length] }} /></div>
            <span className="mono">{fmtCompact(v)}</span>
          </div>
        )
      })}
    </div>
  )
}

export function Donut({ items, nameKey, valueKey }: { items: any[]; nameKey: string; valueKey: string }) {
  if (!items?.length) return <EmptyChart />
  const total = items.reduce((s, it) => s + (Number(it[valueKey]) || 0), 0) || 1
  let acc = 0
  const stops = items.map((it, i) => {
    const v = Number(it[valueKey]) || 0
    const start = (acc / total) * 100
    acc += v
    return `${PALETTE[i % PALETTE.length]} ${start}% ${(acc / total) * 100}%`
  }).join(', ')
  return (
    <div className="donut-row">
      <div className="nw-donut" style={{ background: `conic-gradient(${stops})` }} role="img" aria-label={`Distribuição: ${total} no total`}>
        <div className="nw-donut-hole"><strong>{fmtCompact(total)}</strong><span>total</span></div>
      </div>
      <div className="donut-legend">
        {items.map((it, i) => (
          <div key={i} className="legend-item">
            <span className="swatch" style={{ background: PALETTE[i % PALETTE.length] }} />
            <span className="legend-label">{it[nameKey]}</span>
            <strong style={{ marginLeft: 'auto', color: 'var(--ink)' }}>{it[valueKey]}</strong>
          </div>
        ))}
      </div>
    </div>
  )
}

/** Discrete buckets → bars, not a smoothed line. */
export function BarChart({ data, labelKey = 'date', valueKey = 'count', color = COLORS.blue }: {
  data: any[]; labelKey?: string; valueKey?: string; color?: string
}) {
  const bars: StackedBar[] = (data || []).map(d => ({ x: String(d[labelKey] || ''), segments: [{ key: 'value', y: Number(d[valueKey]) || 0 }] }))
  return <StackedBarChart bars={bars} colors={{ value: color }} />
}

export function seriesToCSV(series: SeriesPoint[], _name = 'series') {
  return ['label,value', ...series.map(p => `${JSON.stringify(p.x)},${p.y}`)].join('\n')
}

export function downloadText(filename: string, text: string, mime = 'text/csv') {
  const url = URL.createObjectURL(new Blob([text], { type: mime }))
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  // Revoking in the same task cancels the download in some browsers.
  setTimeout(() => URL.revokeObjectURL(url), 0)
}

export function sevClass(s: string) {
  const x = (s || '').toLowerCase()
  if (['fatal', 'error', 'warning', 'info', 'debug', 'open', 'resolved', 'unhealthy', 'healthy'].includes(x)) return x
  return ''
}

export function issueCode(id: string) {
  const s = (id || '').replace(/-/g, '').slice(0, 5).toUpperCase()
  return s ? `TRC-${s}` : 'TRC-?????'
}
