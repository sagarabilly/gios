import { batch, createMemo, createSignal, For, onMount, untrack } from 'solid-js'
import type { Airports, Ev, Metar, Station, Straits } from '../lib/types'
import { lookUp, setChosenPlant, setChosenSite, setCrop, setGood, setTrade, setAirView, setBoardAt, setExchange, setGrid, setHarbour, setMarketView, setMoney, setPlane, setSeaView, setShip, setStrait } from '../lib/chosen'
import { otherNames } from '../lib/countries'
import { fit, plain, wordsOf } from '../lib/find'
import { describeAge, num } from '../lib/fmt'
import { airportName } from '../lib/flying'
import { PAGE } from '../lib/icons'
import { FACTS } from '../lib/facts'
import { atTheTop, goods, harvests, heritage, leaders, plants } from '../lib/nations'
import { bell, exchanges, price, purse, quoteIds, quotes } from '../lib/market'
import { grids, PLACE } from '../lib/power'
import { kindOf, ports as harbours, ships } from '../lib/sea'
import { services } from '../lib/services'
import { airport, hubs, reckon, sky } from '../lib/sky'
import { AUTO, setTheme, THEMES } from '../lib/theme'
import { play, where } from '../lib/tuner'
import { alerts, boot, chooseCity, chooseEvent, chooseTheatre, countryName, data, events, get, now, PAGES, serious, setLayer, setPage } from '../state'
import { Glyph } from './bits'
import { openQuote } from './quote'
import { lookAt } from './Scope'

/** Words that mean the page itself, before any headline or place that has them in its name. */
const CALLED: Partial<Record<(typeof PAGES)[number], string>> = {
  alerts: 'alarm alarms', seismic: 'earthquake earthquakes quake quakes tsunami volcano volcanoes eruption', weather: 'storm storms flood floods cyclone cyclones hurricane typhoon drought warning warnings forecast', fire: 'fire fires wildfire wildfires smoke air quality air pollution aqi',
  flights: 'flight flights plane planes aircraft airplane airplanes', flying: 'airport airports', shipping: 'ship ships vessel vessels port ports cargo logistics', planet: 'climate co2 ice ocean', space: 'aurora iss space station astronauts rocket launches', society: 'news refugees health unrest',
  politics: 'leader leaders government president king election elections parliament democracy minister', culture: 'religion religions ethnic race races language languages heritage tradition people peoples', life: 'happiness habits health lifestyle obesity alcohol smoking diet', food: 'agriculture farming crop crops harvest hunger rice wheat', industry: 'factory factories manufacturing steel mine mines works', supply: 'supply chain supply chains import imports export exports trade goods', compare: 'rank ranking versus statistics',
  markets: 'market stock stocks share shares currency currencies economy exchange rates', power: 'electricity energy', networks: 'internet outage outages cyber', guide: 'emergency police ambulance travel advice', radio: 'music', settings: 'setting options preferences theme themes layout key keys api', system: 'feeds sources', about: 'help keys licence',
}
/** Words people type for a page that its name does not contain. */
const ALSO: Partial<Record<(typeof PAGES)[number], string>> = {
  guide: 'emergency numbers 911 112 999 000 110 118 119 113 115 117 190 192 193 100 102 108 police ambulance fire travel advice sos phone', log: 'journal history logs', about: 'licence license credits help keys version privacy', settings: 'sound notifications home config cfg finnhub aisstream nasa font size panels window customize', system: 'feeds hosts traffic status',
  flights: 'planes aircraft live tracker arrivals departures schedule board airline emergency squawk military', shipping: 'ships vessels cargo ports logistics straits canal suez hormuz tanker container trade border trucks marine ais', markets: 'stocks shares prices currency exchange rates forex crypto bitcoin gold oil economy inflation interest gdp', power: 'electricity grid energy coal gas nuclear solar wind',
  politics: 'prime minister monarch party parties vote voting turnout corruption politics policy republic', culture: 'unesco unesco sites muslim christian hindu buddhist ethnicity anthem flag holiday customs', life: 'smoke drink suicide diabetes trust work hours stereotypes behaviour', food: 'agriculture calories meat fish vegetables prices fao', industry: 'cement aluminium refinery car chip semiconductor shipyard coal iron copper', supply: 'logistics chips oil gas medicine fertiliser comtrade', compare: 'countries table side by side',
  flying: 'airports metar aviation sigmet weather', planet: 'climate co2 ice ocean warming el nino', networks: 'internet outage cyber vulnerability cloud status down aws github', radio: 'music listen stations', space: 'aurora launch rocket moon asteroid spacecraft voyager dish',
}

