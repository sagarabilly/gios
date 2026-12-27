import { createEffect, createMemo, createResource, createSignal, For, Show } from 'solid-js'
import type { Airports, Faa, Metar, Sigmet } from '../lib/types'
import { airportName, CATEGORIES, CATEGORY, feet, flightLevel, grave, hazard, inCountry, odd, warning, weatherWords } from '../lib/flying'
import { compass, km, num, span, stamp, the } from '../lib/fmt'
import { port, setPort } from '../lib/chosen'
import { sky } from '../lib/sky'
import { distance } from '../lib/sphere'
import { asleep, beat, city, countryName, data, get, now, place, stale, theatre } from '../state'
import { Choice, Key, lines, Out } from '../ui/bits'
import { lookAt } from '../ui/Scope'

type Sort = 'worst' | 'known' | 'windy' | 'hot' | 'cold'

/** Weather at airports and the warnings issued to aircraft. */
export function Flying() {
  const metar = data<Metar>('metar')
  const ports = data<Airports>('airports')
  const warn = data<Sigmet[]>('sigmet')
  const faa = data<Faa[]>('faa')
  const [sort, setSort] = createSignal<Sort | null>(null)
  const [q, setQ] = createSignal('')
  const [pointed, setPointed] = createSignal(port())
  let own = false
  createEffect(() => { const p = port(); if (own) own = false; else setPointed(p) })
  const by = (): Sort => sort() ?? (theatre() ? 'known' : 'worst')
  /** Row numbers of the airports in view. */
  const here = createMemo(() => {
    const m = metar(), a = ports(), c = city()
    if (!m) return []
    if (c) return m.id.map((_, i) => i).filter((i) => distance(c.lat, c.lon, m.lat[i], m.lon[i]) < 400)
    return theatre() ? (a ? inCountry(m, a, theatre()!) : []) : m.id.map((_, i) => i)
  })
  const count = createMemo(() => {
    const n: Record<string, number> = {}
    for (const i of here()) n[metar()!.cat[i]] = (n[metar()!.cat[i]] ?? 0) + 1
    return n
  })
  const told = () => CATEGORIES.reduce((a, c) => a + (count()[c] ?? 0), 0)
  const found = createMemo(() => {
    const m = metar(), a = ports(), words = q().trim().toLowerCase().split(/\s+/).filter(Boolean)
    if (!m || !words.length) return null
    return m.id.map((_, i) => i).filter((i) => { const x = a?.[m.id[i]], s = `${m.id[i]} ${x?.[1] ?? ''} ${x?.[0] ?? ''} ${countryName(x?.[2])}`.toLowerCase(); return words.every((w) => s.includes(w)) })
      .sort((x, y) => Number(m.id[y].toLowerCase() === words[0] || a?.[m.id[y]]?.[1].toLowerCase() === words[0]) - Number(m.id[x].toLowerCase() === words[0] || a?.[m.id[x]]?.[1].toLowerCase() === words[0]) || Number(!!a?.[m.id[y]]?.[1]) - Number(!!a?.[m.id[x]]?.[1]))
  })
  const rows = createMemo(() => {
    const m = metar()
    if (!m) return []
    if (found()) return found()!.slice(0, 60)
    const rank = (i: number) => CATEGORIES.indexOf(m.cat[i] as 'VFR')
    const served = (i: number) => (ports()?.[m.id[i]]?.[1] ? 1 : 0)
    const l = [...here()]
    const key: Record<Sort, (i: number) => number> = { worst: (i) => rank(i) * 10 + served(i) * 5 - (m.vis[i] ?? 16) / 8, known: () => 0, windy: (i) => (odd(m, 'spd', i) ? -1 : (m.gust[i] ?? m.spd[i] ?? -1)), hot: (i) => (odd(m, 'temp', i) ? -99 : (m.temp[i] ?? -99)), cold: (i) => (odd(m, 'temp', i) ? -99 : -(m.temp[i] ?? 99)) }
    const list = by() === 'known' ? l.slice(0, 60) : l.sort((a, b) => key[by()](b) - key[by()](a)).slice(0, lines())
    // One that was chosen on the globe stands first, wherever it would rank.
    const own = pointed() ? m.id.indexOf(pointed()!) : -1
    return own < 0 ? list : [own, ...list.filter((i) => i !== own)]
  })
  const warnings = createMemo(() => (warn() ?? []).filter((s) => s.to > beat() && !s.later).sort((a, b) => Number(grave(b)) - Number(grave(a)) || a.haz.localeCompare(b.haz) || a.fir.localeCompare(b.fir)))
  const kinds = createMemo(() => { const m = new Map<string, number>(); for (const s of warnings()) m.set(s.haz, (m.get(s.haz) ?? 0) + 1); return [...m].sort((a, b) => b[1] - a[1]) })
  const [only, setOnly] = createSignal<string | null>(null)
  const middle = (s: Sigmet) => [s.area.reduce((a, b) => a + b[1], 0) / s.area.length, s.area.reduce((a, b) => a + b[0], 0) / s.area.length] as const
  return (
    <>
      <div class="head"><h2>Airports</h2><span class="dim cut">{place() || 'Worldwide'}</span><span class="fill" /><Choice<Sort> label="Sort" value={by()} onPick={setSort} options={[['worst', 'Worst'], ['known', 'Known'], ['windy', 'Wind'], ['hot', 'Hot'], ['cold', 'Cold']]} /></div>
      <div class="scroll"><div class="page">
        <div class="quad">
          <div><span>Airports reporting</span><b>{metar() ? num(here().length) : '–'}</b></div>
          <div><span>Fly by sight</span><b>{told() ? `${num(((count().VFR ?? 0) / told()) * 100)}%` : '–'}</b></div>
          <div><span>Instruments only</span><b class={((count().IFR ?? 0) + (count().LIFR ?? 0)) > told() * 0.2 ? 'l2' : ''}>{told() ? num((count().IFR ?? 0) + (count().LIFR ?? 0)) : '–'}</b></div>
          <div><span>Warnings in the air</span><b>{warnings().length || (warn() && !asleep('sigmet') ? 0 : '–')}</b></div>
          <div><span>Aircraft in the air</span><b>{sky() && beat() - sky()!.t < 3600 ? num(sky()!.lat.length) : '–'}</b></div>
        </div>
        <Show when={told()}>
          <div>
            <div class="bars" style={{ height: '9px' }}><For each={CATEGORIES}>{(c) => <Show when={count()[c]}><i title={`${CATEGORY[c].name}: ${count()[c]}`} style={{ flex: count()[c], background: CATEGORY[c].ink, opacity: c === 'VFR' ? 0.55 : 1 }} /></Show>}</For></div>
            <div class="swatches dim" style={{ 'margin-top': '3px', 'font-size': '10px' }}><For each={CATEGORIES}>{(c) => <span title={CATEGORY[c].about}><i style={{ background: CATEGORY[c].ink }} />{CATEGORY[c].name} {num(count()[c] ?? 0)}</span>}</For><span>not told {num(here().length - told())}</span></div>
          </div>
        </Show>
        <section>
          <div class="row"><h3>{stale('metar') ? `Airports ${stale('metar')} ago, measured` : 'Airports now, measured'}</h3><span class="fill" /><input class="field" style={{ width: '210px' }} type="text" placeholder="Find: CGK, Heathrow, Kenya" aria-label="Find an airport" spellcheck={false} value={q()} onInput={(e) => setQ(e.currentTarget.value)} /></div>
          <table class="rows" style={{ 'margin-top': '4px' }}>
            <thead><tr><th class="fit">Code</th><th>Airport</th><th class="fit">Flying</th><th class="n fit">°C</th><th class="n fit">Wind, kt</th><th class="n fit">Sight</th><th class="n fit">Cloud base</th><th style={{ width: '20%' }}>Weather</th></tr></thead>
            <tbody><For each={rows()} fallback={<tr><td colspan="8" class="dim all">{found() ? 'No reporting airport matches.' : metar() ? `No airport ${place() ? `in ${the(place())} ` : ''}shares its report.` : asleep('metar') ? 'The airport reports have not arrived lately.' : 'Waiting for the airport reports.'}</td></tr>}>{(i) => {
              const m = metar()!, id = m.id[i], c = CATEGORY[m.cat[i]]
              return (
                <>
                  <tr class="go" aria-expanded={port() === id} aria-selected={port() === id} onClick={() => { own = true; setPort(port() === id ? null : id); if (port()) lookAt(m.lat[i], m.lon[i], 0.25) }}>
                    <td class="fit code" style={{ color: 'var(--cyan)' }}>{ports()?.[id]?.[1] || id}</td><td class="cut">{airportName(ports(), id)} <span class="dim">{ports()?.[id]?.[2]}</span></td>
                    <td class="fit" style={{ color: c?.ink ?? 'var(--dim)' }}>{c?.name ?? 'not told'}</td><td class="n fit">{odd(m, 'temp', i) ? <span class="dim" title="The airports around say something very different">{num(m.temp[i])} ?</span> : num(m.temp[i])}</td>
                    <td class="n fit">{m.spd[i] === null ? '–' : `${num(m.spd[i])}${m.gust[i] ? `, ${num(m.gust[i])}` : ''}`} <span class="dim">{m.dir[i] === null || !m.spd[i] ? '' : compass(m.dir[i]!)}</span></td>
                    <td class="n fit">{m.vis[i] === null ? '–' : m.vis[i]! >= 10 ? '10 km+' : km(m.vis[i]!)}</td><td class="n fit">{m.ceil[i] === null ? <span class="dim">–</span> : feet(m.ceil[i]!)}</td><td class="cut dim">{weatherWords(m.wx[i])}</td>
                  </tr>
                  <Show when={port() === id}><tr><td colspan="8" class="all" style={{ background: 'var(--raise)', padding: '6px 9px 8px' }}><Port i={i} m={m} ports={ports()} /></td></tr></Show>
                </>
              )
            }}</For></tbody>
          </table>
          <Show when={found() && found()!.length > 60}><p class="note">The first 60 of {num(found()!.length)}.</p></Show>
        </section>

        <section>
          <div class="row"><h3>Warnings to aircraft{warnings().length ? `, ${warnings().length}` : ''}</h3><span class="fill" /><Show when={only()}><Key onPress={() => setOnly(null)}>All kinds</Key></Show></div>
          <div class="keys" style={{ margin: '4px 0' }}><For each={kinds()}>{([h, n]) => <Key on={only() === h} onPress={() => setOnly(only() === h ? null : h)}>{hazard(h)} {n}</Key>}</For></div>
          <table class="rows">
            <thead><tr><th>Hazard</th><th>Region</th><th class="fit">Between</th><th class="n fit">Until</th></tr></thead>
            <tbody><For each={warnings().filter((s) => !only() || s.haz === only()).slice(0, only() ? 80 : 26)} fallback={<tr><td colspan="4" class="dim all">{warn() ? asleep('sigmet') ? 'Not known right now.' : 'None in force.' : 'Not received yet.'}</td></tr>}>{(s) => (
              <tr class="go" title={s.raw} onClick={() => lookAt(...middle(s), 0.6)}><td class="cut"><button class={grave(s) ? 'l2' : 'pick'}>{warning(s)}</button></td><td class="cut dim">{s.fir}</td><td class="fit">{[flightLevel(s.base), flightLevel(s.top)].filter(Boolean).join(' and ') || '–'}</td><td class="n fit dim">{s.from > now() ? `from ${stamp(s.from).split(', ')[1]}` : `${span(s.to - now())} left`}</td></tr>
            )}</For></tbody>
          </table>
          <p class="note" style={{ 'margin-top': '4px' }}>SIGMETs, drawn on the globe, with the forecast place of an ash cloud in magenta. FL350 is 35,000 feet of pressure altitude, 10.7 km up.</p>
        </section>

        <Show when={!theatre() || theatre() === 'USA'}>
          <section>
            <h3>Delays and closures, United States</h3>
            <table class="rows" style={{ 'margin-top': '3px' }}><tbody><For each={faa()} fallback={<tr><td class="dim all">{faa() ? asleep('faa') ? 'Not known right now.' : 'The FAA lists none.' : 'Not received yet.'}</td></tr>}>{(f) => <tr><td class="fit code">{f.apt}</td><td class="fit l2">{f.kind}</td><td class="cut" title={f.why}>{[f.why, f.extent].filter(Boolean).join('. ')}</td><td class="n fit dim">{f.until}</td></tr>}</For></tbody></table>
          </section>
        </Show>
        <p class="note">For interest only, never for planning a flight. Reports and warnings come from the world’s weather offices through <Out url="https://aviationweather.gov/">aviationweather.gov</Out> (NOAA), delays from the <Out url="https://nasstatus.faa.gov/">FAA</Out>, aircraft from the volunteers of the <Out url="https://opensky-network.org/">OpenSky Network</Out>.</p>
      </div></div>
    </>
  )
}

