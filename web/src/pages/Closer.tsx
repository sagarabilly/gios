/** A closer look at one event, fetched only when somebody opens it. */
import { createMemo, createResource, createSignal, For, onMount, Show } from 'solid-js'
import type { Buoys, Camera, FullEvent, Gauge, Peak, Sigmet } from '../lib/types'
import { compression } from '../lib/fault'
import { flightLevel } from '../lib/flying'
import { compass, eruption, km, num, plural, short, span, stamp } from '../lib/fmt'
import { bearing, distance, sunAltitude } from '../lib/sphere'
import { asleep, data, get, now } from '../state'
import { TimeChart, type Pt } from '../ui/chart'
import { Key, Out, Photo } from '../ui/bits'

// ------------------------------------------------------------- earthquakes

interface Odds { min: number; max: number; p: number; color: string }
interface Detail {
  id: string; status: string; updated: number; url: string; magType: string; felt: number; cdi?: number; mmi?: number; stations: number; gap?: number; magErr?: number; kmErr?: number; depErr?: number
  fault?: { kind: string; strike: number; dip: number; rake: number; depth: number }
  pager?: { alert: string; exposed: number[]; cities: { name: string; pop: number; mmi: number }[] | null; impact: string[] | null; build?: string; past?: string; deaths: Odds[] | null; dollars: Odds[] | null }
  slides?: string; liquefy?: string; pga?: number; map?: boolean
}
const ROMAN = ['', 'I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X', 'X+']
const SHAKING = ['', 'not felt', 'weak', 'weak', 'light', 'moderate', 'strong', 'very strong', 'severe', 'violent', 'extreme', 'extreme']
const mmi = (v: number) => Math.max(1, Math.min(10, Math.round(v)))
const FAULT: Record<string, string> = { thrust: 'Thrust: one side pushed up over the other', normal: 'Normal: the ground was pulled apart', 'strike-slip': 'Strike-slip: two sides slid past each other', oblique: 'Oblique: sliding and vertical movement together' }
const PAGER: Record<string, [string, 0 | 1 | 2 | 3]> = { green: ['Green: little or no loss expected', 0], yellow: ['Yellow: some loss possible, local', 1], orange: ['Orange: significant loss likely', 2], red: ['Red: heavy loss likely', 3] }

