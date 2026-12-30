import { createMemo, createResource, createSignal, For, Show } from 'solid-js'
import type { CityNow, Ev, Series } from '../lib/types'
import { countryAt } from '../lib/countries'
import { fireAt } from '../lib/facts'
import { airBand, airText, airTone, airWords, doubted, sureAir } from '../lib/air'
import { aqi, num, plural, span, the } from '../lib/fmt'
import { distance } from '../lib/sphere'
import { MAGENTA, pen } from '../lib/theme'
import { beat, binary, boot, chooseCity, chooseEvent, city, cityNow, countryName, events, get, inScope, none, now, place, rev, selected, theatre } from '../state'
import { BarChart, TimeChart } from '../ui/chart'
import { Choice, Key } from '../ui/bits'
import { OVERLAYS } from '../lib/overlays'
import { layers, setLayer } from '../state'

type Pollutant = 'aqi' | 'pm25' | 'o3' | 'no2' | 'dust'
const NAMES: Record<Pollutant, [string, string]> = { aqi: ['US AQI', ''], pm25: ['PM2.5', 'µg/m³'], o3: ['Ozone', 'µg/m³'], no2: ['NO₂', 'µg/m³'], dust: ['Dust', 'µg/m³'] }

/** Everything satellites see burning, and the air people are breathing. */
export function Fire() {
  const [by, setBy] = createSignal<Pollutant>('aqi')
  const raw = binary('fires')
  /** Detections grouped by hour, from the same 12-byte records the globe draws. */
  const seen = createMemo(() => {
    const b = raw()
    if (!b) return null
    const n = Math.floor(b.byteLength / 12)
    const f = new Float32Array(b), w = new Uint16Array(b), c = new Uint8Array(b)
    const t = theatre(), at = city()
    const hours = new Array(24).fill(0)
    let count = 0, sure = 0, near = 0, top = 0
    for (let i = 0; i < n; i++) {
      const lat = f[i * 3], lon = f[i * 3 + 1]
      if (at ? distance(at.lat, at.lon, lat, lon) > 400 : t && !inside(t, lat, lon)) continue
      const mw = w[i * 6 + 4] / 10
      count++
      if (mw > top) top = mw
      if (c[i * 12 + 11] & 1) sure++
      const h = c[i * 12 + 10]
      if (h < 6) near++
      if (h < 24) hours[23 - h]++
    }
    return { count, sure, near, top, hours }
  })
  const fires = createMemo(() => {
    rev()
    theatre()
    city()
    return [...events.values()].filter((e) => e.kind === 'fire' && inScope(e) && (e.open || e.t1 > beat() - 86400))
  })
  const intense = createMemo(() => fires().filter((e) => e.unit === 'MW').sort((a, b) => (b.mag ?? 0) - (a.mag ?? 0)).slice(0, 12))
  const largest = createMemo(() => fires().filter((e) => e.unit === 'ha' || e.unit === 'hectare').sort((a, b) => (b.mag ?? 0) - (a.mag ?? 0)).slice(0, 10))
  const countries = createMemo(() => {
    const m = new Map<string, number>()
    for (const e of fires()) if (e.unit === 'MW' && e.iso3) m.set(e.iso3, (m.get(e.iso3) ?? 0) + (e.mag ?? 0))
    return [...m].sort((a, b) => b[1] - a[1]).slice(0, 10)
  })
  /** Dust and smoke are what an airport can tell about, gases are not. */
  const lost = (n?: CityNow) => doubted(n) && by() !== 'o3' && by() !== 'no2'
  const cities = createMemo(() => (boot()?.theatres ?? []).filter((t) => !theatre() || t.iso3 === theatre()).flatMap((t) => t.cities).map((c) => ({ c, v: cityNow(c.id)?.[by()] ?? null, n: cityNow(c.id) })).filter((x) => x.v !== null).sort((a, b) => Number(lost(a.n)) - Number(lost(b.n)) || b.v! - a.v!))
  const unsure = createMemo(() => cities().filter((x) => doubted(x.n)))
  const bands = createMemo(() => {
    const n = [0, 0, 0, 0, 0, 0]
    for (const t of boot()?.theatres ?? []) if (!theatre() || t.iso3 === theatre()) for (const c of t.cities) {
      const v = sureAir(cityNow(c.id))
      if (v !== null) n[v <= 50 ? 0 : v <= 100 ? 1 : v <= 150 ? 2 : v <= 200 ? 3 : v <= 300 ? 4 : 5]++
    }
    return n
  })
  const worst = () => city() ?? cities()[0]?.c
  const [past] = createResource(() => worst()?.id, (id) => get<Series>(`/api/series?names=aqi.${id}&from=${now() - 30 * 86400}&max=360`))
  return (
    <>
      <div class="head"><h2>Fire and air</h2><span class="dim cut">{place() || 'Worldwide'}</span></div>
      <div class="scroll"><div class="page">
        <Show when={seen()} fallback={<p class="empty">Waiting for the satellite fire file, which arrives every three hours.</p>}>{(s) => (
          <section>
            <div class="quad">
              <div><span>Detections, 24 h</span><b>{num(s().count)}</b></div><div><span>High confidence</span><b>{num(s().sure)}</b></div>
              <div><span>Seen in the last 6 h</span><b>{num(s().near)}</b></div><div><span>Strongest detection</span><b>{num(s().top)} MW</b></div>
            </div>
            <div style={{ height: '8px' }} />
            <BarChart title="Detections by hour" height={96} bars={s().hours.map((v, i) => ({ name: `${23 - i} to ${24 - i} h before`, label: i === 23 ? 'now' : `−${23 - i}h`, v }))} read="latest file" />
            <p class="note" style={{ 'font-size': '11px', 'margin-top': '4px' }}>One NOAA-20 satellite passes each place about twice a day, so the hours show when it looked as well as what burned. Farm burning, gas flares and volcanoes are included.</p>
          </section>
        )}</Show>
        <div class="two">
          <section>
            <h3>Most intense now</h3>
            <table class="rows" style={{ 'margin-top': '3px' }}><thead><tr><th>Where</th><th class="n fit" title="The strongest single satellite pass">Heat</th><th class="n fit">Began</th></tr></thead><tbody><For each={intense()} fallback={<tr><td class="dim" colspan="3" style={{ 'max-width': 'none' }}>{none(`No intense fire${place() ? ` in ${the(place())}` : ''}.`, 'fire')}</td></tr>}>{(e) => <FireRow e={e} unit="MW" />}</For></tbody></table>
          </section>
          <section>
            <h3>Largest burned areas</h3>
            <table class="rows" style={{ 'margin-top': '3px' }}><thead><tr><th>Where</th><th class="n fit">Area</th><th class="n fit">Began</th></tr></thead><tbody><For each={largest()} fallback={<tr><td class="dim" colspan="3" style={{ 'max-width': 'none' }}>{none('None reported.', 'fire')}</td></tr>}>{(e) => <FireRow e={e} unit="ha" />}</For></tbody></table>
          </section>
        </div>
        <Show when={!theatre() && countries().length > 2}>
          <section>
            <h3>Heat from fire clusters, by country</h3>
            <ul style={{ 'margin-top': '4px' }}><For each={countries()}>{([iso, v]) => (
              <li style={{ display: 'grid', 'grid-template-columns': '150px 1fr 76px', gap: '8px', height: '20px', 'align-items': 'center' }}><span class="cut">{countryName(iso)}</span><i style={{ height: '7px', width: `${(v / countries()[0][1]) * 100}%`, background: 'var(--dim)' }} /><span class="n">{num(v)} MW</span></li>
            )}</For></ul>
          </section>
        </Show>

        <section>
          <h3>Seen from space</h3>
          <div class="keys" style={{ 'margin-top': '4px' }}><For each={['haze', 'smoke', 'so2'] as const}>{(o) => <Key on={layers.overlay === o} title={OVERLAYS.find((x) => x.id === o)!.about} onPress={() => setLayer('overlay', layers.overlay === o ? '' : o)}>{OVERLAYS.find((x) => x.id === o)!.name} on the globe</Key>}</For></div>
        </section>
        <section>
          <div style={{ display: 'flex', 'align-items': 'center', gap: '8px' }}><h3 style={{ flex: 1 }}>{cities().length ? `Air in ${plural(cities().length, 'city', 'cities')}` : 'Air in the cities'}</h3><Choice<Pollutant> label="Pollutant" value={by()} onPick={setBy} options={(Object.keys(NAMES) as Pollutant[]).map((k) => [k, NAMES[k][0]] as const)} /></div>
          <Show when={cities().length} fallback={<p class="note" style={{ 'margin-top': '4px' }}>{theatre() && !boot()?.theatres.some((t) => t.iso3 === theatre()) ? 'GIOS follows city air only in the countries on the list. Press Watch beside the name of this one to add it.' : 'City air has not arrived yet.'}</p>}>
          <Bands n={bands()} />
          <table class="rows" style={{ 'margin-top': '6px' }}>
            <thead><tr><th>City</th><th class="n fit">{NAMES[by()][0]}</th><th>Band</th><th class="n fit">PM2.5</th><th class="n fit" title="Average of the past month">Month</th></tr></thead>
            <tbody><For each={cities().slice(0, 18)}>{({ c, v, n }) => (
              <tr class="go" onClick={() => chooseCity(c)}>
                <td class="cut"><button style={{ color: 'var(--cyan)' }}>{c.name}</button> <span class="dim">{c.iso3}</span></td><td class={`n fit ${by() === 'aqi' ? airTone(n) : lost(n) ? 'dim' : 'calc'}`} title={lost(n) ? airWords(n) : undefined}>{by() === 'aqi' ? airText(n) : lost(n) ? '?' : num(v)}</td>
                <td class="cut dim">{airBand(n)}</td><td class={`n fit ${doubted(n) ? 'dim' : 'calc'}`}>{doubted(n) ? '?' : num(n?.pm25)}</td><td class="n fit dim">{aqi(n?.aqNorm)}</td>
              </tr>
            )}</For></tbody>
          </table>
          <Show when={unsure().length}><p class="note">Not counted: {unsure().map((x) => x.c.name).join(', ')}. The model has the air there thick with dust or smoke, but an airport nearby sees too far for that.</p></Show>
          </Show>
        </section>
        <Show when={(past.latest?.[`aqi.${worst()?.id}`]?.length ?? 0) > 20}>
          <TimeChart title={`${worst()!.name}, 30 days`} unit="AQI" height={104} from={now() - 30 * 86400} to={now()} min={0} tracks={[{ name: 'AQI', pts: past.latest![`aqi.${worst()!.id}`], ink: MAGENTA }]} refs={[{ v: 150, label: 'unhealthy' }]} note={doubted(cityNow(worst()!.id)) ? `${airWords(cityNow(worst()!.id))}.` : 'From the Copernicus atmosphere model, not from street-level sensors.'} />
        </Show>
      </div></div>
    </>
  )
}

