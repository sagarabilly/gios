import { createMemo, createSignal, For, Show } from 'solid-js'
import type { Camera, Ev, Peak } from '../lib/types'
import { ago, num, plural, stamp, the, utcDay } from '../lib/fmt'
import { gutenberg, type Law } from '../lib/law'
import { INK, LEVEL_INK, MAGENTA } from '../lib/theme'
import { beat, chooseEvent, city, data, events, inScope, none, now, place, rev, selected, theatre } from '../state'
import { BarChart } from '../ui/chart'
import { Badge, Choice, useWidth } from '../ui/bits'
import { lookAt } from '../ui/Scope'
import { SOURCE } from './Evidence'
import { Cams, inTheDark } from './Closer'

const RANGES = [[1, '24 h'], [7, '7 d'], [30, '30 d'], [365, '1 y']] as const

/** Earthquakes, tsunami bulletins and restless volcanoes. */
export function Seismic() {
  const [days, setDays] = createSignal<number>(7)
  const all = createMemo(() => {
    rev()
    theatre()
    city()
    return [...events.values()].filter((e) => e.kind === 'quake' && inScope(e)).sort((a, b) => b.t0 - a.t0)
  })
  const list = createMemo(() => all().filter((e) => e.t0 > beat() - days() * 86400))
  // Only magnitude 4.5 and up is complete worldwide over the whole year.
  const big = createMemo(() => list().filter((e) => (e.mag ?? 0) >= 4.5))
  const daily = createMemo(() => {
    const t = beat(), n = days() === 1 ? 24 : days() === 365 ? 52 : days()
    const size = days() === 1 ? 3600 : days() === 365 ? 7 * 86400 : 86400
    const end = Math.ceil(t / size) * size
    const out = Array.from({ length: n }, (_, i) => ({ from: end - (n - i) * size, v: 0 }))
    for (const e of big()) {
      const i = Math.floor((e.t0 - out[0].from) / size)
      if (out[i]) out[i].v++
    }
    return out.map((b) => ({ name: days() === 1 ? stamp(b.from) : days() === 365 ? `week of ${utcDay(b.from)}` : utcDay(b.from), label: days() === 1 ? `${new Date(b.from * 1000).getUTCHours()}h` : days() === 365 ? utcDay(b.from).split(' ')[1] : utcDay(b.from), v: b.v }))
  })
  const usual = createMemo(() => {
    const year = all().filter((e) => (e.mag ?? 0) >= 4.5)
    const span = year.length ? (beat() - year[year.length - 1].t0) / 86400 : 0
    return span > 60 ? (year.length / span) * (days() === 1 ? 1 / 24 : days() === 365 ? 7 : 1) : null
  })
  const strongest = createMemo(() => [...list()].sort((a, b) => (b.mag ?? 0) - (a.mag ?? 0)).slice(0, 12))
  const law = createMemo(() => gutenberg(big()))
  const others = (kind: Ev['kind'], back: number) => {
    rev()
    return [...events.values()].filter((e) => e.kind === kind && inScope(e) && (e.open || Math.max(e.t0, e.t1) > beat() - back * 86400)).sort((a, b) => b.level - a.level || b.t0 - a.t0)
  }
  const bulletins = createMemo(() => others('tsunami', 30))
  const volcanoes = createMemo(() => others('volcano', 1))
  const cams = data<Camera[]>('cameras')
  const peaks = data<Peak[]>('volcanoes')
  const holocene = createMemo(() => (peaks() ?? []).filter((v) => !theatre() || v.iso3 === theatre()).sort((a, b) => (b.last ?? -1e5) - (a.last ?? -1e5)))
  // One view of each volcano, those in daylight first.
  const views = createMemo(() => {
    const seen = new Set<number>()
    return (cams() ?? []).map((c) => ({ c, dark: inTheDark(c, peaks()) })).sort((a, b) => Number(a.dark) - Number(b.dark) || b.c.t - a.c.t).filter(({ c }) => !seen.has(c.vnum) && seen.add(c.vnum)).map((x) => x.c)
  })
  return (
    <>
      <div class="head"><h2>Earthquakes, tsunamis and volcanoes</h2><span class="fill" /><Choice<number> label="Time range" value={days()} onPick={setDays} options={RANGES} /></div>
      <div class="scroll"><div class="page">
        <p class="note">{none(`${plural(big().length, 'earthquake')} of magnitude 4.5 or more ${place() ? `in ${the(place())}` : 'worldwide'}, of ${num(list().length)} recorded.`, 'quake')} Smaller ones are only complete near dense networks, so counts and averages use 4.5 and up.</p>
        <BarChart title={days() === 1 ? 'By hour, M 4.5+' : days() === 365 ? 'By week, M 4.5+' : 'By day, M 4.5+'} bars={daily()} height={108} refs={usual() ? [{ v: usual()!, label: `usual ${usual()! < 10 ? usual()!.toFixed(1) : num(usual()!)}` }] : []} read={`${big().length} in all`} />
        <div class="two">
          <Depth list={big()} />
          <Frequency law={law()} />
        </div>
        <section>
          <h3>Strongest</h3>
          <table class="rows" style={{ 'margin-top': '4px' }}>
            <thead><tr><th class="n fit">Mag</th><th>Place</th><th class="n fit">Depth</th><th class="n fit">Ago</th></tr></thead>
            <tbody><For each={strongest()}>{(e) => (
              <tr class="go" aria-selected={selected() === e.id} onClick={() => chooseEvent(e.id)}>
                <td class={`n fit l${Math.max(1, e.level)}`}>{e.mag?.toFixed(1)}</td><td class="cut"><button style={{ color: 'var(--cyan)' }}>{e.title.replace(/^M [\d.]+, /, '')}</button></td><td class="n fit">{num(e.depth)} km</td><td class="n fit dim">{ago(e.t0, now())}</td>
              </tr>
            )}</For></tbody>
          </table>
        </section>
        <Show when={(!theatre() || theatre() === 'USA') && views().length}>
          <section><h3>Volcanoes on camera now</h3><Cams list={views()} most={8} /></section>
        </Show>
        <div class="two">
          <section>
            <h3>Tsunami bulletins, 30 days</h3>
            <For each={bulletins()} fallback={<p class="note" style={{ 'margin-top': '5px' }}>{none('None issued by the two NOAA centres.', 'tsunami')}</p>}>{(e) => (
              <button style={{ display: 'block', width: '100%', 'margin-top': '6px' }} onClick={() => chooseEvent(e.id)}>{e.title} <span class="dim">{ago(e.t0, now())} ago</span></button>
            )}</For>
            <p class="note" style={{ 'margin-top': '8px' }}>In an emergency follow your local authority. After a strong or long quake at the coast, move uphill without waiting for a bulletin.</p>
          </section>
          <section>
            <h3>Restless volcanoes{volcanoes().length ? `, ${volcanoes().length}` : ''}</h3>
            <ul style={{ 'margin-top': '4px' }}><For each={volcanoes().slice(0, 24)} fallback={<li class="note">{none('None listed.', 'volcano')}</li>}>{(e) => (
              <li><button style={{ display: 'flex', gap: '8px', width: '100%', height: '18.5px', 'align-items': 'center' }} onClick={() => chooseEvent(e.id)}><span class={`cut l${Math.max(1, e.level)}`} style={{ flex: 1 }}>{e.title.replace(/ volcano/, '')}</span><span class="dim" style={{ 'font-size': '10.5px' }}>{SOURCE[e.src]?.split(' ')[0]}</span><Show when={e.level > 1}><Badge level={e.level} /></Show></button></li>
            )}</For></ul>
          </section>
        </div>
        <Show when={theatre() && holocene().length}>
          <section>
            <h3>{plural(holocene().length, 'volcano', 'volcanoes')} in {the(place())} active in the past 12,000 years</h3>
            <table class="rows" style={{ 'margin-top': '2px' }}>
              <thead><tr><th>Volcano</th><th>Type</th><th class="n fit">Height</th><th class="n fit">Last eruption</th></tr></thead>
              <tbody><For each={holocene().slice(0, 30)}>{(v) => <tr class="go" onClick={() => lookAt(v.lat, v.lon, 0.12)}><td class="cut"><button class="pick">{v.name}</button></td><td class="cut dim">{v.type}</td><td class="n fit">{v.elev === null ? '–' : `${num(v.elev)} m`}</td><td class="n fit">{v.last === null ? 'not dated' : v.last < 0 ? `about ${num(-v.last)} BC` : v.last}</td></tr>}</For></tbody>
            </table>
            <p class="note" style={{ 'margin-top': '3px' }}>Smithsonian Institution, Global Volcanism Program, Volcanoes of the World.</p>
          </section>
        </Show>
      </div></div>
    </>
  )
}

