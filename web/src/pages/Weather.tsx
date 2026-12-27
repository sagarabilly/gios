import { createMemo, createSignal, For, Show } from 'solid-js'
import type { Airports, Buoys, City, CityNow, Ev, Judged, Metar } from '../lib/types'
import { airportName, inCountry, odd } from '../lib/flying'
import { compass, coords, km, measure, num, plural, signed, sky, span, the } from '../lib/fmt'
import { unheard } from '../lib/spell'
import { beat, boot, chooseCity, chooseEvent, city, cityNow, countryName, data, events, inScope, layers, none, now, place, rev, selected, setLayer, stale, theatre, warners } from '../state'
import { Badge, Choice, Key } from '../ui/bits'
import { lookAt } from '../ui/Scope'

type Sort = 'temp' | 'off' | 'wind' | 'rain'

/** Storms, floods, official warnings and conditions in every monitored city. */
export function Weather() {
  const [sort, setSort] = createSignal<Sort>('off')
  const live = (kind: Ev['kind']) => {
    rev()
    theatre()
    city()
    return [...events.values()].filter((e) => e.kind === kind && inScope(e) && (e.open || e.t1 > beat() - 86400) && e.t0 < beat() + 3 * 86400).sort((a, b) => b.level - a.level || b.t0 - a.t0)
  }
  const storms = createMemo(() => live('storm'))
  const floods = createMemo(() => live('flood'))
  const warnings = createMemo(() => live('weather'))
  const droughts = createMemo(() => live('drought'))
  const by = createMemo(() => {
    const m = new Map<string, [number, number]>()
    for (const e of [...warnings(), ...floods()]) if (e.iso3) {
      const t = m.get(e.iso3) ?? m.set(e.iso3, [0, 0]).get(e.iso3)!
      t[0]++
      if (e.level >= 2) t[1]++
    }
    return [...m].sort((a, b) => b[1][1] - a[1][1] || b[1][0] - a[1][0]).slice(0, 14)
  })
  const cities = createMemo(() => {
    const list = (boot()?.theatres ?? []).filter((t) => !theatre() || t.iso3 === theatre()).flatMap((t) => t.cities).map((c) => ({ c, n: cityNow(c.id) })).filter((x): x is { c: City; n: CityNow } => !!x.n && x.n.temp != null)
    const off = (n: CityNow) => (n.norm == null ? 0 : n.temp! - n.norm)
    const key: Record<Sort, (n: CityNow) => number> = { temp: (n) => n.temp!, off: (n) => Math.abs(off(n)), wind: (n) => n.wind ?? 0, rain: (n) => n.rain ?? 0 }
    return list.sort((a, b) => key[sort()](b.n) - key[sort()](a.n)).slice(0, 16)
  })
  return (
    <>
      <div class="head"><h2>Weather</h2><span class="fill" />
        <span class="dim">On the globe</span>
        <Choice label="Forecast field" value={layers.field} onPick={(v) => setLayer('field', v)} options={[['none', 'Off'], ['temp', 'Temp'], ['rain', 'Rain'], ['wind', 'Wind'], ['press', 'Pressure']] as const} />
      </div>
      <div class="scroll"><div class="page">
        <section>
          <h3>Tropical cyclones</h3>
          <For each={storms()} fallback={<p class="note" style={{ 'margin-top': '4px' }}>{none(`None active ${place() ? `near ${the(place())}` : 'anywhere, according to GDACS and the US hurricane centre'}.`, 'storm')}</p>}>{(e) => <Storm e={e} />}</For>
        </section>
        <div class="two">
          <List title="Official warnings" list={warnings()} empty={silent(theatre())} />
          <div style={{ display: 'grid', gap: '14px', 'align-content': 'start' }}>
            <List title="Floods" list={floods()} empty={none('No flood is listed.', 'flood')} most={8} />
            <List title="Droughts" list={droughts()} empty={none('No drought alert is listed.', 'drought')} most={5} />
          </div>
        </div>
        <Show when={!theatre() && by().length}>
          <section>
            <h3>Warnings and floods by country</h3>
            <div style={{ display: 'grid', 'grid-template-columns': 'repeat(auto-fill, minmax(190px, 1fr))', gap: '0 14px', 'margin-top': '4px' }}>
              <For each={by()}>{([iso, [n, hard]]) => (
                <div style={{ display: 'grid', 'grid-template-columns': '1fr 70px 26px', gap: '7px', height: '17px', 'align-items': 'center' }}>
                  <span class="cut">{countryName(iso)}</span>
                  <span style={{ display: 'flex', height: '7px', gap: '1px' }}><i style={{ width: `${(hard / by()[0][1][0]) * 100}%`, background: 'var(--amber)' }} /><i style={{ width: `${((n - hard) / Math.max(...by().map((x) => x[1][0]))) * 100}%`, background: 'var(--slate)' }} /></span>
                  <span class="n">{n}</span>
                </div>
              )}</For>
            </div>
            <p class="note" style={{ 'margin-top': '6px' }}>Amber marks cautions. Countries differ in how freely they warn and in whether they share their feed, so this does not rank danger.<Show when={mute().length}> Nothing has ever come from {new Intl.ListFormat('en-GB').format(mute())}.</Show></p>
          </section>
        </Show>
        <Measured />
        <Show when={cities().length}><section>
          <div style={{ display: 'flex', 'align-items': 'center', gap: '8px' }}><h3 style={{ flex: 1 }}>Cities now, modelled</h3><Choice<Sort> label="Sort" value={sort()} onPick={setSort} options={[['off', 'Unusual'], ['temp', 'Hot'], ['wind', 'Windy'], ['rain', 'Wet']]} /></div>
          <table class="rows" style={{ 'margin-top': '5px' }}>
            <thead><tr><th>City</th><th class="n fit">°C</th><th class="n fit" title="Against the past 30 days at this hour">vs month</th><th>Sky</th><th class="n fit">Wind, kt</th><th class="n fit">Rain, mm/h</th></tr></thead>
            <tbody><For each={cities()}>{({ c, n }) => (
              <tr class="go" onClick={() => chooseCity(c)}>
                <td class="cut"><button style={{ color: 'var(--cyan)' }}>{c.name}</button></td><td class="n fit calc">{num(n.temp, 1)}</td><td class="n fit calc">{n.norm == null ? '–' : signed(n.temp! - n.norm, 1)}</td>
                <td class="cut dim">{sky(n.code)}</td><td class="n fit calc">{num(n.wind)} <span class="dim">{n.dir == null ? '' : compass(n.dir)}</span></td><td class="n fit calc">{num(n.rain, 1)}</td>
              </tr>
            )}</For></tbody>
          </table>
        </section></Show>
        <Show when={layers.field !== 'none'}><p class="note">The coloured field is a NOAA GFS forecast, not a measurement. <Key onPress={() => setLayer('isobars', !layers.isobars)}>{layers.isobars ? 'Hide' : 'Show'} pressure lines</Key></p></Show>
      </div></div>
    </>
  )
}
/** The extremes that instruments read right now, on land and at sea. */
function Measured() {
  const metar = data<Metar>('metar')
  const ports = data<Airports>('airports')
  const buoys = data<Buoys>('buoys')
  const here = createMemo(() => (metar() && ports() && theatre() ? inCountry(metar()!, ports()!, theatre()!) : null))
  const top = (all: number[] | undefined, k: Judged | 'vis', s: 1 | -1) => { const m = metar(), v = m?.[k]; return (here() ? [...here()!].filter((i) => v![i] !== null && (k === 'vis' || !odd(m!, k, i))).sort((a, b) => (v![b]! - v![a]!) * s) : (all ?? [])).slice(0, 6) }
  const waves = createMemo(() => { const b = buoys(); return b ? b.wave.map((v, i) => [v, i] as const).filter((x): x is readonly [number, number] => x[0] !== null).sort((x, y) => y[0] - x[0]).slice(0, 6).map((x) => x[1]) : [] })
  const Col = (p: { name: string; rows: number[]; v: (i: number) => string }) => (
    <section>
      <h3>{p.name}</h3>
      <table class="rows" style={{ 'margin-top': '2px' }}><tbody><For each={p.rows} fallback={<tr><td class="dim">{metar() ? 'No report' : 'Not received yet'}</td></tr>}>{(i) => <tr class="go" title={metar()!.raw[i]} onClick={() => lookAt(metar()!.lat[i], metar()!.lon[i], 0.3)}><td class="cut">{airportName(ports(), metar()!.id[i])} <span class="dim">{theatre() ? '' : ports()?.[metar()!.id[i]]?.[2]}</span></td><td class="n fit">{p.v(i)}</td></tr>}</For></tbody></table>
    </section>
  )
  return (
    <section>
      <h3>Measured {stale('metar') ? `${stale('metar')} ago` : 'now'}{metar() ? `, at ${num(here()?.length ?? metar()!.id.length)} airports${!theatre() && buoys() ? ` and ${num(buoys()!.id.length)} buoys` : ''}` : ''}</h3>
      <div class="three" style={{ 'margin-top': '5px' }}>
        <Col name="Hottest" rows={top(metar()?.hot, 'temp', 1)} v={(i) => `${num(metar()!.temp[i])}°C`} />
        <Col name="Coldest" rows={top(metar()?.cold, 'temp', -1)} v={(i) => `${num(metar()!.temp[i])}°C`} />
        <Col name="Windiest" rows={top(metar()?.windy, 'spd', 1)} v={(i) => `${num(metar()!.spd[i])} kt`} />
        <Col name="Lowest pressure" rows={top(metar()?.low, 'qnh', -1)} v={(i) => `${num(metar()!.qnh[i])} hPa`} />
        <Col name="Highest pressure" rows={top(metar()?.high, 'qnh', 1)} v={(i) => `${num(metar()!.qnh[i])} hPa`} />
        <Show when={!theatre()} fallback={<Col name="Shortest sight" rows={top(metar()?.murky, 'vis', -1)} v={(i) => (metar()!.vis[i]! >= 10 ? '10 km+' : km(metar()!.vis[i]!))} />}>
          <section>
            <h3>Highest waves</h3>
            <table class="rows" style={{ 'margin-top': '2px' }}><tbody><For each={waves()} fallback={<tr><td class="dim">Not received yet</td></tr>}>{(i) => <tr class="go" onClick={() => lookAt(buoys()!.lat[i], buoys()!.lon[i], 0.4)}><td class="cut">{coords(buoys()!.lat[i], buoys()!.lon[i], 0)} <span class="dim">{buoys()!.id[i]}</span></td><td class="n fit">{num(buoys()!.wave[i], 1)} m</td></tr>}</For></tbody></table>
          </section>
        </Show>
      </div>
    </section>
  )
}