function FireRow(p: { e: Ev; unit: string }) {
  return (
    <tr class="go" aria-selected={selected() === p.e.id} onClick={() => chooseEvent(p.e.id)}>
      <td class="cut"><button style={{ color: 'var(--cyan)' }}>{fireAt(p.e.title, countryName(p.e.iso3))}</button><Show when={!theatre()}> <span class="dim">{p.e.iso3}</span></Show></td><td class={`n fit l${Math.max(1, p.e.level)}`}>{num(p.e.mag)} {p.unit}</td><td class="n fit dim">{span(now() - p.e.t0)}</td>
    </tr>
  )
}

const BAND = ['Good', 'Moderate', 'Sensitive groups', 'Unhealthy', 'Very unhealthy', 'Hazardous']
export function Bands(p: { n: number[]; bare?: boolean }) {
  const sum = () => p.n.reduce((a, b) => a + b, 0) || 1
  return (
    <div style={{ 'margin-top': p.bare ? 0 : '6px' }}>
      <div class="bars" style={{ height: p.bare ? '7px' : '9px' }}><For each={p.n}>{(n, i) => <Show when={n}><i title={`${BAND[i()]}: ${n}`} style={{ flex: n / sum(), background: pen.air[i()] }} /></Show>}</For></div>
      <Show when={!p.bare}><div class="legend" style={{ 'flex-wrap': 'wrap', 'margin-top': '4px', color: 'var(--dim)', 'font-size': '10px', gap: '2px 12px' }}><For each={p.n}>{(n, i) => <span><i style={{ width: '8px', height: '8px', background: pen.air[i()] }} />{BAND[i()]} {n}</span>}</For></div></Show>
    </div>
  )
}

const inside = (iso3: string, lat: number, lon: number) => boot()?.ids[countryAt(lat, lon)] === iso3
