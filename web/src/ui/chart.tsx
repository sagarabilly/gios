import { createMemo, createSignal, For, Show, type JSX } from 'solid-js'
import { num, stamp, utc, utcDay } from '../lib/fmt'
import { CYAN, INK } from '../lib/theme'
import { useWidth } from './bits'

export type Pt = [number, number]
export interface Track { name: string; pts: Pt[]; ink?: string; area?: boolean; step?: boolean; dash?: boolean }
export interface Ref { v: number; label: string; ink?: string }

const HOUR = 3600, DAY = 86400

export function timeTicks(from: number, to: number, most: number): { t: number; label: string }[] {
  const steps = [HOUR, 2 * HOUR, 3 * HOUR, 6 * HOUR, 12 * HOUR, DAY, 2 * DAY, 5 * DAY, 7 * DAY, 14 * DAY]
  const step = steps.find((s) => (to - from) / s <= most)
  const out: { t: number; label: string }[] = []
  if (!step) {
    const d = new Date(from * 1000)
    d.setUTCDate(1)
    d.setUTCHours(0, 0, 0, 0)
    const jump = Math.ceil((to - from) / DAY / 30.4 / most)
    for (let m = d.getUTCMonth() + 1; ; m += jump) {
      const t = Date.UTC(d.getUTCFullYear(), m, 1) / 1000
      if (t > to) return out
      if (t >= from) out.push({ t, label: utcDay(t).split(' ')[1] })
    }
  }
  for (let t = Math.ceil(from / step) * step; t <= to; t += step) out.push({ t, label: t % DAY === 0 ? utcDay(t) : utc(t) })
  return out
}
export function niceTicks(lo: number, hi: number, most: number): number[] {
  const raw = (hi - lo) / most || 1
  const mag = 10 ** Math.floor(Math.log10(raw))
  const step = [1, 2, 2.5, 5, 10].map((k) => k * mag).find((s) => (hi - lo) / s <= most) ?? mag * 10
  const out = []
  for (let v = Math.ceil(lo / step - 1e-9) * step; v <= hi + step * 1e-6; v += step) out.push(+v.toPrecision(12))
  return out
}

/**
 * Measurements over time. The value under the pointer, or the latest one,
 * reads out in the caption, and every chart can turn into its own table.
 */