const silent = (iso: string | null) => (iso && !warners().has(iso) ? `GIOS has never received a warning from ${the(countryName(iso))}. Many weather services do not pass theirs on to the World Meteorological Organization, so there may be some that GIOS cannot see. Ask the national weather service.` : none('No warning is in force.', 'weather'))
/** Watched countries that no warning ever came from. */
const mute = () => (boot()?.theatres ?? []).filter((t) => !warners().has(t.iso3)).map((t) => t.short)

function Storm(p: { e: Ev }) {
  const next = () => p.e.track?.filter((x) => x.t > now()) ?? []
  return (
    <button class="rel" style={{ display: 'grid', 'grid-template-columns': '1fr auto', gap: '2px 10px', width: '100%' }} aria-current={selected() === p.e.id} onClick={() => chooseEvent(p.e.id)}>
      <b class={`l${Math.max(1, p.e.level)}`} style={{ 'font-weight': 400, 'font-size': '14px' }}>{p.e.title}</b><b class="mono" style={{ 'font-size': '14px' }}>{measure(p.e)}</b>
      <span class="dim">{p.e.why ?? 'No alert level'}{p.e.iso3 ? `. Nearest land ${countryName(p.e.iso3)}` : ''}</span><span class="dim mono">{unheard(p.e, now()) ? `last told ${span(unheard(p.e, now()))} ago` : `${span(now() - p.e.t0)} old`}</span>
      <Show when={next().length}><span class="calc" style={{ 'grid-column': '1 / -1' }}>Forecast track to {span(next()[next().length - 1].t - now())} ahead is drawn in magenta.</span></Show>
    </button>
  )
}

