import { createEffect, createMemo, createResource, createSignal, on, onCleanup, onMount, Show, untrack } from 'solid-js'
import type { Ev, Kind, Level } from '../lib/types'
import { measure, plural, span, stamp } from '../lib/fmt'
import { KIND_ORDER } from '../lib/glyph'
import { AMBER, CYAN, DIM, INK, LEVEL_INK } from '../lib/theme'
import { activeAt, beat, chooseEvent, events, get, inScope, kindCode, kindOn, live, minLevel, now, playhead, rev, selected, setPlayhead, theatreInfo, city } from '../state'
import { Choice, Key } from './bits'
import { timeTicks } from '../lib/ticks'

const RANGES = [[86400, '24 h'], [7 * 86400, '7 d'], [30 * 86400, '30 d'], [365 * 86400, '1 y']] as const
const SPEEDS: Record<number, number> = { 86400: 1800, [7 * 86400]: 4 * 3600, [30 * 86400]: 16 * 3600, [365 * 86400]: 5 * 86400 }
const LANES: Kind[] = KIND_ORDER.filter((k) => k !== 'news')
/** The feed whose record decides how far back each lane can be trusted. */
const RECORD: Partial<Record<Kind, string>> = { quake: 'usgs', tsunami: 'tsu', storm: 'gdacs', flood: 'gdacs', drought: 'gdacs', weather: 'wmo', fire: 'eonet', air: 'aqi', space: 'kp', outage: 'ioda', unrest: 'gdelt', health: 'who', object: 'bolide' }
const GUTTER = 42
const FOOT = 17
const TOP = 3

/** The record keeps every event at its most serious, even after it has eased. */
const worst = (e: Ev) => Math.max(e.level, e.worst?.level ?? 0) as Level