/** What the US Geological Survey worked out: the shaking, the fault and who was exposed. */
export function Shaking(p: { id: string }) {
  const [d] = createResource(() => p.id, (id) => get<Detail>(`/api/quake/${id}`).catch(() => null))
  const [big, setBig] = createSignal(false)
  const exposed = createMemo(() => (d.latest?.pager?.exposed ?? []).map((v, i) => ({ i: i + 1, v })).filter((x) => x.v >= 500 && x.i >= 3).reverse())
  const most = () => Math.max(1, ...exposed().map((x) => x.v))
  const fatal = createMemo(() => (d.latest?.pager?.deaths ?? []).filter((x) => x.p >= 0.005))
  return (
    <Show when={d.latest} fallback={<p class="dim" style={{ 'margin-top': '7px' }}>{d.loading ? 'Asking the USGS for its assessment' : 'The USGS has no further detail, or did not answer.'}</p>}>
      {(x) => (
        <section style={{ 'margin-top': '8px' }}>
          <div class="sub" style={{ 'padding-inline': 0 }}><h3>Assessment by the USGS</h3><span>{x().status === 'reviewed' ? 'reviewed' : 'automatic'}, {span(now() - x().updated)} ago</span></div>
          <div class="row" style={{ 'align-items': 'flex-start', gap: '12px' }}>
            <Show when={x().fault}>{(f) => <figure style={{ margin: 0, 'text-align': 'center' }} title={`Strike ${num(f().strike)}°, dip ${num(f().dip)}°, rake ${num(f().rake)}°`}><Ball strike={f().strike} dip={f().dip} rake={f().rake} /><figcaption class="dim" style={{ 'font-size': '9.5px' }}>{f().kind}</figcaption></figure>}</Show>
            <dl class="pairs fill">
              <Show when={x().mmi}>{(v) => <><dt>Strongest shaking</dt><dd class="calc">{ROMAN[mmi(v())]}, {SHAKING[mmi(v())]}{x().pga ? `, ${num(x().pga! * 100)}% of gravity` : ''}</dd></>}</Show>
              <Show when={x().felt}><dt>Felt by</dt><dd>{plural(x().felt, 'person', 'people')} who told the USGS{x().cdi ? `, up to ${ROMAN[mmi(x().cdi!)]}` : ''}</dd></Show>
              <Show when={x().fault}>{(f) => <><dt>Fault</dt><dd class="calc">{FAULT[f().kind] ?? f().kind}</dd></>}</Show>
              <Show when={x().stations}><dt>Located with</dt><dd>{plural(x().stations, 'station')}{x().gap ? `, ${num(x().gap)}° without one` : ''}{x().kmErr ? `, ±${num(x().kmErr)} km` : ''}{x().depErr ? `, depth ±${num(x().depErr)} km` : ''}</dd></Show>
              <Show when={x().slides && x().slides !== 'green'}><dt>Landslides</dt><dd class="calc">{x().slides} alert</dd></Show>
              <Show when={x().liquefy && x().liquefy !== 'green'}><dt>Liquefaction</dt><dd class="calc">{x().liquefy} alert</dd></Show>
            </dl>
            <Show when={x().map && !big()}><button title="Shaking map. Click to enlarge" onClick={() => setBig(true)}><Photo src={`/api/quake/${x().id}/map`} alt="Map of estimated shaking" width={86} height={96} style={{ 'object-fit': 'cover', 'border-radius': '3px', border: '1px solid var(--edge)', display: 'block' }} /></button></Show>
          </div>
          <Show when={big()}><button title="Click to shrink" style={{ 'margin-top': '6px', display: 'block' }} onClick={() => setBig(false)}><Photo src={`/api/quake/${x().id}/map`} alt="Map of estimated shaking" style={{ width: '100%', 'max-width': '460px', display: 'block', 'border-radius': '3px' }} /></button></Show>
          <Show when={x().pager}>{(g) => (
            <div style={{ 'margin-top': '7px' }}>
              <div class="row"><span class="dim">Impact estimate, PAGER</span><b class={`l${PAGER[g().alert]?.[1] ?? 0}`} style={{ 'font-weight': 400 }}>{PAGER[g().alert]?.[0] ?? g().alert}</b></div>
              <Show when={exposed().length}>
                <div class="spans" style={{ 'grid-template-columns': '104px minmax(0, 1fr) 46px', 'margin-top': '3px' }} title="People living where the shaking reached each strength">
                  <For each={exposed()}>{(e) => <><span class="cut">{ROMAN[e.i]} <span class="dim">{SHAKING[e.i]}</span></span><i><b style={{ width: `${Math.max(1, (e.v / most()) * 100)}%`, background: 'var(--magenta)', opacity: 0.45 + e.i * 0.05 }} /></i><span class="n calc">{short(e.v)}</span></>}</For>
                </div>
              </Show>
              <Show when={fatal().length > 1 || (fatal()[0] && fatal()[0].min > 0)}><p class="note" style={{ 'margin-top': '4px' }}>Chance of deaths: <For each={fatal()}>{(o, i) => <>{i() ? ', ' : ''}<span class="calc">{num(o.p * 100)}%</span> {o.max <= 1 ? 'none' : o.max > 1e6 ? `over ${num(o.min)}` : `${num(o.min)} to ${num(o.max)}`}</>}</For>.</p></Show>
              <Show when={g().cities?.length}><p class="note" style={{ 'margin-top': '3px' }}>Shaken cities: {g().cities!.slice(0, 7).map((c) => `${c.name} ${ROMAN[mmi(c.mmi)]}`).join(', ')}.</p></Show>
              <Show when={g().impact?.length}><p class="note" style={{ 'margin-top': '3px' }}>{g().impact!.join(' ')}</p></Show>
              <Show when={g().build}><p class="note" style={{ 'margin-top': '3px' }}>{g().build}</p></Show>
            </div>
          )}</Show>
          <p class="note" style={{ 'margin-top': '4px' }}><Out url={x().url}>All of it at the USGS</Out></p>
        </section>
      )}
    </Show>
  )
}