export function List(p: { title: string; list: Ev[]; empty: string; most?: number }) {
  const [all, setAll] = createSignal(false)
  const most = () => (all() ? 300 : (p.most ?? 16))
  return (
    <section>
      <h3>{p.title}{p.list.length ? `, ${p.list.length}` : ''}</h3>
      <ul style={{ 'margin-top': '3px' }}>
        <For each={p.list.slice(0, most())} fallback={<li class="note">{p.empty}</li>}>{(e) => (
          <li><button style={{ display: 'flex', gap: '8px', width: '100%', height: '18.5px', 'align-items': 'center' }} aria-current={selected() === e.id} title={e.why} onClick={() => chooseEvent(e.id)}>
            <span class={`cut l${Math.max(1, e.level)}`} style={{ flex: 1 }}>{e.title}</span><Show when={e.level >= 3}><Badge level={e.level} /></Show><span class="dim mono" style={{ 'font-size': '11px' }}>{e.t0 > now() ? `in ${span(e.t0 - now())}` : span(now() - e.t0)}</span>
          </button></li>
        )}</For>
      </ul>
      <Show when={p.list.length > (p.most ?? 16)}><button class="swap" style={{ color: 'var(--cyan)', height: '18.5px' }} onClick={() => setAll(!all())}>{all() ? 'Show fewer' : `Show all ${plural(p.list.length, 'entry', 'entries')}`}</button></Show>
    </section>
  )
}
