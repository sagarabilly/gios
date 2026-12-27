import { createEffect, createMemo, createResource, createSignal, For, Match, on, Show, Switch } from 'solid-js'
import type { Airport, Board, FlightOf, Metar, Seen, Series, Sky, Slot } from '../lib/types'
import { airView, boardAt, flightAsks, flightNo, lookUp, plane, setAirView, setBoardAt, setFlightNo, setPlane, setPort, type AirView } from '../lib/chosen'
import { ago, clock, compass, num, plural, span, the, utc } from '../lib/fmt'
import { countryAt } from '../lib/countries'
import { CATEGORY, weatherWords } from '../lib/flying'
import { homeIso } from '../lib/home'
import { ALARM, code, course, craft, dimmed, feetOf, HOLE, hubRow, hubs, inTheAir, isFresh, knots, lost, newer, reckon, rowOf, setTailing, sky, soon, tailing, ticket, trail, untilLanding, type Craft } from '../lib/sky'
import { distance } from '../lib/sphere'
import { stretches } from '../lib/ticks'
import { asleep, beat, boot, city, countryName, data, fed, get, live, now, place, setPage, theatre } from '../state'
import { TimeChart, type Pt } from '../ui/chart'
import { Choice, Key, lines, Live, Out, sorted, Th, type Order } from '../ui/bits'
import { fitAll, lookAt } from '../ui/Scope'

const VIEWS: readonly (readonly [AirView, string])[] = [['air', 'In the air'], ['board', 'Airport board'], ['busy', 'Busiest'], ['special', 'Alarms and military']]

const isoOf = (icao: string) => { const i = hubRow(icao); return i === undefined ? '' : hubs()!.iso3[i] }

/** The number a country has on the map of countries. */
const idOf = (iso: string) => Number(Object.entries(boot()?.ids ?? {}).find(([, x]) => x === iso)?.[0] ?? 0)
const over = (lat: number, lon: number) => countryName(boot()?.ids[countryAt(lat, lon)]) || 'open sea'

/** Aircraft live: where they are, come from and go to, and what is due at an airport. */
export function Flights() {
  const f = sky
  const [series] = createResource(() => [theatre(), fed('opensky')] as const, ([iso]) => get<Series>(`/api/series?names=${iso ? `flights.${iso}` : 'flights'}&from=${now() - 2 * 86400}&max=200`).catch(() => ({}) as Series))
  const here = createMemo(() => rowsHere(f()))
  const known = () => here().filter((i) => f()!.dst[i]).length
  return (
    <>
      <div class="head"><h2>Flights</h2><span class="dim cut">{place() || 'Worldwide'}</span><span class="fill" /><Choice<AirView> label="Show" value={airView()} onPick={setAirView} options={VIEWS} /></div>
      <div class="scroll"><div class="page">
        <Show when={live()} fallback={<p class="note">Aircraft are shown live only. Return to live to see them.</p>}>
          <Show when={plane()} keyed>{(hex) => <Card hex={hex} />}</Show>
          <Find />
          <Switch>
            <Match when={airView() === 'air'}>
              <div class="quad">
                <div><span>{city() ? `Within 300 km of ${the(place())}` : place() ? `Over, to or from ${the(place())}` : 'In the air and heard'}</span><b><Live v={f() ? num(here().length) : '–'} /></b></div>
                <div><span>With a known route</span><b>{here().length ? `${num((known() / here().length) * 100)}%` : '–'}</b></div>
                <div><span>World picture</span><b>{f() ? ago(f()!.t, now()) : '–'}<small>{f() && now() - f()!.t > 45 ? 'old' : ''}</small></b></div>
                <div><span>Where you zoom in</span><b class={isFresh() ? 'good' : ''}>{isFresh() ? 'live' : 'closer'}<small>{isFresh() ? `${isFresh()!.sky.ac.length} heard` : 'for every 10 s'}</small></b></div>
              </div>
              <Show when={dimmed()}><p class="l2">{dimmed()}</p></Show>
              <List rows={here()} />
              <Show when={(series.latest?.[theatre() ? `flights.${theatre()}` : 'flights']?.length ?? 0) > 3}>
                <TimeChart title={`Aircraft ${theatre() ? `over ${the(countryName(theatre()))}` : 'located worldwide'}, two days`} height={72} from={now() - 2 * 86400} to={now()} min={0} tracks={[{ name: 'Aircraft', pts: series.latest![theatre() ? `flights.${theatre()}` : 'flights'] as Pt[], area: true }]} />
              </Show>
            </Match>
            <Match when={airView() === 'board'}><Departures /></Match>
            <Match when={airView() === 'busy'}><Busy /></Match>
            <Match when={airView() === 'special'}><Special /></Match>
          </Switch>
          <p class="note">Positions are what aircraft themselves send out, heard by volunteers: the whole world every 16 minutes from the <Out url="https://opensky-network.org/">OpenSky Network</Out>, and what you look at from near every few seconds from <Out url="https://adsb.fi/">adsb.fi</Out>. Between two reports GIOS moves them on along their course. Where a flight comes from and goes to is the usual route of its call sign, from the free table of <Out url="https://github.com/vradarserver/standing-data">Virtual Radar Server</Out>, not a flight plan. Over oceans and where no volunteer lives, nothing is heard. Never use this for planning a flight.</p>
        </Show>
      </div></div>
    </>
  )
}