/** How deep they were. The deepest mark the slabs sinking into the mantle. */
function Depth(p: { list: Ev[] }) {
  const [w, ref] = useWidth()
  const [at, setAt] = createSignal<Ev | null>(null)
  const H = 146, L = 34, T = 8
  const top = () => Math.max(7, ...p.list.map((e) => e.mag ?? 0)) + 0.2
  const x = (m: number) => L + ((m - 4.4) / (top() - 4.4)) * (w() - L - 6)
  const y = (d: number) => T + Math.sqrt(Math.min(700, Math.max(0, d)) / 700) * (H - T - 18)
  return (
    <figure class="chart" ref={ref}>
      <figcaption class="cap"><h3>Depth and magnitude</h3><span class="read">{at() ? `M ${at()!.mag?.toFixed(1)}, ${num(at()!.depth)} km` : ''}</span></figcaption>
      <svg height={H} role="img" aria-label={`Depth against magnitude for ${p.list.length} earthquakes`} onPointerLeave={() => setAt(null)}
        onPointerMove={(e) => {
          const b = e.currentTarget.getBoundingClientRect(), X = e.clientX - b.left, Y = e.clientY - b.top
          let best: Ev | null = null, d = 200
          for (const q of p.list) {
            const k = (x(q.mag ?? 0) - X) ** 2 + (y(q.depth ?? 0) - Y) ** 2
            if (k < d) (d = k), (best = q)
          }
          setAt(best)
        }} onClick={() => at() && chooseEvent(at()!.id)}>
        <For each={[0, 70, 300, 700]}>{(d) => <g><line x1={L} x2={w() - 4} y1={y(d)} y2={y(d)} stroke="var(--grid)" /><text x={L - 5} y={y(d) + 3} text-anchor="end">{d}</text></g>}</For>
        <For each={[5, 6, 7, 8].filter((m) => m < top())}>{(m) => <text x={x(m)} y={H - 4} text-anchor="middle">M {m}</text>}</For>
        <For each={p.list.slice(0, 2500)}>{(e) => <circle cx={x(e.mag ?? 0)} cy={y(e.depth ?? 0)} r={e.level >= 2 ? 4 : 2.6} fill={e.level >= 2 ? LEVEL_INK[e.level] : INK} opacity={e.level >= 2 ? 0.95 : Math.max(0.16, Math.min(0.6, 60 / p.list.length))} />}</For>
        <Show when={at()}>{(e) => <circle cx={x(e().mag ?? 0)} cy={y(e().depth ?? 0)} r="6" fill="none" stroke="var(--cyan)" stroke-width="1.6" />}</Show>
      </svg>
      <p class="note" style={{ 'font-size': '11px' }}>Kilometres below the surface. Shallow quakes, above 70 km, do most of the damage.</p>
    </figure>
  )
}