export function TimeChart(p: {
  title: string; unit?: string; tracks: Track[]; from: number; to: number
  min?: number; max?: number; log?: boolean; height?: number; refs?: Ref[]
  fmt?: (v: number) => string; yfmt?: (v: number) => string; split?: number; note?: string
}) {
  const [w, ref] = useWidth()
  const [at, setAt] = createSignal<number | null>(null)
  const [table, setTable] = createSignal(false)
  const H = () => p.height ?? 96
  const L = 34, B = 16, R = 4, TOP = 5
  const fmt = (v: number) => (p.fmt ?? ((x: number) => num(x, Math.abs(x) < 10 ? 1 : 0)))(v)
  const range = createMemo<[number, number]>(() => {
    const all = p.tracks.flatMap((t) => t.pts.filter((x) => x[0] >= p.from && x[0] <= p.to).map((x) => x[1]))
    for (const r of p.refs ?? []) if (p.min === undefined && p.max === undefined) all.push(r.v)
    let lo = p.min ?? Math.min(...all), hi = p.max ?? Math.max(...all)
    if (!Number.isFinite(lo) || !Number.isFinite(hi)) return [0, 1]
    if (p.max !== undefined) hi = Math.max(hi, ...all)
    if (p.min !== undefined) lo = Math.min(lo, ...all)
    if (p.log) return [Math.log10(lo), Math.log10(hi)]
    const pad = (hi - lo) * 0.08 || Math.abs(hi) * 0.1 || 1
    return [p.min === undefined ? lo - pad : lo, p.max === undefined ? hi + pad : hi]
  })
  const empty = createMemo(() => !p.tracks.some((t) => t.pts.some((q) => q[0] >= p.from && q[0] <= p.to)))
  const x = (t: number) => L + ((t - p.from) / (p.to - p.from)) * (w() - L - R)
  const y = (v: number) => {
    const [lo, hi] = range()
    return TOP + (1 - ((p.log ? Math.log10(Math.max(v, 1e-12)) : v) - lo) / (hi - lo)) * (H() - B - TOP)
  }
  const yt = createMemo(() => {
    const [lo, hi] = range()
    if (p.log) return Array.from({ length: Math.floor(hi) - Math.ceil(lo) + 1 }, (_, i) => 10 ** (Math.ceil(lo) + i))
    return niceTicks(lo, hi, H() > 130 ? 5 : H() > 80 ? 4 : 3)
  })
  const path = (t: Track) => {
    let d = ''
    let prev: Pt | null = null
    const gap = Math.max(3 * HOUR, (p.to - p.from) / 40)
    for (const q of t.pts) {
      if (q[0] < p.from || q[0] > p.to || !Number.isFinite(q[1])) continue
      const X = x(q[0]).toFixed(1), Y = y(q[1]).toFixed(1)
      d += !prev || q[0] - prev[0] > gap ? `M${X} ${Y}` : t.step ? `H${X}V${Y}` : `L${X} ${Y}`
      prev = q
    }
    return d
  }
  /** Whether data runs through the spot where a reference line's label would sit. */
  const crowded = (v: number) => p.tracks.some((t) => t.pts.some((q) => q[0] > p.to - (p.to - p.from) * 0.3 && q[0] <= p.to && Math.abs(y(q[1]) - y(v) + 6) < 9))
  const nearest = (t: Track, when: number): Pt | null => {
    let best: Pt | null = null
    for (const q of t.pts) if (!best || Math.abs(q[0] - when) < Math.abs(best[0] - when)) best = q
    return best
  }
  const point = (t: Track): Pt | null => {
    const a = at()
    return a === null ? (t.pts.findLast((q) => q[0] <= Math.max(p.split ?? p.to, p.from)) ?? null) : nearest(t, a)
  }
  const readout = () => {
    const l = p.tracks.map((t) => ({ t, q: point(t) })).filter((e) => e.q)
    if (!l.length) return ''
    const when = at() === null ? '' : `${stamp(l[0].q![0])}  `
    return when + l.map((e) => `${p.tracks.length > 1 ? e.t.name + ' ' : ''}${fmt(e.q![1])}`).join('  ') + (p.unit ? ` ${p.unit}` : '')
  }
  const move = (e: PointerEvent) => {
    const b = (e.currentTarget as Element).getBoundingClientRect()
    setAt(Math.max(p.from, Math.min(p.to, p.from + ((e.clientX - b.left - L) / (b.width - L - R)) * (p.to - p.from))))
  }
  return (
    <figure class="chart" ref={ref}>
      <figcaption class="cap">
        <h3>{p.title}</h3>
        <span class="read">
          <Show when={p.tracks.length > 1} fallback={readout()}>
            <Show when={at() !== null}><span class="dim">{stamp(at()!)}</span></Show>
            <span class="legend"><For each={p.tracks}>{(t) => <span><i style={{ color: t.ink ?? INK }} />{t.name} {point(t) ? fmt(point(t)![1]) : '–'}</span>}</For><span>{p.unit}</span></span>
          </Show>
        </span>
        <button class="swap" onClick={() => setTable(!table())} aria-label={table() ? 'Show the chart' : 'Show the numbers'}>{table() ? 'Chart' : 'Table'}</button>
      </figcaption>
      <Show when={!table()} fallback={<Numbers tracks={p.tracks} fmt={fmt} unit={p.unit} />}>
        <svg height={H()} onPointerMove={move} onPointerLeave={() => setAt(null)} role="img" aria-label={`${p.title}: ${readout()}`}>
          <For each={yt()}>{(v) => (
            <g>
              <line x1={L} x2={w() - R} y1={y(v)} y2={y(v)} stroke="#17222c" />
              <text x={L - 5} y={y(v) + 3} text-anchor="end">{(p.yfmt ?? short)(v)}</text>
            </g>
          )}</For>
          <For each={timeTicks(p.from, p.to, Math.max(2, Math.floor(w() / 74)))}>{(t) => (
            <g>
              <line x1={x(t.t)} x2={x(t.t)} y1={H() - B} y2={H() - B + 3} stroke="#2a3b49" />
              <text x={x(t.t)} y={H() - 3} text-anchor={x(t.t) > w() - 24 ? 'end' : x(t.t) < L + 14 ? 'start' : 'middle'}>{t.label}</text>
            </g>
          )}</For>
          <Show when={empty()}><text x={(L + w() - R) / 2} y={(H() - B + TOP) / 2 + 3} text-anchor="middle">no data for this time</text></Show>
          <For each={empty() ? [] : p.refs}>{(r) => (
            <Show when={y(r.v) >= TOP - 1 && y(r.v) <= H() - B + 1}>
              <line x1={L} x2={w() - R} y1={y(r.v)} y2={y(r.v)} stroke={r.ink ?? '#6f8494'} stroke-dasharray="3 3" opacity="0.7" />
              <text x={crowded(r.v) ? L + 3 : w() - R} y={y(r.v) - 3} text-anchor={crowded(r.v) ? 'start' : 'end'}>{r.label}</text>
            </Show>
          )}</For>
          <For each={p.tracks}>{(t) => (
            <g>
              <Show when={t.area}><path d={`${path(t)}V${H() - B}H${x(t.pts.find((q) => q[0] >= p.from)?.[0] ?? p.from)}Z`} fill={t.ink ?? INK} opacity="0.12" /></Show>
              <path d={path(t)} fill="none" stroke={t.ink ?? INK} stroke-width={1.6} stroke-dasharray={t.dash ? '4 3' : undefined} stroke-linejoin="round" />
            </g>
          )}</For>
          <Show when={p.split !== undefined && p.split > p.from && p.split < p.to}>
            <line x1={x(p.split!)} x2={x(p.split!)} y1={TOP} y2={H() - B} stroke="#8ba0b0" />
            <text x={x(p.split!) + 4} y={TOP + 8}>now</text>
          </Show>
          <Show when={at() !== null}>
            <line x1={x(at()!)} x2={x(at()!)} y1={TOP} y2={H() - B} stroke={CYAN} opacity="0.7" />
            <For each={p.tracks}>{(t) => <Show when={nearest(t, at()!)}>{(q) => <circle cx={x(q()[0])} cy={y(q()[1])} r="3.5" fill={t.ink ?? INK} stroke="#070c11" stroke-width="1.5" />}</Show>}</For>
          </Show>
          <rect x={L} y="0" width={Math.max(0, w() - L)} height={H()} fill="transparent" />
        </svg>
      </Show>
      <Show when={p.note}><p class="note" style={{ 'font-size': '11px' }}>{p.note}</p></Show>
    </figure>
  )
}
const short = (v: number) => (Math.abs(v) >= 1e6 ? `${+(v / 1e6).toPrecision(3)}M` : Math.abs(v) >= 1e4 ? `${+(v / 1e3).toPrecision(3)}K` : String(+v.toPrecision(4)))