/** Rows of the aircraft that belong to what is being looked at. */
function rowsHere(f: Craft | undefined): number[] {
  if (!f) return []
  const c = city(), iso = theatre(), id = iso ? idOf(iso) : 0
  const all = f.lat.map((_, i) => i)
  if (c) return all.filter((i) => distance(c.lat, c.lon, f.lat[i], f.lon[i]) < 300)
  return iso ? all.filter((i) => countryAt(f.lat[i], f.lon[i]) === id || isoOf(f.org[i]) === iso || isoOf(f.dst[i]) === iso) : all
}
/** Minutes until the plane in this row lands, or nothing if its goal is unknown. */
function left(f: Craft, i: number): number | null {
  const p = f.ports[f.dst[i]]
  return p ? untilLanding(distance(...reckon(f, i, now()), p.lat, p.lon), f.spd[i], f.alt[i]) : null
}
export function choosePlane(hex: string, at?: [number, number] | null) {
  setPlane(hex)
  if (at) lookAt(at[0], at[1], 0.3)
}

// ------------------------------------------------------------------ search

let opened = 0
function Find() {
  const [q, setQ] = createSignal(flightNo())
  const asked = flightNo, setAsked = setFlightNo
  createEffect(on(flightNo, (n) => n && setQ(n), { defer: true }))
  const [found] = createResource(() => (asked() ? ([asked(), flightAsks()] as const) : null), ([n]) => get<FlightOf[]>(`/api/flight/${n}`).catch((e) => String((e as Error).message)))
  const flights = () => (Array.isArray(found.latest) ? found.latest : [])
  // If only one of them flies, that is the one that was meant. Whoever comes back to this page later may have chosen another since.
  createEffect(on(() => !found.loading && found.latest, () => {
    if (found.loading || opened === flightAsks()) return
    opened = flightAsks()
    const l = flights().map(inTheAir).filter((x) => x !== null)
    if (l.length === 1) choosePlane(l[0].hex, l[0].at)
    else setPlane(null)
  }))
  const go = () => {
    const n = q().toUpperCase().replace(/[^A-Z0-9]/g, '')
    if (!n) return void setAsked('')
    // Three or four letters alone are an airport, anything with a figure is a flight.
    const row = /^[A-Z]{3,4}$/.test(n) ? (hubs()?.iata.indexOf(n) ?? -1) : -1
    const by = row < 0 ? hubRow(n) : row
    if (by !== undefined && by >= 0) { setBoardAt(hubs()!.icao[by]); setAirView('board'); setAsked(''); return }
    lookUp(n)
  }
  const say = () => { const r = found.latest; return typeof r === 'string' ? r : r && !r.length ? 'No airline or route is known for that number. Try the code on the ticket, such as KE286, or an airport such as CGK.' : '' }
  return (
    <section>
      <form class="row" onSubmit={(e) => { e.preventDefault(); go() }}>
        <input class="field fill" type="text" placeholder="Flight number or airport: GA88, KE286, SIA12, CGK" aria-label="Find a flight or an airport" spellcheck={false} value={q()} onInput={(e) => setQ(e.currentTarget.value)} />
        <Key onPress={go}>Find</Key><Show when={asked()}><Key onPress={() => { setQ(''); setAsked('') }}>Clear</Key></Show>
      </form>
      <Show when={asked()}>
        <Show when={!found.loading} fallback={<p class="dim" style={{ 'margin-top': '4px' }}>Looking for {asked()}</p>}>
          <Show when={say()}><p class="note" style={{ 'margin-top': '4px' }}>{say()}</p></Show>
          <For each={flights()}>{(x) => (
            <div class="rel row" style={{ gap: '10px' }}>
              <b class="mono" style={{ 'font-size': '13px' }}>{ticket(x.call, x.airline) || x.call}</b>
              <span class="cut fill">{x.airline?.name}{x.route.length ? <span class="dim"> {x.route.map((a) => a.city || a.name).join(' to ')}</span> : ''}</span>
              <Show when={inTheAir(x)} fallback={<span class="dim">not in the air, or not heard</span>}>{(p) => (
                <><span>{p().ground ? 'on the ground' : [p().ft !== null && `${num(p().ft)} ft`, p().kt !== null && `${num(p().kt)} kt`].filter(Boolean).join(', ') || 'in the air'}<Show when={now() - p().heard > 90}><span class="dim"> {ago(p().heard, now())} ago</span></Show></span><Key onPress={() => choosePlane(p().hex, p().at)}>Show it</Key></>
              )}</Show>
            </div>
          )}</For>
        </Show>
      </Show>
    </section>
  )
}

// ------------------------------------------------------------ one aircraft