/**
 * The fault as seismologists draw it: a half-globe seen from above, shaded
 * where the first motion pushed outward.
 */
export function Ball(p: { strike: number; dip: number; rake: number; size?: number }) {
  let c!: HTMLCanvasElement
  const S = () => p.size ?? 46
  onMount(() => {
    const r = devicePixelRatio || 1, n = Math.round(S() * r), g = c.getContext('2d')!
    c.width = c.height = n
    const push = compression(p.strike, p.dip, p.rake)
    const img = g.createImageData(n, n), R = n / 2
    for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) {
      let ink = 0, cover = 0
      for (const [a, b] of [[0.25, 0.25], [0.75, 0.25], [0.25, 0.75], [0.75, 0.75]]) {
        const e = (x + a - R) / (R - 1), u = (R - y - b) / (R - 1), d = Math.hypot(e, u)
        if (d > 1) continue
        cover++
        if (d > 0.95 || push(e, u)) ink++
      }
      const i = (y * n + x) * 4, share = cover ? ink / cover : 0
      const v = [7 + share * 233, 12 + share * 112, 17 + share * 238] // magenta: worked out from a model
      img.data.set([...v, (cover / 4) * 255], i)
    }
    g.putImageData(img, 0, 0)
  })
  return <canvas ref={c} style={{ width: `${S()}px`, height: `${S()}px`, display: 'block' }} role="img" aria-label="Focal mechanism" />
}
// --------------------------------------------------------------- volcanoes

/** The volcano itself, ash warnings to aircraft nearby, and cameras that look at it. */
export function Crater(p: { e: FullEvent }) {
  const peaks = data<Peak[]>('volcanoes')
  const ash = data<Sigmet[]>('sigmet')
  const cams = data<Camera[]>('cameras')
  const peak = createMemo(() => {
    let best: Peak | null = null, d = 25
    for (const v of peaks() ?? []) {
      const k = distance(p.e.lat, p.e.lon, v.lat, v.lon)
      if (k < d) (d = k), (best = v)
    }
    return best
  })
  const clouds = createMemo(() => (ash() ?? []).filter((s) => s.haz === 'VA' && !s.later && s.area.some(([lon, lat]) => distance(p.e.lat, p.e.lon, lat, lon) < 500)))
  const views = createMemo(() => (cams() ?? []).filter((c) => c.vnum === peak()?.id || distance(p.e.lat, p.e.lon, c.lat, c.lon) < 40))
  return (
    <section style={{ 'margin-top': '8px' }}>
      <dl class="pairs">
        <Show when={peak()}>{(v) => <><dt>Volcano</dt><dd>{[v().type, v().elev !== null ? `${num(v().elev)} m` : '', eruption(v().last)].filter(Boolean).join(', ')}</dd></>}</Show>
        <dt>Ash warnings</dt><dd class={clouds().length ? 'l2' : ''}>{clouds().length ? clouds().map((s) => `up to ${flightLevel(s.top)}, until ${stamp(s.to)}`).join('; ') : asleep('sigmet') ? 'Not known right now' : ash() ? 'None to aircraft near here' : 'Not received yet'}</dd>
      </dl>
      <Cams list={views()} />
    </section>
  )
}
/** Whether the sun was down when the picture was taken. Some cameras have no position, but their volcano does. */
export function inTheDark(c: Camera, peaks: Peak[] | undefined): boolean {
  const at = c.lat || c.lon ? c : peaks?.find((v) => v.id === c.vnum)
  return at ? sunAltitude(at.lat, at.lon, c.t) < -4 : !!c.night
}
export function Cams(p: { list: Camera[]; most?: number }) {
  const peaks = data<Peak[]>('volcanoes')
  const [gone, setGone] = createSignal<ReadonlySet<string>>(new Set())
  const [night, setNight] = createSignal(false)
  const all = createMemo(() => p.list.filter((c) => !gone().has(c.id)).map((c) => ({ c, dark: inTheDark(c, peaks()) })).sort((a, b) => Number(a.dark) - Number(b.dark)))
  // At night most pictures are black, though lava can glow in some.
  const list = () => (night() ? all() : all().filter((x) => !x.dark))
  const dark = () => all().filter((x) => x.dark).length
  return (
    <Show when={all().length}>
      <div style={{ display: 'grid', 'grid-template-columns': 'repeat(auto-fill, minmax(138px, 1fr))', gap: '6px', 'margin-top': '6px' }}>
        <For each={list().slice(0, p.most ?? 4)}>{({ c, dark }) => (
          <figure style={{ margin: 0 }}>
            <img loading="lazy" src={`/api/camera/${c.id}/${c.t}`} alt={`Webcam ${c.name}`} onError={() => setGone(new Set([...gone(), c.id]))} style={{ width: '100%', 'aspect-ratio': '4 / 3', 'object-fit': 'cover', display: 'block', 'border-radius': '3px', background: 'var(--tile-b)', border: '1px solid var(--line)' }} />
            <figcaption class="dim cut" style={{ 'font-size': '9.5px' }}>{c.volcano}, {c.name}. {span(now() - c.t)} ago{dark ? ', dark there' : ''}</figcaption>
          </figure>
        )}</For>
      </div>
      <p class="note" style={{ 'font-size': '9.5px', 'margin-top': '3px' }}>US Geological Survey webcams. <Show when={dark()}>{list().length || night() ? '' : 'It is night at all of them now. '}<Key onPress={() => setNight(!night())}>{night() ? 'Only those in daylight' : `Show ${dark()} in the dark`}</Key></Show></p>
    </Show>
  )
}

