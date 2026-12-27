import { createMemo, createSignal, For, Show, type JSX } from 'solid-js'
import { num, stamp, utcDay } from '../lib/fmt'
import { CYAN, INK } from '../lib/theme'
import { niceTicks, stretches, timeTicks } from '../lib/ticks'
import { useWidth } from './bits'

export type Pt = [number, number]
export interface Track { name: string; pts: Pt[]; ink?: string; area?: boolean; step?: boolean; dash?: boolean }
export interface Ref { v: number; label: string; ink?: string }

const HOUR = 3600, DAY = 86400

/**
 * Measurements over time. The value under the pointer, or the latest one,
 * reads out in the caption, and every chart can turn into its own table.
 */
export function TimeChart(p: {
  title: string; unit?: string; tracks: Track[]; from: number; to: number
  min?: number; max?: number; log?: boolean; height?: number; refs?: Ref[]
  fmt?: (v: number) => string; yfmt?: (v: number) => string; split?: number; note?: string
  /** Seconds without a measurement that break the line. */
  gap?: number
}) {
  const [w, ref] = useWidth()
  const [at, setAt] = createSignal<number | null>(null)
  const [table, setTable] = createSignal(false)
  const H = () => p.height ?? 96
  const L = 34, B = 16, R = 4, TOP = 5
  const fmt = (v: number) => (p.fmt ?? ((x: number) => num(x, Math.abs(x) < 10 ? 1 : 0)))(v)
  // The edges follow the clock in steps of less than a pixel, or everything here would be drawn again every few seconds.
  const grain = createMemo(() => Math.max(1, Math.round((p.to - p.from) / 1500)))
  const from = createMemo(() => Math.floor(p.from / grain()) * grain())
  const to = createMemo(() => Math.ceil(p.to / grain()) * grain())
  const range = createMemo<[number, number]>(() => {
    const all = p.tracks.flatMap((t) => t.pts.filter((x) => x[0] >= from() && x[0] <= to()).map((x) => x[1]))
    for (const r of p.refs ?? []) if (p.min === undefined && p.max === undefined) all.push(r.v)
    let lo = p.min ?? Math.min(...all), hi = p.max ?? Math.max(...all)
    if (!Number.isFinite(lo) || !Number.isFinite(hi)) return [0, 1]
    if (p.max !== undefined) hi = Math.max(hi, ...all)
    if (p.min !== undefined) lo = Math.min(lo, ...all)
    if (p.log) return [Math.log10(lo), Math.log10(hi)]
    const pad = (hi - lo) * 0.08 || Math.abs(hi) * 0.1 || 1
    return [p.min === undefined ? lo - pad : lo, p.max === undefined ? hi + pad : hi]
  })
  const empty = createMemo(() => !p.tracks.some((t) => t.pts.some((q) => q[0] >= from() && q[0] <= to())))
  const x = (t: number) => L + ((t - from()) / (to() - from())) * (w() - L - R)
  const y = (v: number) => {
    const [lo, hi] = range()
    return TOP + (1 - ((p.log ? Math.log10(Math.max(v, 1e-12)) : v) - lo) / (hi - lo)) * (H() - B - TOP)
  }
  const yt = createMemo(() => {
    const [lo, hi] = range()
    if (p.log) return Array.from({ length: Math.floor(hi) - Math.ceil(lo) + 1 }, (_, i) => 10 ** (Math.ceil(lo) + i))
    return niceTicks(lo, hi, H() > 130 ? 5 : H() > 80 ? 4 : 3)
  })
  /** One path for every unbroken stretch, down to the floor and closed if it is to be shaded. A lone measurement becomes a dot. */
  const path = (t: Track, shade = false) => stretches(
    t.pts.filter((q) => q[0] >= from() && q[0] <= to() && Number.isFinite(q[1])),
    p.gap ?? Math.max(3 * HOUR, (to() - from()) / 40),
  ).map((run) => {
    const at = run.map((q) => [x(q[0]).toFixed(1), y(q[1]).toFixed(1)])
    const line = at.map(([X, Y], i) => (!i ? `M${X} ${Y}` : t.step ? `H${X}V${Y}` : `L${X} ${Y}`)).join('')
    return shade ? `${line}V${H() - B}H${at[0][0]}Z` : run.length > 1 ? line : `${line}h0`
  }).join('')
  /** Whether data runs through the spot where a reference line's label would sit. */
  const crowded = (v: number) => p.tracks.some((t) => t.pts.some((q) => q[0] > to() - (to() - from()) * 0.3 && q[0] <= to() && Math.abs(y(q[1]) - y(v) + 6) < 9))
  const nearest = (t: Track, when: number): Pt | null => {
    let best: Pt | null = null
    for (const q of t.pts) if (!best || Math.abs(q[0] - when) < Math.abs(best[0] - when)) best = q
    return best
  }
  const point = (t: Track): Pt | null => {
    const a = at()
    return a === null ? (t.pts.findLast((q) => q[0] <= Math.max(p.split ?? to(), from())) ?? null) : nearest(t, a)
  }
  const readout = () => {
    const l = p.tracks.map((t) => ({ t, q: point(t) })).filter((e) => e.q)
    if (!l.length) return ''
    const when = at() === null ? '' : `${moment(l[0].q![0])}  `
    return when + l.map((e) => `${p.tracks.length > 1 ? e.t.name + ' ' : ''}${fmt(e.q![1])}`).join('  ') + (p.unit ? ` ${p.unit}` : '')
  }
  const moment = (t: number) => (to() - from() > 400 * DAY ? utcDay(t, true).replace(/^\d+ /, '') : stamp(t))
  const move = (e: PointerEvent) => {
    const b = (e.currentTarget as Element).getBoundingClientRect()
    setAt(Math.max(from(), Math.min(to(), from() + ((e.clientX - b.left - L) / (b.width - L - R)) * (to() - from()))))
  }
  return (
    <figure class="chart" ref={ref}>
      <figcaption class="cap">
        <h3>{p.title}</h3>
        <span class="end">
          <span class="read">
            <Show when={p.tracks.length > 1} fallback={readout()}>
              <Show when={at() !== null}><span class="dim">{moment(at()!)}</span></Show>
              <span class="legend"><For each={p.tracks}>{(t) => <span><i style={{ color: t.ink ?? INK }} />{t.name} {point(t) ? fmt(point(t)![1]) : '–'}</span>}</For><span>{p.unit}</span></span>
            </Show>
          </span>
          <button class="swap" onClick={() => setTable(!table())} aria-label={table() ? 'Show the chart' : 'Show the numbers'}>{table() ? 'Chart' : 'Table'}</button>
        </span>
      </figcaption>
      <Show when={!table()} fallback={<Numbers tracks={p.tracks} fmt={fmt} unit={p.unit} when={moment} />}>
        <svg height={H()} onPointerMove={move} onPointerLeave={() => setAt(null)} role="img" aria-label={`${p.title}: ${readout()}`}>
          <For each={yt()}>{(v) => (
            <g>
              <line x1={L} x2={w() - R} y1={y(v)} y2={y(v)} stroke="var(--grid)" />
              <text x={L - 5} y={y(v) + 3} text-anchor="end">{(p.yfmt ?? short)(v)}</text>
            </g>
          )}</For>
          <For each={timeTicks(from(), to(), Math.max(2, Math.floor(w() / 74)))}>{(t) => (
            <g>
              <line x1={x(t.t)} x2={x(t.t)} y1={H() - B} y2={H() - B + 3} stroke="var(--edge)" />
              <text x={x(t.t)} y={H() - 3} text-anchor={x(t.t) > w() - 24 ? 'end' : x(t.t) < L + 14 ? 'start' : 'middle'}>{t.label}</text>
            </g>
          )}</For>
          <Show when={empty()}><text x={(L + w() - R) / 2} y={(H() - B + TOP) / 2 + 3} text-anchor="middle">no data for this time</text></Show>
          <For each={empty() ? [] : p.refs}>{(r) => (
            <Show when={y(r.v) >= TOP - 1 && y(r.v) <= H() - B + 1}>
              <line x1={L} x2={w() - R} y1={y(r.v)} y2={y(r.v)} stroke={r.ink ?? 'var(--faint)'} stroke-dasharray="3 3" opacity="0.7" />
              <text x={crowded(r.v) ? L + 3 : w() - R} y={y(r.v) - 3} text-anchor={crowded(r.v) ? 'start' : 'end'}>{r.label}</text>
            </Show>
          )}</For>
          <For each={p.tracks}>{(t) => (
            <g>
              <Show when={t.area}><path d={path(t, true)} fill={t.ink ?? INK} opacity="0.12" /></Show>
              <path d={path(t)} fill="none" stroke={t.ink ?? INK} stroke-width={1.6} stroke-dasharray={t.dash ? '4 3' : undefined} stroke-linecap={t.dash ? undefined : 'round'} stroke-linejoin="round" />
            </g>
          )}</For>
          <Show when={p.split !== undefined && p.split > from() && p.split < to()}>
            <line x1={x(p.split!)} x2={x(p.split!)} y1={TOP} y2={H() - B} stroke="var(--dim)" />
            <text x={x(p.split!) + 4} y={TOP + 8}>now</text>
          </Show>
          <Show when={at() !== null}>
            <line x1={x(at()!)} x2={x(at()!)} y1={TOP} y2={H() - B} stroke={CYAN} opacity="0.7" />
            <For each={p.tracks}>{(t) => <Show when={nearest(t, at()!)}>{(q) => <circle cx={x(q()[0])} cy={y(q()[1])} r="3.5" fill={t.ink ?? INK} stroke="var(--glass)" stroke-width="1.5" />}</Show>}</For>
          </Show>
          <rect x={L} y="0" width={Math.max(0, w() - L)} height={H()} fill="transparent" />
        </svg>
      </Show>
      <Show when={p.note}><p class="note" style={{ 'font-size': '10px' }}>{p.note}</p></Show>
    </figure>
  )
}
const short = (v: number) => (Math.abs(v) >= 1e6 ? `${+(v / 1e6).toPrecision(3)}M` : Math.abs(v) >= 1e4 ? `${+(v / 1e3).toPrecision(3)}K` : String(+v.toPrecision(4)))