/** Everything that happened, one lane per kind. Drag to replay any moment. */
export function Timeline() {
  let box!: HTMLDivElement, back!: HTMLCanvasElement, front!: HTMLCanvasElement
  const [range, setRange] = createSignal<number>(7 * 86400)
  const [size, setSize] = createSignal({ w: 0, h: 0 })
  const [hover, setHover] = createSignal<{ x: number; y: number } | null>(null)
  const [playing, setPlaying] = createSignal(false)
  const [ink, setInk] = createSignal(false) // lettering has loaded
  const [src] = createResource(() => Math.floor(beat() / 600), () => get<{ since: Record<string, number> }>('/api/sources'))
  const to = () => beat() + range() * 0.025
  const from = () => beat() - range()
  const X = (t: number) => GUTTER + ((t - from()) / (to() - from())) * (size().w - GUTTER - 6)
  const T = (x: number) => from() + ((x - GUTTER) / (size().w - GUTTER - 6)) * (to() - from())
  const laneH = () => (size().h - FOOT - TOP) / LANES.length

  onMount(() => {
    const o = new ResizeObserver(() => setSize({ w: box.clientWidth, h: box.clientHeight }))
    o.observe(box)
    onCleanup(() => o.disconnect())
  })
  const prepare = (c: HTMLCanvasElement) => {
    const r = devicePixelRatio || 1
    const { w, h } = size()
    if (c.width !== Math.round(w * r) || c.height !== Math.round(h * r)) (c.width = Math.round(w * r)), (c.height = Math.round(h * r))
    const g = c.getContext('2d')!
    g.setTransform(r, 0, 0, r, 0, 0)
    g.clearRect(0, 0, w, h)
    g.textBaseline = 'middle'
    return g
  }

  const inRange = createMemo(() => {
    rev()
    theatreInfo()
    city()
    const a = from()
    const l = minLevel()
    const out: Ev[] = []
    for (const e of events.values()) if (e.kind !== 'news' && (e.open || Math.max(e.t0, e.t1) >= a) && e.level >= l && kindOn(e.kind) && inScope(e)) out.push(e)
    return out.sort((x, y) => worst(x) - worst(y))
  })

  createEffect(() => {
    const { w, h } = size()
    if (!w || !h) return
    ink()
    const g = prepare(back)
    const list = inRange()
    const lh = laneH()
    const [a, b] = [from(), to()]
    g.font = `${Math.max(8, Math.min(10, lh - 0.5)).toFixed(1)}px "B612 Mono"`
    void document.fonts.load(g.font).then(() => setInk(true))
    g.translate(0, TOP)
    LANES.forEach((k, i) => {
      const y = i * lh
      if (i) (g.fillStyle = '#111a22'), g.fillRect(GUTTER, y, w, 1)
      g.fillStyle = kindOn(k) ? DIM : '#3a4853'
      g.fillText(kindCode(k), 8, y + lh / 2 + 0.5)
      const start = src.latest?.since[RECORD[k] ?? '']
      if (start && start > a + 3600) { // no record yet: say so instead of showing calm
        g.save()
        g.beginPath()
        g.rect(GUTTER, y + 1, X(start) - GUTTER, lh - 1)
        g.clip()
        g.strokeStyle = '#141e27'
        g.beginPath()
        for (let x = GUTTER - lh; x < X(start); x += 6) g.moveTo(x, y + lh), g.lineTo(x + lh, y)
        g.stroke()
        g.restore()
      }
    })
    g.textAlign = 'center'
    g.font = '10.5px "B612"'
    for (const t of timeTicks(a, b, Math.floor(w / 78))) {
      const x = X(t.t)
      g.fillStyle = '#141e27'
      g.fillRect(x, -TOP, 1, h - FOOT)
      g.fillStyle = DIM
      if (x > GUTTER + 14 && x < w - g.measureText(t.label).width / 2 - 3) g.fillText(t.label, x, h - TOP - FOOT / 2)
    }
    g.textAlign = 'left'
    // Minor events as density, serious ones as individual marks on top.
    const W = Math.ceil((w - GUTTER) / 3)
    const bins = LANES.map(() => new Uint16Array(W))
    for (const e of list) if (worst(e) === 0) {
      const i = Math.floor((X(e.t0) - GUTTER) / 3)
      if (i >= 0 && i < W) bins[LANES.indexOf(e.kind)][i]++
    }
    bins.forEach((bin, i) => {
      const top = Math.max(3, ...bin)
      bin.forEach((n, x) => {
        if (!n) return
        const tall = (0.25 + 0.75 * (Math.log1p(n) / Math.log1p(top))) * (lh - 3)
        g.fillStyle = 'rgba(139,160,176,0.42)'
        g.fillRect(GUTTER + x * 3, (i + 1) * lh - 1 - tall, 2, tall)
      })
    })
    // Below: the most serious thing going on at each moment. Above it: when things began.
    const P = Math.ceil(w - GUTTER)
    const state = LANES.map(() => new Uint8Array(P))
    for (const e of list) {
      if (worst(e) === 0) continue
      const lane = state[LANES.indexOf(e.kind)]
      const a0 = Math.max(0, Math.floor(X(e.t0) - GUTTER)), a1 = Math.min(P - 1, Math.floor(X(e.open ? beat() : Math.max(e.t0, e.t1)) - GUTTER))
      for (let x = a0; x <= a1; x++) if (lane[x] < worst(e)) lane[x] = worst(e)
    }
    const STATE = ['', '#33434f', '#7a5a1c', '#8a2b23']
    state.forEach((lane, i) => {
      for (let x = 0; x < P; ) {
        const l = lane[x]
        let n = x + 1
        while (n < P && lane[n] === l) n++
        if (l) (g.fillStyle = STATE[l]), g.fillRect(GUTTER + x, (i + 1) * lh - 3, n - x, 2)
        x = n
      }
    })
    for (const e of list) {
      if (worst(e) === 0 || X(e.t0) < GUTTER) continue
      const tall = [0, 0.5, 0.72, 0.94][worst(e)] * (lh - 2)
      g.fillStyle = LEVEL_INK[worst(e)]
      g.globalAlpha = worst(e) === 1 ? 0.7 : 1
      g.fillRect(Math.round(X(e.t0)), (LANES.indexOf(e.kind) + 1) * lh - 1 - tall, 2, tall)
    }
    g.globalAlpha = 1
  })

  const under = createMemo<Ev | null>(() => {
    const p = hover()
    if (!p || p.x < GUTTER) return null
    const k = LANES[Math.floor((p.y - TOP) / laneH())]
    let best: Ev | null = null, near = 6
    for (const e of inRange()) {
      if (e.kind !== k) continue
      const d = Math.abs(X(e.t0) - p.x) - e.level
      if (d <= near) (near = d), (best = e)
    }
    return best
  })

  createEffect(() => {
    const { w, h } = size()
    if (!w || !h) return
    const g = prepare(front)
    const line = (t: number, ink: string, wide = 1) => {
      g.fillStyle = ink
      g.fillRect(Math.round(X(t)) - wide / 2, 0, wide, h - FOOT)
    }
    line(beat(), '#4b6070')
    const e = events.get(selected() ?? '')
    if (e && LANES.includes(e.kind) && e.t0 > from()) {
      const y = TOP + LANES.indexOf(e.kind) * laneH()
      g.strokeStyle = CYAN
      g.lineWidth = 1.5
      g.strokeRect(X(e.t0) - 4, y - 0.5, 9, laneH() + 1)
    }
    const u = under()
    if (u) {
      g.strokeStyle = INK
      g.lineWidth = 1
      g.strokeRect(X(u.t0) - 3.5, TOP + LANES.indexOf(u.kind) * laneH() + 0.5, 8, laneH() - 1)
    }
    const p = playhead()
    if (p !== null && p >= from()) {
      line(p, AMBER, 2)
      const x = X(p)
      g.fillStyle = AMBER
      g.beginPath()
      g.moveTo(x - 6, 0), g.lineTo(x + 6, 0), g.lineTo(x, 8)
      g.fill()
    }
    const m = hover()
    if (m && m.x > GUTTER) line(T(m.x), 'rgba(79,220,255,0.4)')
  })

  const scrub = (x: number) => {
    const t = T(Math.max(GUTTER, x))
    setPlayhead(t >= now() - range() * 0.004 ? null : Math.round(t))
  }
  let down: { x: number; moved: boolean } | null = null
  const at = (e: PointerEvent) => {
    const b = front.getBoundingClientRect()
    return { x: e.clientX - b.left, y: e.clientY - b.top }
  }

  createEffect(on(playing, (yes) => {
    if (!yes) return
    if (untrack(live)) setPlayhead(Math.round(from()))
    let last = performance.now()
    const t = setInterval(() => {
      const ms = performance.now()
      const next = (playhead() ?? from()) + ((ms - last) / 1000) * SPEEDS[range()]
      last = ms
      if (next >= now()) (setPlayhead(null), setPlaying(false))
      else setPlayhead(Math.round(next))
    }, 60)
    onCleanup(() => clearInterval(t))
  }))

  return (
    <section class="time" aria-label="Timeline">
      <div class="head">
        <h2>Timeline</h2>
        <span class="dim cut fill">
          <Show when={under()} fallback={
            <Show when={hover() && hover()!.x > GUTTER} fallback={`${plural(inRange().length, 'event')}${city() ? ` near ${city()!.name}` : theatreInfo() ? ` in ${theatreInfo()!.name}` : ' worldwide'}. Drag to go back in time.`}>
              <span class="mono">{stamp(T(hover()!.x), range() > 30 * 86400)}, {span(now() - T(hover()!.x))} ago</span>
            </Show>
          }>
            {(e) => <span><b class={`l${Math.max(1, e().level)}`} style={{ 'font-weight': 400 }}>{e().title}</b>  {[measure(e()), stamp(e().t0, true)].filter(Boolean).join(', ')}</span>}
          </Show>
        </span>
        <Choice<number> label="Time range" value={range()} onPick={setRange} options={RANGES} />
        <Key on={playing()} onPress={() => setPlaying(!playing())}>{playing() ? 'Pause' : 'Play'}</Key>
        <Key disabled={live()} onPress={() => (setPlaying(false), setPlayhead(null))}>Live</Key>
      </div>
      <div class="lanes" ref={box}>
        <canvas ref={back} />
        <canvas ref={front} tabindex="0" role="slider" aria-label="Moment shown" aria-valuemin={from()} aria-valuemax={now()} aria-valuenow={playhead() ?? now()} aria-valuetext={live() ? 'Live' : stamp(playhead()!, true)}
          onPointerDown={(e) => { front.setPointerCapture(e.pointerId); down = { x: at(e).x, moved: false }; setPlaying(false) }}
          onPointerMove={(e) => {
            const p = at(e)
            if (down && (down.moved || Math.abs(p.x - down.x) > 3)) (down.moved = true), scrub(p.x)
            setHover(p)
          }}
          onPointerUp={(e) => {
            const u = under()
            if (down && !down.moved) {
              if (u) {
                chooseEvent(u.id)
                if (!activeAt(u, playhead() ?? now())) setPlayhead(u.t0 + 60)
              } else if (at(e).x > GUTTER) scrub(at(e).x)
            }
            down = null
          }}
          onPointerCancel={() => (down = null)}
          onPointerLeave={() => !down && setHover(null)}
          onKeyDown={(e) => {
            const step = range() / (e.shiftKey ? 14 : 168)
            if (e.key === 'ArrowLeft') setPlayhead(Math.round((playhead() ?? now()) - step))
            else if (e.key === 'ArrowRight') setPlayhead((p) => (p === null || p + step >= now() ? null : Math.round(p + step)))
            else if (e.key === 'End') setPlayhead(null)
            else return
            e.preventDefault()
          }}
        />
      </div>
    </section>
  )
}