// --------------------------------------------------------------- the sea

/** The nearest tide gauges, whose curves show whether a wave is really arriving. */
export function Tides(p: { lat: number; lon: number; most?: number; within?: number }) {
  const gauges = data<Gauge[]>('gauges')
  const [open, setOpen] = createSignal(false)
  const list = createMemo(() => (gauges() ?? []).filter((g) => now() - g.last < 5 * 86400).map((g) => ({ g, km: distance(p.lat, p.lon, g.lat, g.lon) })).filter((x) => x.km < (p.within ?? 2500)).sort((a, b) => a.km - b.km).slice(0, p.most ?? 3))
  return (
    <Show when={list().length}>
      <div class="sub" style={{ 'padding-inline': 0, 'margin-top': '4px' }}><h3>Tide gauges nearby</h3><Key on={open()} onPress={() => setOpen(!open())}>{open() ? 'Hide' : 'Show the sea level'}</Key></div>
      <Show when={open()}><For each={list()}>{(x) => <Tide g={x.g} note={`${km(x.km)} ${compass(bearing(p.lat, p.lon, x.g.lat, x.g.lon))}`} />}</For>
        <p class="note" style={{ 'font-size': '9.5px' }}>Sea level station monitoring facility, VLIZ and UNESCO/IOC, DOI 10.14284/482. Raw readings, not checked by anyone yet.</p></Show>
    </Show>
  )
}
export function Tide(p: { g: Gauge; note?: string }) {
  const [d] = createResource(() => p.g.id, (id) => get<{ sensor: string; pts: Pt[] }>(`/api/gauge/${id}`).catch(() => null))
  return (
    <Show when={d.latest?.pts?.length} fallback={<p class="dim" style={{ height: '18px' }}>{p.g.name}: {d.loading ? 'loading' : 'no readings now'}</p>}>
      <TimeChart title={p.g.name} unit="m" height={70} from={now() - 36 * 3600} to={now()} tracks={[{ name: 'Sea level', pts: d.latest!.pts }]} fmt={(v) => num(v, 2)} note={p.note} />
    </Show>
  )
}
/** The highest waves measured near a place. */
export function waves(b: Buoys | undefined, lat: number, lon: number, within: number) {
  const out: { i: number; km: number }[] = []
  for (let i = 0; i < (b?.id.length ?? 0); i++) {
    if (b!.wave[i] === null) continue
    const d = distance(lat, lon, b!.lat[i], b!.lon[i])
    if (d <= within) out.push({ i, km: d })
  }
  return out.sort((x, y) => b!.wave[y.i]! - b!.wave[x.i]!)
}