/** What people call the shares of an exchange. */
const INDEX: Record<string, string> = {
  XNYS: 'dow jones s&p 500 sp500 nasdaq 100 wall street', XLON: 'ftse', XETR: 'dax', XPAR: 'cac 40', XAMS: 'aex', XMAD: 'ibex', XMIL: 'ftse mib', XSWX: 'smi', XTKS: 'nikkei topix', XKRX: 'kospi', XTAI: 'taiex', XSHG: 'sse composite csi', XHKG: 'hang seng hsi', XIDX: 'ihsg idx jci composite',
  XSES: 'sti straits times', XKLS: 'klci', XBKK: 'set index', XPHS: 'psei', XBOM: 'sensex nifty bse nse', XKAR: 'kse 100', XDHA: 'dsex', XASX: 'asx 200', XSAU: 'tadawul tasi', XIST: 'bist 100', XMOS: 'moex rts', XJSE: 'jse', BVMF: 'ibovespa', XMEX: 'ipc bmv', XTSE: 'tsx', XNSA: 'ngx', XBUE: 'merval',
}

interface Hit { name: string; about: string; score: number; ev?: Ev; go: () => void }
type Add = (name: string, extra: string, about: string, bonus: number, go: () => void, ev?: Ev) => boolean
let stations: Station[] | undefined // the hand-checked list, asked for the first time the search opens