function Frequency(p: { law: Law | null }) {
  const [w, ref] = useWidth()
  const H = 146, L = 34, T = 8
  return (
    <figure class="chart" ref={ref}>
      <figcaption class="cap"><h3>How rare is stronger?</h3><span class="read calc">{p.law ? `b = ${p.law.b.toFixed(2)} ± ${p.law.err.toFixed(2)}` : ''}</span></figcaption>
      <Show when={p.law} fallback={<p class="empty">At least 40 earthquakes are needed. Choose a longer range or a larger area.</p>}>
        {(l) => {
          const hi = () => Math.log10(l().n) + 0.1
          const top = () => l().steps[l().steps.length - 1].m + 0.15
          const x = (m: number) => L + ((m - 4.45) / (top() - 4.45)) * (w() - L - 6)
          const y = (n: number) => T + (1 - Math.log10(Math.max(n, 0.8)) / hi()) * (H - T - 18)
          const end = () => Math.min(top(), l().a / l().b)
          return (
            <svg height={H} role="img" aria-label={`Number of earthquakes at or above each magnitude. Each full step up is ${(10 ** l().b).toFixed(0)} times rarer.`}>
              <For each={[1, 10, 100, 1000, 10000].filter((n) => Math.log10(n) <= hi())}>{(n) => <g><line x1={L} x2={w() - 4} y1={y(n)} y2={y(n)} stroke="var(--grid)" /><text x={L - 5} y={y(n) + 3} text-anchor="end">{n >= 1000 ? `${n / 1000}K` : n}</text></g>}</For>
              <For each={[5, 6, 7, 8].filter((m) => m < top())}>{(m) => <text x={x(m)} y={H - 4} text-anchor="middle">M {m}</text>}</For>
              <line x1={x(4.5)} y1={y(l().n)} x2={x(end())} y2={y(10 ** (l().a - l().b * end()))} stroke={MAGENTA} stroke-width="1.5" stroke-dasharray="4 3" />
              <For each={l().steps}>{(s) => <circle cx={x(s.m)} cy={y(s.n)} r="2.6" fill={INK}><title>{`${s.n} at M ${s.m} or more`}</title></circle>}</For>
            </svg>
          )
        }}
      </Show>
      <Show when={p.law}><p class="note" style={{ 'font-size': '11px' }}>Each step of one magnitude is about {(10 ** p.law!.b).toFixed(0)} times rarer. Worldwide the b-value is normally close to 1.</p></Show>
    </figure>
  )
}