function Card(p: { hex: string }) {
  const i = () => rowOf(p.hex), f = sky
  const c = craft
  const d = () => { const x = c(); return x && !(i() >= 0 && newer(f()!, i(), x)) ? x : null } // what moves, from whoever heard it last
  const call = () => c()?.call || (i() >= 0 ? f()!.call[i()] : '')
  const line = () => c()?.airline ?? (i() >= 0 && f()!.lines[call().slice(0, 3)] ? { icao: '', name: f()!.lines[call().slice(0, 3)] } : null)
  const way = createMemo(() => { now(); return course() })
  const per = (v: number | null, unit: number) => (v === null ? null : v / unit)
  const speed = () => (d() ? d()!.gs : i() >= 0 ? per(f()!.spd[i()], 0.514444) : null)
  const feet = () => (d() ? d()!.ft : i() >= 0 ? per(f()!.alt[i()], 0.3048) : null)
  const rate = () => (d() ? d()!.vs : i() >= 0 ? (f()!.vs[i()] / 0.3048) * 60 : null)
  const track = () => (d() ? d()!.trk : i() >= 0 ? f()!.trk[i()] : null)
  const gone = () => { const w = way(); return w.at && w.from ? distance(...w.at, w.from.lat, w.from.lon) : null }
  const togo = () => { const w = way(); return w.at && w.to ? (there() ? 0 : distance(...w.at, w.to.lat, w.to.lon)) : null }
  const share = () => { const a = gone(), b = togo(); return a !== null && b !== null && a + b > 0 ? a / (a + b) : null }
  // Reckoned from where it was last heard, so that the time does not slip while nobody hears it.
  const lands = createMemo(() => {
    const x = d(), to = way().to
    const [lat, lon, t] = x ? [x.lat, x.lon, x.t - x.age] : i() >= 0 ? [f()!.lat[i()], f()!.lon[i()], f()!.t - f()!.age[i()]] : [null, null, 0]
    const left = to && lat !== null && lon !== null && speed() && !x?.ground ? untilLanding(distance(lat, lon, to.lat, to.lon), speed()! * 0.514444, (feet() ?? 36000) * 0.3048) : null
    return left === null ? null : t + left * 60
  })
  const there = () => lands() !== null && lands()! < now() - 60
  const begun = () => trail().find((x, k, l) => !x[4] && l[k - 1]?.[4])?.[0] ?? (trail()[0] && trail()[0][3] < 1200 ? trail()[0][0] : null)
  const alarm = () => ALARM[d()?.sq ?? (i() >= 0 ? f()!.sq[i()] : '')]
  const whole = () => { const w = way(); fitAll([w.from, w.to, w.at && { lat: w.at[0], lon: w.at[1] }].filter((x): x is Airport => !!x)) }
  const End = (e: { a: Airport | null; name: string; right?: boolean }) => (
    <div style={{ 'text-align': e.right ? 'right' : 'left', 'min-width': 0 }}>
      <div class="dim" style={{ 'font-size': '9.5px' }}>{e.name}</div>
      <Show when={e.a} fallback={<b class="big dim">?</b>}>{(a) => <button onClick={() => { setBoardAt(a().icao); setAirView('board'); lookAt(a().lat, a().lon, 0.3) }} title={`${a().name}. Show its board`}><b class="big pick">{a().iata || a().icao}</b></button>}</Show>
      <div class="cut">{e.a?.city || e.a?.name || 'not known'}</div>
    </div>
  )
  return (
    <section class="rel strong" style={{ padding: '7px 10px 9px' }}>
      <div class="row" style={{ 'align-items': 'baseline' }}>
        <b class="mono" style={{ 'font-size': '17px' }}>{call() || 'No call sign'}</b>
        <span class="cut fill">{[ticket(call(), c()?.airline) && `flight ${ticket(call(), c()?.airline)}`, line()?.name, c()?.mil && 'military'].filter(Boolean).join(', ')}</span>
        <Key on={tailing()} onPress={() => { const w = way(); if (!tailing() && w.at) lookAt(...w.at, 0.12); setTailing(!tailing()) }} title="Keep the globe over this aircraft">Follow</Key>
        <Key onPress={whole} disabled={!way().from && !way().at}>Whole way</Key>
        <Key class="icon" label="Close" onPress={() => setPlane(null)}>×</Key>
      </div>
      <Show when={alarm()}><p class="l2">{alarm()}</p></Show>
      <div class="dim cut">{[c()?.about || c()?.type || (i() >= 0 && f()!.type[i()]), c()?.reg || (i() >= 0 && f()!.reg[i()]), c()?.year && `built ${c()!.year}`, i() >= 0 && f()!.from[i()] && `registered in ${f()!.from[i()]}`].filter(Boolean).join(', ')}</div>
      <Show when={way().from || way().to} fallback={<p class="note" style={{ margin: '5px 0' }}>{call() ? 'No usual route is known for this call sign. Private, military and charter flights rarely have one.' : 'Without a call sign nobody can tell where it goes.'}</p>}>
        <div class="journey">
          <End a={way().from} name={begun() ? `left ${span(now() - begun()!)} ago` : 'from'} />
          <div class="leg">
            <div class="track"><i style={{ width: `${(share() ?? 0) * 100}%` }} /><svg width="16" height="16" viewBox="0 0 24 24" style={{ left: `calc(${(share() ?? 0) * 100}% - 8px)` }} aria-hidden="true"><path d="M12 2.800c.8 0 1.300.8 1.300 2V9l7.900 4.800v2l-7.900-2.300V18l2.400 1.800v1.500L12 20.300l-3.700 1V19.800L10.700 18v-4.500l-7.900 2.300v-2L10.700 9V4.800c0-1.200.5-2 1.300-2z" fill="currentColor" /></svg></div>
            <div class="row mono" style={{ 'justify-content': 'space-between', 'font-size': '10px' }}><span class="dim">{gone() === null ? '' : `${num(gone())} km flown`}</span><span class="calc">{togo() === null ? '' : `${num(togo())} km to go`}</span></div>
          </div>
          <End a={way().to} name={lands() ? '' : 'to'} right />
        </div>
        <Show when={lands()}><p class="calc" style={{ 'text-align': 'center' }}>{there() ? 'Must have landed by now,' : `Lands in about ${soon((lands()! - now()) / 60)},`} near {clock(lands()!)} on your clock, {utc(lands()!)} UTC</p></Show>
      </Show>
      <div class="quad loose" style={{ 'margin-top': '6px' }}>
        <div><span>Height</span><b><Live v={d()?.ground ? 'ground' : feet() === null ? '–' : num(feet())} /><small>{d()?.ground || feet() === null ? '' : 'ft'}</small></b></div>
        <div title={d()?.rough ? 'Worked out from the way flown' : undefined}><span>Over ground</span><b classList={{ calc: d()?.rough }}><Live v={num(speed())} /><small>{speed() === null ? '' : `kt, ${num(speed()! * 1.852)} km/h`}</small></b></div>
        <div><span>Climbs</span><b>{rate() === null ? '–' : Math.abs(rate()!) < 100 ? 'level' : `${rate()! > 0 ? '↑' : '↓'} ${num(Math.abs(rate()!))}`}<small>{rate() !== null && Math.abs(rate()!) >= 100 ? 'ft/min' : ''}</small></b></div>
        <div title={d()?.rough ? 'Worked out from the way flown' : undefined}><span>Heading</span><b classList={{ calc: d()?.rough }}>{track() === null ? '–' : `${String(Math.round(track()!) || 360).padStart(3, '0')}°`}<small>{track() === null ? '' : compass(track()!)}</small></b></div>
        <Show when={d()?.wind != null}><div title="Worked out by the aircraft itself"><span>Wind up there</span><b>{num(d()!.wind)}<small>kt from {compass(d()!.dir ?? 0)}</small></b></div></Show>
        <Show when={d()?.out != null}><div><span>Outside</span><b>{num(d()!.out)}<small>°C</small></b></div></Show>
      </div>
      <Show when={trail().length > 3}>
        <div style={{ 'margin-top': '6px' }}><TimeChart title="Height since take-off" unit="ft" height={74} min={0} gap={HOLE} from={trail()[0][0]} to={Math.max(trail().at(-1)![0], trail()[0][0] + 600)} tracks={[{ name: 'Height', pts: trail().map((x): Pt => [x[0], x[3] / 0.3048]), area: true }]} fmt={(v) => num(Math.round(v / 100) * 100)} /></div>
      </Show>
      <p class="dim" style={{ 'margin-top': '4px', 'font-size': '10px' }}>{lost() && <span class="l2">{lost()} </span>}{d() ? `Heard ${ago(d()!.t - d()!.age, now())}${now() - d()!.t + d()!.age < 45 ? '' : ' ago'}, asked for again every 6 seconds.` : i() >= 0 ? `Last heard ${ago(f()!.t - f()!.age[i()], now())} ago. ${lost() ? '' : 'Asking for its place now.'}` : lost() ? '' : 'Asking for its place now.'}{stretches(trail(), HOLE).length > 1 ? ' Where the line is faint and dashed, no receiver heard it.' : ''}</p>
    </section>
  )
}

