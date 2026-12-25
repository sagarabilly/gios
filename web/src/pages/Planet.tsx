import { createMemo, createSignal, For, Show } from 'solid-js'
import type { Ice, Nino, Warming } from '../lib/types'
import { coords, num, signed, stamp, utc, utcDay } from '../lib/fmt'
import { CYAN, INK } from '../lib/theme'
import { data, layers, now, setLayer } from '../state'
import { Key, Out, useWidth } from '../ui/bits'
import { TimeChart, type Pt } from '../ui/chart'
import { nth } from '../ui/Strip'
import { OVERLAYS } from '../lib/overlays'

const YEAR = 365.2425 * 86400

/** The slow signs: air, heat, ice and oceans, and the whole Earth in one photograph. */
export function Planet() {
  const co2 = data<{ months: Pt[]; days: Pt[] }>('co2')
  const ch4 = data<Pt[]>('ch4')
  const warm = data<Warming>('warming')
  const nino = data<Nino[]>('nino')
  const ice = data<{ n?: Ice; s?: Ice }>('ice')
  const year = () => warm()?.years.at(-1)
  const before = () => { const d = co2()?.days, t = d?.at(-1)?.[0]; return t ? d!.findLast((x) => x[0] <= t - YEAR + 5 * 86400) : undefined }
  const phase = () => { const a = nino()?.at(-1)?.a; return a === undefined ? '' : a >= 0.5 ? (a >= 2 ? 'very strong El Niño range' : 'El Niño range') : a <= -0.5 ? 'La Niña range' : 'neutral' }
  return (
    <>
      <div class="head"><h2>Planet</h2><span class="dim cut">climate, ice, oceans</span><span class="fill" /></div>
      <div class="scroll"><div class="page">
        <div class="quad">
          <div><span>Carbon dioxide</span><b>{num(co2()?.days.at(-1)?.[1], 1)}<small>ppm</small></b></div>
          <div><span>Against a year ago</span><b>{co2()?.days.length && before() ? signed(co2()!.days.at(-1)![1] - before()![1], 1) : '–'}<small>ppm</small></b></div>
          <div><span>Methane</span><b>{num(ch4()?.at(-1)?.[1])}<small>ppb</small></b></div>
          <div><span>Warming, {year()?.y ?? '–'} so far</span><b>{year() ? signed(year()!.v, 2) : '–'}<small>°C</small></b></div>
          <div><span>Niño 3.4</span><b>{nino()?.length ? signed(nino()!.at(-1)!.a, 1) : '–'}<small>°C</small></b></div>
        </div>

        <Epic />
        <section>
          <h3>Lay a satellite measurement over the globe</h3>
          <div class="keys" style={{ 'margin-top': '4px' }}>
            <Key on={!layers.overlay} onPress={() => setLayer('overlay', '')}>None</Key>
            <For each={OVERLAYS}>{(o) => <Key on={layers.overlay === o.id} title={o.about} onPress={() => setLayer('overlay', layers.overlay === o.id ? '' : o.id)}>{o.name}</Key>}</For>
          </div>
          <Show when={OVERLAYS.find((o) => o.id === layers.overlay)}>{(o) => <p class="note" style={{ 'margin-top': '4px' }}>{o().about}</p>}</Show>
        </section>

        <Stripes w={warm()} />
        <div class="two">
          <TimeChart title="Carbon dioxide, Mauna Loa" unit="ppm" height={104} from={Date.UTC(1974, 0, 1) / 1000} to={now()} tracks={[{ name: 'CO₂', pts: co2()?.months ?? [] }]} fmt={(v) => num(v, 1)} refs={[{ v: 350, label: '350' }]} note="About 280 before industry. It falls each northern summer, when plants take it up." />
          <TimeChart title="Methane, world average" unit="ppb" height={104} from={Date.UTC(1983, 6, 1) / 1000} to={now()} tracks={[{ name: 'CH₄', pts: ch4() ?? [] }]} fmt={(v) => num(v)} note="About 730 before industry." />
        </div>
        <TimeChart title="El Niño and La Niña, sea temperature of the central Pacific against normal" unit="°C" height={98} from={now() - 12 * YEAR} to={now()} tracks={[{ name: 'Niño 3.4', pts: (nino() ?? []).map((x): Pt => [x.t, x.a]) }]} fmt={(v) => signed(v, 1)} refs={[{ v: 0.5, label: '' }, { v: -0.5, label: '' }]} note={`Above the upper dashed line is El Niño range, below the lower one La Niña. Now: ${phase()}. NOAA declares an event only when the air above the ocean responds as well.`} />
        <div class="two">
          <Show when={ice()?.n}>{(x) => <Season ice={x()} title="Arctic sea ice" />}</Show>
          <Show when={ice()?.s}>{(x) => <Season ice={x()} title="Antarctic sea ice" />}</Show>
        </div>
        <p class="note">Sources: <Out url="https://gml.noaa.gov/ccgg/trends/">NOAA Global Monitoring Laboratory</Out>, <Out url="https://www.ncei.noaa.gov/access/monitoring/global-temperature-anomalies">NOAA NCEI</Out>, <Out url="https://www.cpc.ncep.noaa.gov/products/analysis_monitoring/ensostuff/ensoyears.shtml">NOAA Climate Prediction Center</Out>, <Out url="https://nsidc.org/sea-ice-today">NSIDC</Out>. Recent values are often revised.</p>
      </div></div>
    </>
  )
}