/** One airport: its report as sent, in words, and its forecast. */
function Port(p: { i: number; m: Metar; ports?: Airports }) {
  const id = () => p.m.id[p.i]
  const [taf] = createResource(id, (x) => get<{ raw: string }>(`/api/taf/${x}`).catch(() => null))
  const damp = () => { const t = p.m.temp[p.i], d = p.m.dew[p.i]; return t === null || d === null ? null : 100 * Math.exp((17.625 * d) / (243.04 + d) - (17.625 * t) / (243.04 + t)) }
  return (
    <div style={{ display: 'grid', gap: '5px' }}>
      <div class="row" style={{ 'flex-wrap': 'wrap', gap: '2px 14px' }}>
        <b>{airportName(p.ports, id())}</b><span class="dim">{countryName(p.ports?.[id()]?.[2])}, {id()}</span>
        <span>{CATEGORY[p.m.cat[p.i]]?.about}</span>
        <Show when={damp() !== null}><span>humidity <span class="calc">{num(damp())}%</span></span></Show>
        <Show when={p.m.qnh[p.i]}><span>{num(p.m.qnh[p.i])} hPa</span></Show>
        <span class="dim">{span(now() - p.m.at[p.i])} old</span>
      </div>
      <p class="code wrap">{p.m.raw[p.i]}</p>
      <Show when={taf.latest?.raw} fallback={<p class="dim">{taf.loading ? 'Asking for the forecast' : 'This airport publishes no forecast.'}</p>}><p class="code wrap" style={{ 'white-space': 'pre-wrap' }}>{taf.latest!.raw}</p></Show>
    </div>
  )
}