// -------------------------------------------------------------- the list

type Col = 'call' | 'line' | 'org' | 'dst' | 'alt' | 'spd' | 'left'
function List(p: { rows: number[] }) {
  const f = sky
  const [order, setOrder] = createSignal<Order<Col>>(['left', 1])
  const [q, setQ] = createSignal('')
  const [most, setMost] = createSignal(lines())
  createEffect(on([theatre, city], () => setMost(40), { defer: true }))
  const name = (x: string) => f()?.ports[x]?.city || f()?.ports[x]?.name || ''
  const line = (i: number) => f()!.lines[f()!.call[i].slice(0, 3)] ?? ''
  const rows = createMemo(() => {
    const s = f(), w = q().toLowerCase().split(/\s+/).filter(Boolean)
    if (!s) return []
    const l = w.length ? p.rows.filter((i) => { const t = `${s.call[i]} ${line(i)} ${s.type[i]} ${s.reg[i]} ${s.from[i]} ${s.org[i]} ${s.ports[s.org[i]]?.iata ?? ''} ${name(s.org[i])} ${s.dst[i]} ${s.ports[s.dst[i]]?.iata ?? ''} ${name(s.dst[i])}`.toLowerCase(); return w.every((x) => t.includes(x)) }) : p.rows
    const [k, way] = order()
    return sorted(l, (i) => (k === 'call' ? s.call[i] || null : k === 'line' ? line(i) || null : k === 'org' ? name(s.org[i]) || null : k === 'dst' ? name(s.dst[i]) || null : k === 'alt' ? s.alt[i] : k === 'spd' ? s.spd[i] : left(s, i)), way)
  })
  const head = (k: Col, text: string, first: 1 | -1, n = false, title?: string) => <Th k={k} by={order()} onSort={setOrder} first={first} class={n ? 'n fit' : ''} title={title}>{text}</Th>
  return (
    <section>
      <div class="row"><h3>Aircraft{place() ? ` of ${the(place())}` : ''}</h3><span class="dim">{q() ? plural(rows().length, 'match', 'matches') : ''}</span><span class="fill" /><input class="field" style={{ width: '200px' }} type="text" placeholder="Filter: Garuda, Tokyo, A388" aria-label="Filter the list" spellcheck={false} value={q()} onInput={(e) => { setQ(e.currentTarget.value); setMost(40) }} /></div>
      <table class="rows" style={{ 'margin-top': '4px' }}>
        <thead><tr>{head('call', 'Flight', 1)}{head('line', 'Airline', 1)}{head('org', 'From', 1)}{head('dst', 'To', 1)}{head('alt', 'Feet', -1, true, 'Worked out by the aircraft from the air pressure of an average day, so near the ground it can be some hundred feet off')}{head('spd', 'Knots', -1, true)}{head('left', 'Lands in', 1, true, 'Worked out by GIOS from distance and speed')}</tr></thead>
        <tbody><For each={rows().slice(0, most())} fallback={<tr><td colspan="7" class="dim all">{f() ? (q() ? 'Nothing in the air matches.' : 'Nobody hears an aircraft here right now.') : unseen()}</td></tr>}>{(i) => {
          const s = f()!
          const m = () => left(s, i)
          return (
            <tr class="go" aria-selected={plane() === s.hex[i]} onClick={() => (plane() === s.hex[i] ? setPlane(null) : choosePlane(s.hex[i], reckon(s, i)))}>
              <td class="cut"><button class={`mono ${s.sq[i] ? 'l2' : 'pick'}`} title={ALARM[s.sq[i]]}>{s.call[i] || s.reg[i] || 'no name'}</button></td><td class="cut dim">{line(i) || s.type[i] || s.from[i]}</td>
              <td class="cut" title={s.ports[s.org[i]]?.name}>{name(s.org[i]) || <span class="dim">–</span>}</td><td class="cut" title={s.ports[s.dst[i]]?.name}>{name(s.dst[i]) || <span class="dim">–</span>}</td>
              <td class="n fit">{feetOf(s.alt[i])}{s.vs[i] > 1.5 ? '↑' : s.vs[i] < -1.5 ? '↓' : <span style={{ visibility: 'hidden' }}>↑</span>}</td><td class="n fit">{knots(s.spd[i])}</td><td class="n fit calc">{m() === null ? <span class="dim">–</span> : soon(m()!)}</td>
            </tr>
          )
        }}</For></tbody>
      </table>
      <Show when={rows().length > most()}><div style={{ 'margin-top': '5px' }}><Key onPress={() => setMost(most() + 100)}>Show more of {num(rows().length)}</Key></div></Show>
    </section>
  )
}