/** The sunlit Earth from 1.5 million km away. */
function Epic() {
  const shots = data<{ id: string; t: number; lat: number; lon: number }[]>('epic')
  const [at, setAt] = createSignal<number | null>(null)
  const i = () => Math.min(at() ?? (shots()?.length ?? 1) - 1, (shots()?.length ?? 1) - 1)
  const shot = () => shots()?.[i()]
  return (
    <Show when={shot()} fallback={<p class="note">{shots() ? 'NASA has published no recent photograph of the whole Earth.' : 'The photograph of the whole Earth has not arrived yet.'}</p>}>{(s) => (
      <section class="row" style={{ gap: '14px', 'align-items': 'center' }}>
        <img src={`/api/epic/${s().id}`} width="176" height="176" alt={`The whole Earth, centred on ${coords(s().lat, s().lon, 0)}`} style={{ display: 'block', background: '#000', 'border-radius': '3px', 'object-fit': 'cover' }} />
        <div class="fill" style={{ display: 'grid', gap: '5px' }}>
          <h3>The whole Earth, {stamp(s().t, true)}</h3>
          <p class="note">Photographed by NASA’s EPIC camera on the DSCOVR spacecraft, 1.5 million km toward the sun, so the side it sees is always in daylight. Middle of the picture: {coords(s().lat, s().lon, 0)}.</p>
          <div class="keys"><For each={shots()}>{(x, k) => <Key on={k() === i()} onPress={() => setAt(k())}>{utc(x.t)}</Key>}</For></div>
          <p class="note">The archive runs one to two days behind.</p>
        </div>
      </section>
    )}</Show>
  )
}

/** Every year since 1850 as one bar, blue below the average of 1850 to 1900 and red above it. */
function Stripes(p: { w?: Warming }) {
  const [w, ref] = useWidth()
  const [at, setAt] = createSignal<number | null>(null)
  const H = 112, L = 30, B = 15, T = 6
  const years = () => p.w?.years ?? []
  const lo = () => Math.min(-0.3, ...years().map((y) => y.v)), hi = () => Math.max(1.6, ...years().map((y) => y.v))
  const y = (v: number) => T + (1 - (v - lo()) / (hi() - lo())) * (H - T - B)
  const slot = () => (w() - L) / Math.max(1, years().length)
  // Two hues with a neutral middle: how far a year lies from the start of industry.
  const ink = (v: number) => mix(v < 0 ? '#4f8fe0' : '#e2583b', Math.min(1, 0.25 + Math.abs(v) / 1.2))
  const one = () => years()[at() ?? years().length - 1]
  return (
    <Show when={years().length}>
      <figure class="chart" ref={ref}>
        <figcaption class="cap"><h3>Global temperature by year, against 1850 to 1900</h3><span class="read">{one()?.y}{one() === years().at(-1) ? ' so far' : ''} {signed(one()?.v ?? 0, 2)} °C</span></figcaption>
        <svg height={H} role="img" aria-label="Global temperature difference for every year since 1850" onPointerLeave={() => setAt(null)} onPointerMove={(e) => setAt(Math.max(0, Math.min(years().length - 1, Math.floor((e.clientX - e.currentTarget.getBoundingClientRect().left - L) / slot()))))}>
          <For each={[0, 0.5, 1, 1.5]}>{(v) => <g><line x1={L} x2={w()} y1={y(v)} y2={y(v)} stroke={v === 1.5 ? '#6f8494' : '#17222c'} stroke-dasharray={v === 1.5 ? '3 3' : undefined} /><text x={L - 5} y={y(v) + 3} text-anchor="end">{v ? `+${v}` : 0}</text></g>}</For>
          <For each={years()}>{(r, i) => <rect x={L + i() * slot()} width={Math.max(1, slot() - 0.7)} y={Math.min(y(0), y(r.v))} height={Math.max(1, Math.abs(y(0) - y(r.v)))} fill={ink(r.v)} opacity={at() === null || at() === i() ? 1 : 0.55} />}</For>
          <For each={[1850, 1880, 1910, 1940, 1970, 2000]}>{(v) => <text x={L + (v - (years()[0]?.y ?? 1850) + 0.5) * slot()} y={H - 3} text-anchor="middle">{v}</text>}</For>
          <text x={w()} y={H - 3} text-anchor="end">{years().at(-1)?.y}</text>
        </svg>
        <p class="note">The dashed line is 1.5 °C, the limit countries agreed in Paris to try to keep, meant as an average over about twenty years. One year above it does not break the agreement.</p>
      </figure>
    </Show>
  )
}
const mix = (hex: string, k: number) => {
  const [a, b] = [[90, 104, 116], [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16))]
  return `rgb(${a.map((v, i) => Math.round(v + (b[i] - v) * k)).join()})`
}