function Numbers(p: { tracks: Track[]; fmt: (v: number) => string; unit?: string }) {
  const rows = () => {
    const by = new Map<number, (number | null)[]>()
    p.tracks.forEach((t, i) => t.pts.forEach(([a, v]) => (by.get(a) ?? by.set(a, p.tracks.map(() => null)).get(a)!)[i] = v))
    return [...by].sort((a, b) => b[0] - a[0]).slice(0, 400)
  }
  return (
    <div class="tab">
      <table class="rows">
        <thead><tr><th>Time (UTC)</th><For each={p.tracks}>{(t) => <th class="n">{t.name}{p.unit ? `, ${p.unit}` : ''}</th>}</For></tr></thead>
        <tbody><For each={rows()}>{([t, v]) => <tr><td class="mono">{stamp(t).replace(' UTC', '')}</td><For each={v}>{(x) => <td class="n">{x === null ? '–' : p.fmt(x)}</td>}</For></tr>}</For></tbody>
      </table>
    </div>
  )
}

/** Amounts by category or by time slot. The reading follows the pointer. */
export function BarChart(p: {
  title: string; unit?: string; height?: number; max?: number
  bars: { name: string; v: number; ink?: string; label?: string; hollow?: boolean }[]
  refs?: Ref[]; fmt?: (v: number) => string; read?: string; onPick?: (i: number) => void; children?: JSX.Element
}) {
  const [w, ref] = useWidth()
  const [at, setAt] = createSignal<number | null>(null)
  const [table, setTable] = createSignal(false)
  const L = 34, B = 16, TOP = 6
  const H = () => p.height ?? 96
  const fmt = (v: number) => (p.fmt ?? ((x: number) => num(x)))(v)
  const max = createMemo(() => p.max ?? (Math.max(0, ...p.bars.map((b) => b.v), ...(p.refs ?? []).map((r) => r.v)) || 1) * 1.06)
  const y = (v: number) => TOP + (1 - v / max()) * (H() - B - TOP)
  const slot = () => (w() - L) / Math.max(1, p.bars.length)
  const wide = () => Math.max(1, Math.min(34, slot() - 2))
  const every = () => Math.ceil(46 / slot())
  const read = () => {
    const i = at()
    return i === null || !p.bars[i] ? (p.read ?? '') : `${p.bars[i].name}  ${fmt(p.bars[i].v)}${p.unit ? ' ' + p.unit : ''}`
  }
  return (
    <figure class="chart" ref={ref}>
      <figcaption class="cap">
        <h3>{p.title}</h3>{p.children}
        <span class="read">{read()}</span>
        <button class="swap" onClick={() => setTable(!table())} aria-label={table() ? 'Show the chart' : 'Show the numbers'}>{table() ? 'Chart' : 'Table'}</button>
      </figcaption>
      <Show when={!table()} fallback={
        <div class="tab"><table class="rows"><tbody><For each={p.bars}>{(b) => <tr><td>{b.name}</td><td class="n fit">{fmt(b.v)}{p.unit ? ' ' + p.unit : ''}</td></tr>}</For></tbody></table></div>
      }>
        <svg height={H()} role="img" aria-label={`${p.title}. ${p.read ?? ''}`} onPointerLeave={() => setAt(null)}
          onPointerMove={(e) => setAt(Math.max(0, Math.min(p.bars.length - 1, Math.floor((e.clientX - e.currentTarget.getBoundingClientRect().left - L) / slot()))))}
          onClick={() => at() !== null && p.onPick?.(at()!)}>
          <For each={niceTicks(0, max(), 3)}>{(v) => (
            <g><line x1={L} x2={w()} y1={y(v)} y2={y(v)} stroke="#17222c" /><text x={L - 5} y={y(v) + 3} text-anchor="end">{short(v)}</text></g>
          )}</For>
          <For each={p.bars}>{(b, i) => (
            <g opacity={at() === null || at() === i() ? 1 : 0.55}>
              <rect x={L + (i() + 0.5) * slot() - wide() / 2} width={wide()} y={y(b.v)} height={Math.max(b.v > 0 ? 1.5 : 0, H() - B - y(b.v))} rx={slot() > 8 ? 1.5 : 0}
                fill={b.hollow ? 'none' : (b.ink ?? '#8ba0b0')} stroke={b.hollow ? (b.ink ?? '#8ba0b0') : 'none'} stroke-dasharray={b.hollow ? '2 2' : undefined} />
              <Show when={i() % every() === 0}><text x={L + (i() + 0.5) * slot()} y={H() - 3} text-anchor="middle">{b.label ?? b.name}</text></Show>
            </g>
          )}</For>
          <For each={p.refs}>{(r) => <g><line x1={L} x2={w()} y1={y(r.v)} y2={y(r.v)} stroke={r.ink ?? '#6f8494'} stroke-dasharray="3 3" /><text x={w()} y={y(r.v) - 3} text-anchor="end">{r.label}</text></g>}</For>
          <rect x={L} width={Math.max(0, w() - L)} height={H()} fill="transparent" />
        </svg>
      </Show>
    </figure>
  )
}