/** Why there is no list of aircraft. */
const unseen = () => (asleep('opensky') ? 'The picture of the world’s aircraft has not arrived lately.' : 'Waiting for the picture of the world’s aircraft.')

// --------------------------------------------------------------- the board

const STATE: Record<Slot['state'], [name: string, look: string]> = {
  due: ['on time', 'dim'], expected: ['expected', ''], late: ['late', 'l2'], boarding: ['boarding', 'good'], left: ['left', 'dim'], landed: ['landed', 'good'], arrived: ['arrived', 'dim'], cancelled: ['cancelled', 'l3'],
}
interface Line { t: number; now?: number; no: string; line: string; city: string; place: string; state: string; look: string; at: string; hex?: string; calc?: boolean }

function Departures() {
  const [way, setWay] = createSignal<'in' | 'out'>('in')
  const [q, setQ] = createSignal('')
  const row = createMemo(() => {
    const h = hubs()
    if (!h) return -1
    const own = boardAt() ? hubRow(boardAt()!) : undefined
    if (own !== undefined) return own
    const iso = theatre() ?? homeIso()
    const n = h.iso3.findIndex((x, i) => x === iso && h.iata[i])
    return n < 0 ? 0 : n
  })
  const icao = () => hubs()?.icao[row()] ?? '', iata = () => hubs()?.iata[row()] ?? ''
  const official = () => !!hubs()?.boards.includes(iata())
  const [board] = createResource(() => official() && ([iata(), Math.floor(beat() / 240)] as const), ([c]) => get<Board>(`/api/board/${c}`).catch((e) => String((e as Error).message)))
  const sheet = () => { const b = board.latest; return b && typeof b !== 'string' && b.code === iata() ? b : undefined }
  const metar = data<Metar>('metar')
  const wx = () => { const i = metar()?.id.indexOf(icao()) ?? -1; return i < 0 ? null : i }
  /** What is in the air on the way here, or has just left, where nobody publishes a board. */
  const worked = createMemo<Line[]>(() => {
    const f = sky(), h = hubs(), t = beat()
    if (!f || !h || official()) return []
    const lat = h.lat[row()], lon = h.lon[row()], out: Line[] = []
    const [end, far] = way() === 'in' ? [f.dst, f.org] : [f.org, f.dst]
    for (let i = 0; i < end.length; i++) {
      if (end[i] !== icao()) continue
      const d = distance(...reckon(f, i, t), lat, lon)
      const m = way() === 'in' ? untilLanding(d, f.spd[i], f.alt[i]) : -(d * 1000) / Math.max(150, f.spd[i] ?? 0) / 60
      if (m === null) continue
      const p = f.ports[far[i]], line = f.lines[f.call[i].slice(0, 3)] ?? ''
      out.push({ t: t + m * 60, no: f.call[i], line, city: p?.city || p?.name || '', place: code(p), state: way() === 'in' ? `in ${span(m * 60)}` : `${span(-m * 60)} ago`, look: 'calc', at: f.alt[i] === null ? '' : `${feetOf(f.alt[i])} ft`, hex: f.hex[i], calc: true })
    }
    return out.sort((a, b) => (way() === 'in' ? a.t - b.t : b.t - a.t))
  })
  const told = createMemo<Line[]>(() => {
    const b = sheet(), f = sky()
    if (!b) return []
    const by = new Map(f?.call.map((c, i) => [c, i]))
    return b[way()].filter((s) => (s.e ?? s.t) > beat() - (s.state === 'left' || s.state === 'arrived' || s.state === 'landed' ? 2700 : 7200) && s.t < beat() + 14 * 3600).sort((x, y) => (x.e || x.t) - (y.e || y.t)).map((s) => {
      const i = s.call ? by.get(s.call) : undefined
      return { t: s.t, now: s.e, no: s.no[0] ?? '', line: s.line ?? '', city: s.city || s.place[0] || '', place: s.place[0] ?? '', state: STATE[s.state]?.[0] ?? s.state, look: STATE[s.state]?.[1] ?? '', at: [s.hall && `hall ${s.hall}`, s.gate && `gate ${s.gate}`, s.belt && `belt ${s.belt}`].filter(Boolean).join(', '), hex: i === undefined ? undefined : f!.hex[i] }
    })
  })
  const lines = createMemo(() => { const w = q().toLowerCase().trim(), l = official() ? told() : worked(); return w ? l.filter((x) => `${x.no} ${x.line} ${x.city} ${x.place}`.toLowerCase().includes(w)) : l })
  const near = createMemo(() => { const h = hubs(), iso = theatre() ?? homeIso(); return h ? h.icao.map((_, i) => i).filter((i) => h.iso3[i] === iso && h.iata[i]).slice(0, 7) : [] })
  const zone = () => { const h = hubs(); return h ? boot()?.theatres.flatMap((t) => t.cities).find((c) => distance(c.lat, c.lon, h.lat[row()], h.lon[row()]) < 90)?.tz : undefined }
  const pick = (i: number) => { setBoardAt(hubs()!.icao[i]); lookAt(hubs()!.lat[i], hubs()!.lon[i], 0.3) }
  return (
    <Show when={hubs()} fallback={<p class="empty">Opening the list of airports.</p>}>{(h) => (
      <>
        <div class="keys">
          <For each={near()}>{(i) => <Key on={row() === i} title={h().name[i]} onPress={() => pick(i)}>{h().iata[i]}</Key>}</For>
          <span class="dim" style={{ 'align-self': 'center', 'margin-inline': '5px 2px', 'font-size': '10px' }}>official boards</span>
          <For each={h().boards.slice(0, 4)}>{(c) => <Key on={iata() === c} title={h().name[h().iata.indexOf(c)]} onPress={() => pick(h().iata.indexOf(c))}>{c}</Key>}</For>
        </div>
        <section>
          <div class="row" style={{ 'align-items': 'baseline' }}><b style={{ 'font-size': '14px' }} class="cut">{h().name[row()]}</b><span class="code">{iata()} {icao()}</span><span class="fill" /><Choice<'in' | 'out'> label="Direction" value={way()} onPick={setWay} options={[['in', 'Arrivals'], ['out', 'Departures']]} /></div>
          <div class="row dim" style={{ gap: '12px', 'flex-wrap': 'wrap', 'row-gap': 0 }}>
            <span>{h().city[row()]}, {countryName(h().iso3[row()])}{zone() ? `, ${clock(now(), zone())} there` : ''}</span>
            <Show when={wx() !== null}><button class="pick" onClick={() => { setPort(icao()); setPage('flying') }}><span style={{ color: CATEGORY[metar()!.cat[wx()!]]?.ink }}>{CATEGORY[metar()!.cat[wx()!]]?.name ?? 'Weather'}</span>, {num(metar()!.temp[wx()!])}°C, wind {num(metar()!.spd[wx()!])} kt{weatherWords(metar()!.wx[wx()!]) ? `, ${weatherWords(metar()!.wx[wx()!])}` : ''}</button></Show>
          </div>
          <div class="row" style={{ margin: '5px 0 3px' }}><span class={official() ? 'dim' : 'calc'} style={{ 'font-size': '10.5px' }}>{official() ? (sheet() ? <>The airport’s own board, {ago(sheet()!.t, now())}{now() - sheet()!.t < 45 ? '' : ' old'}. {sheet()!.org}</> : board.loading ? 'Asking for the board' : String(board.latest ?? '')) : `${sky() ? `Worked out by GIOS from ${plural(lines().length, 'aircraft', 'aircraft')} in the air. ` : ''}This airport publishes no free board.`}</span><span class="fill" /><input class="field" style={{ width: '140px' }} type="text" placeholder="Filter" aria-label="Filter the board" spellcheck={false} value={q()} onInput={(e) => setQ(e.currentTarget.value)} /></div>
          <table class="rows board">
            <thead><tr><th class="fit">{official() ? 'Time' : way() === 'in' ? 'Lands' : 'Left'}</th><Show when={official()}><th class="fit">Now</th></Show><th class="fit">Flight</th><th>{way() === 'in' ? 'From' : 'To'}</th><th>Airline</th><th class="fit">{official() ? 'Where' : 'Height'}</th><th class="n fit">{official() ? 'State' : ''}</th></tr></thead>
            <tbody><For each={lines().slice(0, 90)} fallback={<tr><td colspan="7" class="dim all">{official() ? (sheet() ? (q() ? 'Nothing on the board matches.' : 'Nothing is listed for these hours.') : board.loading ? 'Asking for the board.' : 'The board did not answer.') : !sky() ? unseen() : q() ? 'Nothing in the air matches.' : way() === 'in' ? 'No aircraft on the way here is heard right now.' : 'No aircraft that left here is heard right now.'}</td></tr>}>{(x) => (
              <tr class={x.hex ? 'go' : ''} aria-selected={!!x.hex && plane() === x.hex} onClick={() => { const i = x.hex ? rowOf(x.hex) : -1; if (i >= 0) choosePlane(x.hex!, reckon(sky()!, i)) }}>
                <td class={`fit mono ${x.calc ? 'calc' : ''}`}>{clock(x.t, zone() ?? 'UTC')}</td><Show when={official()}><td class={`fit mono ${x.look === 'l2' ? 'l2' : 'dim'}`}>{x.now && Math.abs(x.now - x.t) >= 60 ? clock(x.now, zone() ?? 'UTC') : ''}</td></Show>
                <td class="fit mono">{x.hex ? <span class="pick">{x.no}</span> : x.no}</td><td class="cut">{x.city} <span class="code">{x.place}</span></td><td class="cut dim">{x.line}</td><td class="fit dim">{x.at}</td><td class={`n fit ${x.look}`}>{x.state}</td>
              </tr>
            )}</For></tbody>
          </table>
          <p class="note">Times are {zone() ? 'local at the airport' : 'in UTC'}. A blue number is in the air now: press it to see where. Boards that anyone may read are rare. GIOS has found those of Hong Kong, Taoyuan and {h().boards.length - 2} airports of Norway.</p>
        </section>
      </>
    )}</Show>
  )
}