/** This year's ice against the usual course of a year. */
function Season(p: { ice: Ice; title: string }) {
  const [w, ref] = useWidth()
  const [at, setAt] = createSignal<number | null>(null)
  const H = 112, L = 26, B = 15, T = 6
  const all = createMemo(() => [...p.ice.lo, ...p.ice.hi, ...p.ice.this, ...p.ice.last].filter((v): v is number => v !== null))
  const top = () => Math.max(...all()) * 1.04
  const x = (d: number) => L + (d / 365) * (w() - L - 2)
  const y = (v: number) => T + (1 - v / top()) * (H - T - B)
  const path = (l: (number | null)[]) => { let d = '', pen = false; l.forEach((v, i) => { if (v === null) return void (pen = false); d += `${pen ? 'L' : 'M'}${x(i).toFixed(1)} ${y(v).toFixed(1)}`; pen = true }); return d }
  const band = () => { const l = p.ice.lo.map((v, i) => [i, v, p.ice.hi[i]] as const).filter((r) => r[1] !== null && r[2] !== null); return l.length ? `M${l.map((r) => `${x(r[0]).toFixed(1)} ${y(r[2]!).toFixed(1)}`).join('L')}L${[...l].reverse().map((r) => `${x(r[0]).toFixed(1)} ${y(r[1]!).toFixed(1)}`).join('L')}Z` : '' }
  const step = () => (top() > 12 ? 5 : 4)
  const day = (d: number) => utcDay(Date.UTC(2024, 0, 1 + d) / 1000)
  return (
    <figure class="chart" ref={ref}>
      <figcaption class="cap"><h3>{p.title}</h3><span class="read">{at() === null ? `${num(p.ice.now, 2)} M km², ${utcDay(p.ice.t)}` : `${day(at()!)}: ${num(p.ice.this[at()!], 1)}, usual ${num(p.ice.mid[at()!], 1)}`}</span></figcaption>
      <svg height={H} role="img" aria-label={`${p.title}: ${num(p.ice.now, 2)} million square kilometres`} onPointerLeave={() => setAt(null)} onPointerMove={(e) => setAt(Math.max(0, Math.min(365, Math.round(((e.clientX - e.currentTarget.getBoundingClientRect().left - L) / (w() - L - 2)) * 365))))}>
        <For each={[0, 1, 2, 3, 4].map((k) => k * step()).filter((v) => v < top())}>{(v) => <g><line x1={L} x2={w()} y1={y(v)} y2={y(v)} stroke="#17222c" /><text x={L - 5} y={y(v) + 3} text-anchor="end">{v}</text></g>}</For>
        <path d={band()} fill="#8ba0b0" opacity="0.16" />
        <path d={path(p.ice.mid)} fill="none" stroke="#6f8494" stroke-width="1.1" stroke-dasharray="3 3" />
        <path d={path(p.ice.last)} fill="none" stroke="#8fd0de" stroke-width="1" opacity="0.6" />
        <path d={path(p.ice.this)} fill="none" stroke={INK} stroke-width="1.8" />
        <For each={[0, 90, 181, 273]}>{(d) => <text x={x(d)} y={H - 3} text-anchor={d ? 'middle' : 'start'}>{day(d).split(' ')[1]}</text>}</For>
        <Show when={at() !== null}><line x1={x(at()!)} x2={x(at()!)} y1={T} y2={H - B} stroke={CYAN} opacity="0.7" /></Show>
      </svg>
      <div class="legend dim" style={{ 'font-size': '10px', 'flex-wrap': 'wrap' }}><span><i style={{ color: INK }} />{p.ice.year}</span><span><i style={{ color: '#8fd0de' }} />{p.ice.year - 1}</span><span><i style={{ color: '#6f8494' }} />median and usual range, 1981 to 2010</span></div>
      <p class="note">{nth(p.ice.rank) ? `The ${nth(p.ice.rank)} lowest` : 'The lowest'} of {p.ice.of} years for this date.</p>
    </figure>
  )
}