/** A bare trend line for tight places. Its numbers are always shown beside it. */
export function Spark(p: { pts: Pt[]; width: number; height: number; ink?: string; zero?: boolean; log?: boolean }) {
  const d = createMemo(() => {
    const v = p.pts.map((q) => (p.log ? Math.log10(Math.max(q[1], 1e-9)) : q[1]))
    if (v.length < 2) return { line: '', zero: null as number | null }
    let lo = Math.min(...v), hi = Math.max(...v)
    if (p.zero) (lo = Math.min(lo, 0)), (hi = Math.max(hi, 0))
    if (hi - lo < 1e-9) (lo -= 1), (hi += 1)
    const t0 = p.pts[0][0], t1 = p.pts[p.pts.length - 1][0]
    const Y = (x: number) => 1.5 + (1 - (x - lo) / (hi - lo)) * (p.height - 3)
    return { line: v.map((x, i) => `${i ? 'L' : 'M'}${(((p.pts[i][0] - t0) / (t1 - t0 || 1)) * p.width).toFixed(1)} ${Y(x).toFixed(1)}`).join(''), zero: p.zero ? Y(0) : null }
  })
  return (
    <svg width={p.width} height={p.height} aria-hidden="true">
      <Show when={d().zero !== null}><line x1="0" x2={p.width} y1={d().zero!} y2={d().zero!} stroke="#2a3b49" /></Show>
      <path d={d().line} fill="none" stroke={p.ink ?? '#8ba0b0'} stroke-width="1.3" stroke-linejoin="round" />
    </svg>
  )
}