// -------------------------------------------------------------- the busiest

function Busy() {
  const top = createMemo(() => {
    const f = sky()
    if (!f) return null
    const ports = new Map<string, [number, number]>(), lines = new Map<string, number>(), pairs = new Map<string, number>(), types = new Map<string, number>()
    const rows = rowsHere(f)
    const up = <K,>(m: Map<K, number>, k: K) => m.set(k, (m.get(k) ?? 0) + 1)
    const at = (x: string) => ports.get(x) ?? ports.set(x, [0, 0]).get(x)!
    for (const i of rows) {
      if (f.org[i] && f.dst[i]) { at(f.org[i])[1]++; at(f.dst[i])[0]++; up(pairs, [f.org[i], f.dst[i]].sort().join(' ')) }
      const l = f.lines[f.call[i].slice(0, 3)]
      if (l) up(lines, l)
      if (f.from[i]) up(types, f.from[i])
    }
    const best = <K,>(m: Map<K, number>, n: number) => [...m].sort((a, b) => b[1] - a[1]).slice(0, n)
    return { rows: rows.length, ports: [...ports].sort((a, b) => b[1][0] + b[1][1] - a[1][0] - a[1][1]).slice(0, 24), lines: best(lines, 14), pairs: best(pairs, 14), from: best(types, 14) }
  })
  const Tops = (p: { name: string; of: [string, number][]; show?: (k: string) => string }) => (
    <section><h3>{p.name}</h3><div class="spans" style={{ 'grid-template-columns': 'minmax(0, 1fr) 34% 32px', 'margin-top': '3px' }}><For each={p.of}>{([k, n]) => <><span class="cut">{p.show?.(k) ?? k}</span><i><b style={{ width: `${(n / p.of[0][1]) * 100}%` }} /></i><span class="mono" style={{ 'text-align': 'right' }}>{num(n)}</span></>}</For></div></section>
  )
  return (
    <Show when={top()} fallback={<p class="empty">{unseen()}</p>}>{(t) => (
      <>
        <section>
          <h3>Airports by aircraft in the air to or from them</h3>
          <table class="rows" style={{ 'margin-top': '3px' }}>
            <thead><tr><th class="fit">Code</th><th>Airport</th><th>Country</th><th class="n fit">On the way there</th><th class="n fit">Coming from there</th></tr></thead>
            <tbody><For each={t().ports} fallback={<tr><td colspan="5" class="dim all">No route is known for the aircraft here.</td></tr>}>{([k, [a, b]]) => {
              const p = () => sky()!.ports[k]
              return <tr class="go" onClick={() => { setBoardAt(k); setAirView('board'); lookAt(p().lat, p().lon, 0.3) }}><td class="fit code" style={{ color: 'var(--cyan)' }}>{code(p(), k)}</td><td class="cut">{p()?.city || p()?.name}<span class="dim"> {p()?.city ? p()!.name.replace(p()!.city!, '').replace(/\b(International|Airport)\b/g, '').replace(/^[ \-/]+/, '').trim() : ''}</span></td><td class="cut dim">{countryName(isoOf(k))}</td><td class="n fit">{a}</td><td class="n fit">{b}</td></tr>
            }}</For></tbody>
          </table>
        </section>
        <div class="two">
          <Tops name="Airlines with most aircraft up" of={t().lines} />
          <Tops name="Most flown routes right now" of={t().pairs} show={(k) => k.split(' ').map((x) => sky()!.ports[x]?.city || x).join(' and ')} />
          <Tops name="Where the aircraft are registered" of={t().from} />
        </div>
        <p class="note">Counted among {num(t().rows)} aircraft heard{place() ? ` for ${the(place())}` : ''}. Regions with few volunteers, such as Africa and much of Asia, are undercounted, so this is not a ranking of all air traffic.</p>
      </>
    )}</Show>
  )
}