function Numbers(p: { tracks: Track[]; fmt: (v: number) => string; unit?: string; when: (t: number) => string }) {
  const rows = () => {
    const by = new Map<number, (number | null)[]>()
    p.tracks.forEach((t, i) => t.pts.forEach(([a, v]) => (by.get(a) ?? by.set(a, p.tracks.map(() => null)).get(a)!)[i] = v))
    return [...by].sort((a, b) => b[0] - a[0]).slice(0, 400)
  }
  return (
    <div class="tab">
      <table class="rows">
        <thead><tr><th>Time (UTC)</th><For each={p.tracks}>{(t) => <th class="n">{t.name}{p.unit ? `, ${p.unit}` : ''}</th>}</For></tr></thead>
        <tbody><For each={rows()}>{([t, v]) => <tr><td class="mono">{p.when(t).replace(' UTC', '')}</td><For each={v}>{(x) => <td class="n">{x === null ? '–' : p.fmt(x)}</td>}</For></tr>}</For></tbody>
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
  // Bars are worked out again whenever the clock ticks, but drawn again only if one of them differs.
  const bars = createMemo(() => p.bars, [], { equals: (a, b) => a.length === b.length && a.every((x, i) => x.name === b[i].name && x.v === b[i].v && x.ink === b[i].ink && x.label === b[i].label && x.hollow === b[i].hollow) })
  const max = createMemo(() => p.max ?? (Math.max(0, ...bars().map((b) => b.v), ...(p.refs ?? []).map((r) => r.v)) || 1) * 1.06)
  const y = (v: number) => TOP + (1 - v / max()) * (H() - B - TOP)
  const slot = () => (w() - L) / Math.max(1, bars().length)
  const wide = () => Math.max(1, Math.min(34, slot() - 2))
  const every = () => Math.ceil(46 / slot())
  const read = () => {
    const i = at()
    return i === null || !bars()[i] ? (p.read ?? '') : `${bars()[i].name}  ${fmt(bars()[i].v)}${p.unit ? ' ' + p.unit : ''}`
  }
  return (
    <figure class="chart" ref={ref}>
      <figcaption class="cap">
        <h3>{p.title}</h3>{p.children}
        <span class="end">
          <span class="read">{read()}</span>
          <button class="swap" onClick={() => setTable(!table())} aria-label={table() ? 'Show the chart' : 'Show the numbers'}>{table() ? 'Chart' : 'Table'}</button>
        </span>
      </figcaption>
      <Show when={!table()} fallback={
        <div class="tab"><table class="rows"><tbody><For each={bars()}>{(b) => <tr><td>{b.name}</td><td class="n fit">{fmt(b.v)}{p.unit ? ' ' + p.unit : ''}</td></tr>}</For></tbody></table></div>
      }>
        <svg height={H()} role="img" aria-label={`${p.title}. ${p.read ?? ''}`} onPointerLeave={() => setAt(null)}
          onPointerMove={(e) => setAt(Math.max(0, Math.min(bars().length - 1, Math.floor((e.clientX - e.currentTarget.getBoundingClientRect().left - L) / slot()))))}
          onClick={() => at() !== null && p.onPick?.(at()!)}>
          <For each={niceTicks(0, max(), 3)}>{(v) => (
            <g><line x1={L} x2={w()} y1={y(v)} y2={y(v)} stroke="var(--grid)" /><text x={L - 5} y={y(v) + 3} text-anchor="end">{short(v)}</text></g>
          )}</For>
          <For each={bars()}>{(b, i) => (
            <g opacity={at() === null || at() === i() ? 1 : 0.55}>
              <rect x={L + (i() + 0.5) * slot() - wide() / 2} width={wide()} y={y(b.v)} height={Math.max(b.v > 0 ? 1.5 : 0, H() - B - y(b.v))} rx={slot() > 8 ? 1.5 : 0}
                fill={b.hollow ? 'none' : (b.ink ?? 'var(--dim)')} stroke={b.hollow ? (b.ink ?? 'var(--dim)') : 'none'} stroke-dasharray={b.hollow ? '2 2' : undefined} />
              <Show when={i() % every() === 0}><text x={L + (i() + 0.5) * slot()} y={H() - 3} text-anchor="middle">{b.label ?? b.name}</text></Show>
            </g>
          )}</For>
          <For each={p.refs}>{(r) => <g><line x1={L} x2={w()} y1={y(r.v)} y2={y(r.v)} stroke={r.ink ?? 'var(--faint)'} stroke-dasharray="3 3" /><text x={w()} y={y(r.v) - 3} text-anchor="end">{r.label}</text></g>}</For>
          <rect x={L} width={Math.max(0, w() - L)} height={H()} fill="transparent" />
        </svg>
      </Show>
    </figure>
  )
}

/** A bare trend line for tight places, with its numbers beside it. Where more than `gap` seconds are missing it breaks off. */
export function Spark(p: { pts: Pt[]; width: number; height: number; ink?: string; zero?: boolean; log?: boolean; gap?: number }) {
  const d = createMemo(() => {
    const v = p.pts.map((q) => (p.log ? Math.log10(Math.max(q[1], 1e-9)) : q[1]))
    if (v.length < 2) return { line: '', zero: null as number | null }
    let lo = Math.min(...v), hi = Math.max(...v)
    if (p.zero) (lo = Math.min(lo, 0)), (hi = Math.max(hi, 0))
    if (hi - lo < 1e-9) (lo -= 1), (hi += 1)
    const t0 = p.pts[0][0], t1 = p.pts[p.pts.length - 1][0]
    const Y = (x: number) => 1.5 + (1 - (x - lo) / (hi - lo)) * (p.height - 3)
    return { line: v.map((x, i) => `${i && !(p.gap && p.pts[i][0] - p.pts[i - 1][0] > p.gap) ? 'L' : 'M'}${(((p.pts[i][0] - t0) / (t1 - t0 || 1)) * p.width).toFixed(1)} ${Y(x).toFixed(1)}`).join(''), zero: p.zero ? Y(0) : null }
  })
  return (
    <svg width={p.width} height={p.height} aria-hidden="true">
      <Show when={d().zero !== null}><line x1="0" x2={p.width} y1={d().zero!} y2={d().zero!} stroke="var(--edge)" /></Show>
      <path d={d().line} fill="none" stroke={p.ink ?? 'var(--dim)'} stroke-width="1.3" stroke-linejoin="round" />
    </svg>
  )
}