/** Type a few letters to jump to any country, city, airport, flight, ship, price, station, event or page. */
export function Goto(p: { onClose: () => void }) {
  let input!: HTMLInputElement
  const [q, setQ] = createSignal('')
  const [i, setI] = createSignal(0)
  const [radio, setRadio] = createSignal(stations)
  const ports = data<Airports>('airports')
  const metar = data<Metar>('metar')
  onMount(() => {
    input.focus()
    if (!stations) get<Station[]>('/api/radio').then((l) => setRadio((stations = l)), () => {})
  })
  const lands = createMemo(() => {
    const two = new Map(Object.entries(boot()?.iso2 ?? {}).map(([a, b]) => [b, a]))
    return Object.entries(boot()?.countries ?? {}).filter(([iso]) => !boot()!.theatres.some((t) => t.iso3 === iso)).map(([iso, name]) => [iso, name, otherNames(iso, two.get(iso))] as const)
  })
  /** How busy each airport is: by the aircraft that are on the way to or from it, then by the flight numbers known there. */
  const busy = createMemo(() => {
    const h = hubs(), f = untrack(sky), n = new Map(h?.icao.map((c, k) => [c, h.n[k] / 1e6]))
    for (const c of f ? [...f.org, ...f.dst] : []) if (c) n.set(c, (n.get(c) ?? 0) + 1)
    return n
  })
  /** The busiest first: "paris" is seldom the one in Tennessee. */
  const busiest = (codes: string[] = []) => codes.map((c, k) => [k, busy().get(c) ?? 0] as const).sort((a, b) => b[1] - a[1]).map(([k]) => k)
  const reporting = createMemo(() => busiest(metar()?.id))
  const serving = createMemo(() => busiest(hubs()?.icao))
  const hits = createMemo<Hit[]>(() => {
    const words = wordsOf(q())
    const out: Hit[] = []
    const add: Add = (name, extra, about, bonus, go, ev) => {
      const score = fit(name, extra, words)
      return score >= 0 && out.push({ name, about, ev, go, score: bonus + (ev ? Math.min(score, 15) : score) }) > 0 // a headline is never the thing itself
    }
    /** "uk" typed in full means the country, whatever the headlines say. */
    const known = (also = '', worth = 8) => (words[0] && ` ${plain(also)} `.includes(` ${words.join(' ')} `) ? worth : 0)
    for (const k of PAGES) add(PAGE[k].name, `${PAGE[k].about} ${CALLED[k] ?? ''} ${ALSO[k] ?? ''}`, `Page, key ${PAGE[k].key.toUpperCase()}`, words.length ? 3 + known(CALLED[k], 14) : 4, () => setPage(k))
    for (const t of boot()?.theatres ?? []) {
      const also = otherNames(t.iso3, t.iso2)
      add(t.short, `${t.name} ${also}`, 'Country', 5 + known(also), () => chooseTheatre(t.iso3))
      if (words.length) for (const c of t.cities) add(c.name, `${c.admin} ${t.name}`, `City, ${t.short}`, 4, () => chooseCity(c))
    }
    if (!words.length) {
      for (const e of alerts().filter((x) => x.level >= 2).sort(serious).slice(0, 6)) add(e.title, '', describeAge(e, now()), 1, () => chooseEvent(e.id), e)
      return out.sort((a, b) => b.score - a.score)
    }
    for (const t of [...THEMES, { id: AUTO, name: 'As the computer', about: 'light or dark' }]) add(t.name, `theme themes colour color look ${t.about}`, 'Theme', 3, () => setTheme(t.id))
    for (const [iso, name, also] of lands()) add(name, also, 'Country', 4 + known(also), () => chooseTheatre(iso))
    if (words[0].length > 2) {
      let n = 0
      const m = metar(), a = ports()
      if (m && a) for (const k of reporting()) {
        if (n > 11) break
        const x = a[m.id[k]]
        if (x?.[1] || words[0].length === 4) if (add(airportName(a, m.id[k]), `${m.id[k]} ${x?.[1] ?? ''}`, `Airport ${x?.[1] || m.id[k]}`, 1, () => (setPage('flying'), lookAt(m.lat[k], m.lon[k], 0.2)))) n++
      }
      for (const s of radio() ?? []) add(s.name, `${s.place ?? ''} ${s.about ?? ''} radio`, `Play, ${where(s)}`, 1, () => play(s))
    }
    trade(add)
    if (words[0].length > 2) world(add)
    traffic(words, q(), add, (h) => out.push(h))
    let n = 0
    for (const e of [...events.values()].sort((a, b) => Number(b.open ?? 0) - Number(a.open ?? 0) || b.t0 - a.t0)) {
      if (add(e.title, e.id, describeAge(e, now()), e.level + (e.t0 > now() - 86400 * 3 ? 1 : -2), () => chooseEvent(e.id), e) && ++n > 60) break
    }
    return out.sort((a, b) => b.score - a.score).slice(0, 50)
  })

  const market = (view: 'money' | 'hours', set: () => void) => () => batch(() => { set(); setMarketView(view); setPage('markets') })
  /** Prices, monies, exchanges, grids and services. */
  function trade(add: Add) {
    for (const id of quoteIds()) { const x = quotes[id]; add(x.name, `${id} ${x.what} ${x.group === 'share' ? 'share stock' : x.group === 'fx' ? 'currency exchange rate' : x.group === 'coin' ? 'crypto coin' : ''} price`, `${x.unit && x.group !== 'fx' ? x.unit : ''}${price(x)}`, 2, () => openQuote(id)) }
    const seen = new Set<string>()
    for (const m of Object.values(purse() ?? {})) if (!seen.has(m.code)) { seen.add(m.code); add(m.name, `${m.code} currency money`, `Currency, ${m.code}`, 1, market('money', () => setMoney(m.code))) }
    for (const x of exchanges() ?? []) add(x.name, `${x.city} ${countryName(x.iso3)} stock exchange shares ${INDEX[x.code] ?? ''}`, `Exchange, ${bell(x, now())}`, 1, market('hours', () => setExchange(x.code)))
    for (const g of grids() ?? []) add(`Power, ${g.name}`, `${g.org} electricity grid ${countryName(g.iso3)}`, 'Power grid', 1, () => { setGrid(g.id); setPage('power'); const at = PLACE[g.id]; if (at) lookAt(at[0], at[1], 0.7) })
    for (const s of services() ?? []) add(s.name, `${s.about} online service status`, 'Online service', 1, () => setPage('networks'))
  }
  /** Leaders, places of heritage, works, foods, goods and figures. */
  function world(add: Add) {
    const go = (iso: string, page: 'politics' | 'culture') => () => batch(() => { chooseTheatre(iso); setPage(page) })
    for (const [iso, h] of Object.entries(leaders() ?? {})) for (const x of atTheTop(h)) if (iso === 'GBR' || x.name !== 'Charles III') add(x.name, `${x.role ?? ''} ${countryName(iso)} leader ${x.party ?? ''}`, `${x.role ?? 'Leader'}, ${countryName(iso)}`, 10, go(iso, 'politics'))
    for (const x of harvests() ?? []) add(`${x.name}, who grows it`, 'harvest crop food production farming', `Harvest ${x.year}`, 1, () => batch(() => { setCrop(x.key); chooseTheatre(null); setPage('food') }))
    for (const x of goods()?.of ?? []) add(`${x.name}, who sells it`, `${x.about} export import trade supply`, 'Goods', 1, () => batch(() => { setGood(x.code); chooseTheatre(null); setPage('supply') }))
    for (const x of FACTS) add(`${x.name}, all countries`, `${x.about} compare rank`, 'Figure', -2, () => batch(() => { setPage('compare'); setLayer('shade', x.key) }))
    let n = 0
    for (const s of heritage()?.sites ?? []) if (add(s.name, `${s.iso3.map(countryName).join(' ')} unesco world heritage`, `World Heritage, ${countryName(s.iso3[0])}`, 0, () => batch(() => { setPage('culture'); chooseTheatre(s.iso3[0] ?? null); setChosenSite(s.id); lookAt(s.lat, s.lon, 0.3) })) && ++n > 12) break
    const p = plants()
    if (p) for (let k = 0, m = 0; k < p.name.length && m < 10; k++) if (add(p.name[k], `${p.owner[k]} ${p.kinds[p.kind[k]]} ${countryName(p.iso3[k])} factory works`, `${p.kinds[p.kind[k]]}, ${countryName(p.iso3[k])}`, -3, () => batch(() => { setTrade(null); setChosenPlant(k); setPage('industry'); lookAt(p.lat[k], p.lon[k], 0.12) }))) m++
  }
  /** Flights, aircraft in the air, boards of airports, ports, straits and ships. */
  function traffic(words: string[], typed: string, add: Add, put: (h: Hit) => void) {
    const no = typed.toUpperCase().replace(/[^A-Z0-9]/g, '')
    if (/^([A-Z]{2,3}|[A-Z]\d|\d[A-Z])\d{1,4}[A-Z]{0,2}$/.test(no)) put({ name: `Flight ${no}`, about: 'Where it is now', score: 9, go: () => batch(() => { lookUp(no); setAirView('air'); setPage('flights') }) })
    const f = sky(), line = words.join(' ')
    // An airline by its name or the beginning of it. "Air" alone would be hundreds.
    const own = new Set(f && line.length > 2 ? Object.keys(f.lines).filter((c) => plain(f.lines[c]) === line || (line.length > 3 && plain(f.lines[c]).startsWith(line))) : [])
    if (f && (no.length > 3 || own.size)) for (let k = 0, n = 0; k < f.hex.length && n < 8; k++) {
      const theirs = own.has(f.call[k].slice(0, 3))
      if (!theirs && (no.length < 4 || (!f.call[k].startsWith(no) && f.reg[k].replace('-', '') !== no))) continue
      n++
      const goal = f.ports[f.dst[k]], by = f.lines[f.call[k].slice(0, 3)]
      put({ name: `${f.call[k] || f.reg[k]}${by ? `, ${by}` : ''}`, about: `In the air${goal ? `, to ${airport(goal)}` : ''}`, score: theirs ? 12 : 8, go: () => batch(() => { setPlane(f.hex[k]); setAirView('air'); setPage('flights'); const [la, lo] = reckon(f, k); lookAt(la, lo, 0.3) }) })
    }
    const h = hubs(), first = words[0]
    if (first.length < 3) return
    let n = 0
    if (h) for (const k of serving()) {
      if (n > 7) break
      if (add(`${h.city[k] || h.name[k]}, arrivals and departures`, `${h.name[k]} ${h.iata[k]} ${h.icao[k]} airport flights schedule board`, `Airport ${h.iata[k] || h.icao[k]}`, h.n[k] > 100 ? 1 : 0, () => batch(() => { setBoardAt(h.icao[k]); setAirView('board'); setPage('flights'); lookAt(h.lat[k], h.lon[k], 0.4) }))) n++
    }
    const at = (view: 'ships' | 'ports' | 'straits', la: number, lo: number, alt: number, set: () => void) => () => batch(() => { set(); setSeaView(view); setPage('shipping'); lookAt(la, lo, alt) })
    for (const s of data<Straits>('straits')()?.of ?? []) add(s.name, 'strait canal passage ships', 'Passage of ships', 2, at('straits', s.lat, s.lon, 0.35, () => setStrait(s.id)))
    const p = harbours()
    if (p) for (let k = 0, n = 0; k < p.id.length && n < 10; k++) if (add(`${p.name[k]}, port`, `${countryName(p.iso3[k])} ${p.code[k]} harbour ships`, `Port, ${countryName(p.iso3[k])}`, 0, at('ports', p.lat[k], p.lon[k], 0.2, () => setHarbour(p.id[k])))) n++
    const v = ships()
    if (v) for (let k = 0, n = 0; k < v.id.length && n < 10; k++) if (v.name[k] && add(v.name[k], `${v.id[k]} ${v.call[k]} ship vessel`, `${kindOf(v.kind[k])}${v.len[k] ? `, ${num(v.len[k])} m` : ''}`, -5, at('ships', v.lat[k], v.lon[k], 0.12, () => setShip(v.id[k])))) n++
  }
  const run = (h?: Hit) => (h?.go(), p.onClose())
  return (
    <div class="veil" onPointerDown={(e) => e.target === e.currentTarget && p.onClose()}>
      <div class="sheet goto" style={{ position: 'static' }} role="dialog" aria-label="Go to">
        <input ref={input} type="text" placeholder="Country, city, leader, flight, ship, share, food, factory, event" aria-label="Country, city, leader, flight, ship, port, share, currency, food, factory, event or page" spellcheck={false} value={q()}
          onInput={(e) => { setQ(e.currentTarget.value); setI(0) }}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') setI(Math.min(hits().length - 1, i() + 1))
            else if (e.key === 'ArrowUp') setI(Math.max(0, i() - 1))
            else if (e.key === 'Enter') run(hits()[i()])
            else if (e.key === 'Escape') p.onClose()
            else return
            e.preventDefault()
          }} />
        <ul class="scroll" style={{ padding: '4px 0' }}>
          <For each={hits()} fallback={<li class="empty">Nothing matches. Try a country, a city such as Surabaya, an airport such as CGK, a flight such as GA88, an airline such as Garuda, a price such as gold, or a word from an event.</li>}>{(h, k) => (
            <li><button classList={{ at: k() === i() }} ref={(el) => queueMicrotask(() => k() === i() && el.scrollIntoView?.({ block: 'nearest' }))} onPointerMove={() => setI(k())} onClick={() => run(h)}>
              <span class={h.ev ? `l${h.ev.level}` : 'dim'}>{h.ev ? <Glyph kind={h.ev.kind} size={14} /> : '›'}</span><span class="cut">{h.name}</span><span class="dim">{h.about}</span>
            </button></li>
          )}</For>
        </ul>
      </div>
    </div>
  )
}