// ---------------------------------------------------------------- the special

function Special() {
  const alarms = data<Sky>('alarms'), military = data<Sky>('military')
  const Table = (p: { s: Sky | undefined; empty: string; off: string[] }) => (
    <table class="rows" style={{ 'margin-top': '3px' }}>
      <thead><tr><th>Call sign</th><th class="fit">Type</th><th class="fit">Registration</th><th>Over</th><th class="n fit">Feet</th><th class="n fit">Knots</th><th class="n fit">Heard</th></tr></thead>
      <tbody><For each={p.s?.ac.slice(0, 120)} fallback={<tr><td colspan="7" class="dim all">{asleep(...p.off) ? 'Not known right now: the feed has not answered lately.' : p.s ? p.empty : 'Not received yet.'}</td></tr>}>{(a: Seen) => (
        <tr class="go" aria-selected={plane() === a.hex} title={ALARM[a.sq ?? '']} onClick={() => choosePlane(a.hex, [a.lat, a.lon])}><td class="cut"><button class={a.emerg ? 'l2' : 'pick'}>{a.call || 'none sent'}{a.sq ? `, code ${a.sq}` : ''}</button></td><td class="fit code">{a.type}</td><td class="fit code">{a.reg}</td><td class="cut dim">{over(a.lat, a.lon)}</td><td class="n fit">{num(a.fl === null ? null : a.fl * 100)}</td><td class="n fit">{num(a.gs)}</td><td class="n fit dim">{ago(p.s!.t - a.age, now())}</td></tr>
      )}</For></tbody>
    </table>
  )
  return (
    <>
      <section>
        <h3>Transponders set to an alarm code</h3>
        <Table s={alarms()} off={['alarms']} empty="None heard at the moment." />
        <p class="note" style={{ 'margin-top': '4px' }}>7700 means an emergency of any kind, 7600 a broken radio, 7500 unlawful interference. Codes are also set by mistake or for a test, so this is a signal, not a fact about the flight. Asked for every three minutes.</p>
      </section>
      <section>
        <h3>Military aircraft{military()?.ac.length ? `, ${military()!.ac.length}` : ''}</h3>
        <Table s={military()} off={['military']} empty="None heard at the moment." />
        <p class="note" style={{ 'margin-top': '4px' }}>Only those that switch their transponder on and are heard by volunteers, mostly transports, tankers and trainers. Asked for every five minutes, from <Out url="https://adsb.fi/">adsb.fi</Out>.</p>
      </section>
    </>
  )
}