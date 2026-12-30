import { createMemo, createResource, createSignal, For, Show } from 'solid-js'
import type { Advice, Airports, Buoys, City, Entry, Ev, Faa, Feed, Guide as Local, Ice, Kev, Kind, Launch, Metar, Nino, Series, Sigmet, Station, Uprooted, Warming, Wiki } from '../lib/types'
import { ADVICE, adviceLevel, briefly, factOf, fireAt, fromUS, numbersOf } from '../lib/facts'
import { airportName, CATEGORIES, CATEGORY, hazard, inCountry, nearestReport, record } from '../lib/flying'
import { ago, airInk, aqi, clock, compass, dayOf, describeAge, isoDay, localDay, measure, num, plural, short, signed, sky, span, stormScale, the, utc, utcDay, xrayClass } from '../lib/fmt'
import { airText, airTone, airWords, sureAir } from '../lib/air'
import { moon, moonPath, nextMoon, nextPass, timed } from '../lib/heavens'
import { homeCity, homeLand, nearHome } from '../lib/home'
import { population, worldPopulation } from '../lib/people'
import { unheard } from '../lib/spell'
import { AMBER, INK, LEVEL_INK, RED } from '../lib/theme'
import { isOn, toggle } from '../lib/tuner'
import {
  activeAll, alerts, analysis, asleep, awake, beat, blind, boot, chooseCity, chooseEvent, chooseTheatre, cityNow, countryName, data, events, fed, feeds, follow, get, inScope, inTrouble, journal, live, liveFeeds, newsrooms, none, now, place, rev, safety, setPage, settings, stale, stats, theatre, time, warners, watchLand, works,
} from '../state'
import { useWidth, Glyph, Icon, Key, Live } from '../ui/bits'
import { Aside, Guard, Kv, Tile } from '../ui/tile'
import { ailing, services } from '../lib/services'
import { CultureTile, LifeTile, PoliticsTile, SupplyTile, EconomyTile, FlightTile, hasGrid, MarketTile, MoneyTile, PowerTile, ShipTile } from './tiles'
import { Spark, type Pt } from '../ui/chart'
import { Steps } from '../ui/safe'
import { nth, PLAY, STOP } from '../ui/Strip'
import { Bands } from './Fire'
import { json2satrec } from 'satellite.js'

/** Every instrument at a glance, for the world or for the place that is open. */
export function Overview() {
  const pick = (k: Kind, back = 1) => {
    rev()
    const t = live() ? beat() : time()
    return [...events.values()].filter((e) => e.kind === k && inScope(e) && e.t0 <= t && (e.open || Math.max(e.t0, e.t1) > t - back * 86400))
  }
  const local = () => !!theatre()
  return (
    <>
      <div class="head"><h2>Overview</h2><span class="dim cut">{place() || 'Whole world'}</span><span class="fill" /><Show when={!live()} fallback={<span class="dim mono">{utcDay(now())}, {utc(now())} UTC</span>}><span class="l2">Alerts and events as they stood then</span></Show></div>
      <div class="scroll">
        <div class="tiles">
          <Guard of="urgent"><Urgent /></Guard>
          <Guard of={local() ? 'sos' : 'home'}><Show when={local()} fallback={<Home />}><Sos iso={theatre()!} /></Show></Guard>
          <Guard of="quakes"><Quakes list={pick('quake')} /></Guard>
          <Guard of="weather"><Weather storm={pick('storm')} flood={pick('flood')} warn={pick('weather')} drought={pick('drought')} /></Guard>
          <Guard of="stations"><Stations /></Guard>
          <Show when={!local()} fallback={<Guard of="economy"><MoneyTile iso={theatre()!} /></Guard>}><Guard of="markets"><MarketTile /></Guard><Guard of="economy"><EconomyTile /></Guard></Show>
          <Guard of="flights"><FlightTile /></Guard>
          <Guard of="ships"><ShipTile /></Guard>
          <Show when={!local() || hasGrid(theatre())}><Guard of="power"><PowerTile /></Guard></Show>
          <Guard of={local() ? 'advice' : 'seas'}><Show when={!local()} fallback={<Trip iso={theatre()!} />}><Seas tsunami={pick('tsunami', 3)} /></Show></Guard>
          <Guard of="volcanoes"><Volcano list={pick('volcano')} /></Guard>
          <Guard of="fires"><Fires list={pick('fire')} /></Guard>
          <Guard of="air"><Air /></Guard>
          <Guard of="flying"><Flying /></Guard>
          <Show when={!local()} fallback={<Guard of="radio"><Listen iso={theatre()!} /></Guard>}><Guard of="sun"><Sun /></Guard><Guard of="sky"><Sky /></Guard><Guard of="planet"><Planet /></Guard></Show>
          <Guard of="networks"><Networks list={pick('outage', 3)} /></Guard>
          <Guard of="society"><Society health={pick('health', 30)} unrest={pick('unrest', 3)} /></Guard>
          <Guard of="links"><Findings /></Guard>
          <Guard of="people"><People /></Guard>
          <Guard of="politics"><PoliticsTile /></Guard>
          <Guard of="supply"><SupplyTile /></Guard>
          <Show when={theatre()} keyed>{(iso) => <><Guard of="culture"><CultureTile iso={iso} /></Guard><Guard of="life"><LifeTile iso={iso} /></Guard></>}</Show>
          <Show when={local()}><Guard of="figures"><Profile iso={theatre()!} /></Guard></Show>
          <Guard of="news"><News /></Guard>
          <Show when={!local()}><Guard of="reading"><Reading /></Guard></Show>
          <Guard of="feeds"><Feeds /></Guard>
          <Guard of="log"><Lines /></Guard>
        </div>
        <Show when={!local()}><p class="note" style={{ padding: '7px 10px 12px' }}>White is measured or reported, magenta is calculated. Press a title for the whole page, or a country on the globe to turn every instrument to that country.</p></Show>
      </div>
    </>
  )
}

// ---------------------------------------------------------------- urgent

function Urgent() {
  const n = (l: number) => alerts().filter((e) => e.level === l).length
  const list = createMemo(() => alerts().slice(0, 5)) // advisories too, when nothing worse leaves them no room
  const dark = () => blind().size
  return (
    <Tile name="Needs attention" page="alerts" wide side={dark() ? <span class="l2">{plural(dark(), 'kind')} not known</span> : `${plural(n(1), 'advisory', 'advisories')}`}>
      <div class="row" style={{ gap: '12px', 'align-items': 'flex-start' }}>
        <div style={{ flex: 'none' }}>
          <div class="big" classList={{ l3: n(3) > 0, dim: !n(3) }}><Live v={n(3)} /></div><div class="dim" style={{ 'font-size': '9.5px' }}>{n(3) === 1 ? 'warning' : 'warnings'}</div>
          <div class="big" classList={{ l2: n(2) > 0, dim: !n(2) }} style={{ 'margin-top': '3px' }}><Live v={n(2)} /></div><div class="dim" style={{ 'font-size': '9.5px' }}>{n(2) === 1 ? 'caution' : 'cautions'}</div>
        </div>
        <div class="fill"><For each={list()} fallback={<p class="dim">{dark() ? 'Some feeds have not answered, so there may be alerts GIOS cannot see.' : `Nothing serious ${place() ? `in ${the(place())} ` : ''}right now.`}</p>}>{(e) => (
          <button class="kv" onClick={() => chooseEvent(e.id)} title={e.why}><span class="row" style={{ gap: '5px' }}><span class={`l${e.level}`}><Glyph kind={e.kind} size={11} /></span><span class="cut">{e.title}</span></span><span class="dim">{describeAge(e, time()).replace(/^for /, '')}</span></button>
        )}</For></div>
      </div>
    </Tile>
  )
}

/** The city the reader most likely sits in, or the one named in the settings. */
function Home() {
  const metar = data<Metar>('metar')
  const h = createMemo(() => homeCity())
  const n = () => h() && cityNow(h()!.id)
  const close = createMemo(() => (beat(), nearHome()))
  const real = createMemo(() => h() && nearestReport(metar(), h()!.lat, h()!.lon, 45))
  return (
    <Tile name={h() ? `Near ${h()!.name}` : 'Near you'} page="overview" go={() => h() && chooseCity(h()!)} side={h() && clock(now(), h()!.tz)}>
      <Show when={h()} fallback={<Show when={homeLand()} fallback={<p class="dim">No watched city shares your clock. Choose one in Settings, Places.</p>}>{(iso) => (
        <><p class="dim" style={{ 'white-space': 'normal' }}>Your clock says {countryName(iso())}. Put it on the list to see its weather and air here.</p><Key onPress={() => void watchLand(iso(), true)}>Watch {countryName(iso())}</Key></>
      )}</Show>}>{(c) => (
        <>
          <div class="big calc">{num(n()?.temp)}°<small>{sky(n()?.code)}{stale('openmeteo') && `, ${stale('openmeteo')} ago`}</small></div>
          <Show when={real()}>{(r) => <Kv k={stale('metar') ? `Measured ${stale('metar')} ago` : `Measured, ${num(r().km)} km away`} v={`${num(metar()!.temp[r().i])}°`} title={metar()!.raw[r().i]} />}</Show>
          <Kv k="Air quality" v={airText(n())} ink={airTone(n())} title={airWords(n())} />
          <Show when={close()[0]} fallback={<Kv k={`Within ${num(settings.watch)} km`} v={blind().size ? 'none known' : 'no alert'} ink={blind().size ? 'dim' : 'good'} />}>{(x) => <Kv k={x().e.title} v={`${num(x().km)} km`} ink={`l${x().e.level}`} go={() => chooseEvent(x().e.id)} title={x().e.why} />}</Show>
          <Kv k="SOS" ink="most" v={briefly(safety()?.countries[c().iso3]) || '–'} title={numbersOf(safety()?.countries[c().iso3])} go={() => { chooseTheatre(c().iso3); setPage('guide') }} />
        </>
      )}</Show>
    </Tile>
  )
}

function Sos(p: { iso: string }) {
  const n = () => safety()?.countries[p.iso]
  const rows = () => (['any', 'police', 'ambulance', 'fire'] as const).filter((k) => n()?.core[k])
  return (
    <Tile name="Emergency numbers" page="guide">
      <Show when={rows().length} fallback={<p class="dim">{safety() ? 'No list gives a number for this place.' : 'Loading'}</p>}>
        <For each={rows()}>{(k) => <Kv k={{ any: 'Any emergency', police: 'Police', ambulance: 'Ambulance', fire: 'Fire' }[k]} v={<b style={{ 'font-size': '12px' }}>{n()!.core[k]!.map((x) => x.n).slice(0, 2).join(', ')}</b>} />}</For>
        <Show when={n()?.more?.[0]}>{(m) => <Kv k={m().for} v={m().n} title={m().for} />}</Show>
      </Show>
    </Tile>
  )
}
function Trip(p: { iso: string }) {
  const advice = data<Record<string, Advice>>('advice')
  const [g] = createResource(() => p.iso, (iso) => get<Local>(`/api/guide/${iso}`).catch(() => null))
  const a = () => fromUS(advice()?.[p.iso])
  const day = () => g.latest?.holidays.find((h) => h.date >= isoDay(now()))
  return (
    <Tile name="Travel advice" page="guide" side={a() && dayOf(a()!.t)}>
      <Show when={a()} fallback={<><p class="dim">{advice() ? 'The US publishes none for this place.' : 'Not received yet'}</p><Show when={advice()?.[p.iso]?.ukt}>{(t) => <Kv k="British advice, changed" v={dayOf(t())} go={() => setPage('guide')} title={advice()?.[p.iso]?.ukwhat} />}</Show></>}>{(x) => <><div class="row" style={{ gap: '6px' }}><Steps level={x().level} /><span class={`cut l${adviceLevel(x().level)}`}>{ADVICE[x().level]}</span></div><p class="dim" style={{ 'font-size': '10px', display: '-webkit-box', '-webkit-line-clamp': 2, '-webkit-box-orient': 'vertical', overflow: 'hidden', margin: '2px 0' }}>{x().why}</p></>}</Show>
      <Show when={day()}>{(h) => <Kv k={`Next holiday${h().parts ? ', in parts' : ''}: ${h().name}`} v={h().date === isoDay(now()) ? 'today' : utcDay(Date.parse(h().date + 'T00:00Z') / 1000)} />}</Show>
    </Tile>
  )
}

// ---------------------------------------------------------------- hazards

function Quakes(p: { list: Ev[] }) {
  const [w, ref] = useWidth()
  const H = 34
  const list = () => p.list.filter((e) => (e.mag ?? 0) >= 2.5)
  const big = () => list().filter((e) => (e.mag ?? 0) >= 4.5).length
  const top = () => [...list()].sort((a, b) => (b.mag ?? 0) - (a.mag ?? 0))[0]
  const from = () => (live() ? beat() : time()) - 86400
  return (
    <Tile name="Earthquakes" page="seismic" side="24 h">
      <div class="big">{blind().has('quake') ? '–' : <Live v={big()} />}<small>of M 4.5+{blind().has('quake') && !p.list.length ? '' : `, ${num(p.list.length)} in all`}</small></div>
      <div ref={ref} style={{ margin: '3px 0 2px' }}><svg width={w()} height={H} role="img" aria-label="Earthquakes of the past day by time and magnitude" style={{ display: 'block' }}>
        <line x1="0" x2={w()} y1={H - 0.5} y2={H - 0.5} stroke="var(--edge)" />
        <For each={list()}>{(e) => { const x = () => ((e.t0 - from()) / 86400) * w(), y = () => H - Math.max(2, (((e.mag ?? 0) - 2) / 6) * H); return <line x1={x()} x2={x()} y1={H} y2={y()} stroke={(e.mag ?? 0) >= 4.5 ? LEVEL_INK[Math.max(1, e.level)] : 'var(--shade)'} stroke-width={(e.mag ?? 0) >= 4.5 ? 1.8 : 1}><title>{e.title}</title></line> }}</For>
      </svg></div>
      <Show when={top()} fallback={<p class="dim">{none('None recorded.', 'quake')}</p>}>{(e) => <Kv k={e().title.replace(/^M [\d.]+, /, '')} v={`M ${e().mag?.toFixed(1)}`} ink={`l${Math.max(1, e().level)}`} go={() => chooseEvent(e().id)} />}</Show>
    </Tile>
  )
}

function Weather(p: { storm: Ev[]; flood: Ev[]; warn: Ev[]; drought: Ev[] }) {
  const top = () => [...p.storm].sort((a, b) => (b.now ?? b.mag ?? 0) - (a.now ?? a.mag ?? 0))[0]
  const count = (l: Ev[], k: Kind) => (l.length ? num(l.length) : blind().has(k) ? 'not known' : 'none')
  const bad = (l: Ev[]) => l.filter((e) => e.level >= 2).length
  const ink = (l: Ev[]) => (l.some((e) => e.level === 3) ? 'l3' : bad(l) ? 'l2' : '')
  return (
    <Tile name="Storms and floods" page="weather">
      <Show when={top()} fallback={<Kv k="Tropical cyclones" v={count(p.storm, 'storm')} />}>{(e) => <><button class={`big l${Math.max(1, e().level)} cut`} style={{ display: 'block', width: '100%', 'font-size': '14px' }} onClick={() => chooseEvent(e().id)}>{e().title.replace(/^(Tropical (Cyclone|Storm|Depression)|Typhoon|Hurricane) /, '')}</button><Kv k={`${plural(p.storm.length, 'cyclone')}, ${unheard(e(), now()) ? `told ${span(unheard(e(), now()))} ago` : 'strongest'}`} v={measure(e())} /></>}</Show>
      <Kv k="Official warnings" v={theatre() && !warners().has(theatre()!) ? 'none received' : count(p.warn, 'weather')} title={theatre() && !warners().has(theatre()!) ? 'Nor ever before from this country, which may not share them' : undefined} ink={ink(p.warn)} go={() => setPage('weather')} />
      <Kv k="Floods" v={count(p.flood, 'flood')} ink={ink(p.flood)} go={() => setPage('weather')} />
      <Kv k="Droughts" v={count(p.drought, 'drought')} ink={ink(p.drought)} go={() => setPage('weather')} />
    </Tile>
  )
}

/** Thermometers and wind vanes at airports: measured, not modelled. */
function Stations() {
  const metar = data<Metar>('metar')
  const ports = data<Airports>('airports')
  const x = createMemo(() => {
    const m = metar(), a = ports(), iso = theatre()
    if (!m || !a) return null
    if (!iso) return { n: m.id.length, hot: m.hot[0], cold: m.cold[0], windy: m.windy[0], low: m.low[0] }
    const l = inCountry(m, a, iso)
    return { n: l.length, hot: record(m, 'temp', l, 1), cold: record(m, 'temp', l, -1), windy: record(m, 'spd', l, 1), low: record(m, 'qnh', l, -1) }
  })
  const row = (name: string, i: number | undefined, v: (m: Metar, i: number) => string) => <Show when={i !== undefined}><Kv k={<>{name} <span class="dim">{airportName(ports(), metar()!.id[i!]).split(',')[0]}{theatre() ? '' : ` ${ports()?.[metar()!.id[i!]]?.[2] ?? ''}`}</span></>} v={v(metar()!, i!)} title={metar()!.raw[i!]} go={() => setPage('flying')} /></Show>
  return (
    <Tile name={stale('metar') ? 'Measured' : 'Measured now'} page="weather" side={<Aside of="metar">{x() ? plural(x()!.n, 'station') : ''}</Aside>}>
      <Show when={x()?.n} fallback={<p class="dim">{x() ? 'No airport here shares its report.' : asleep('metar') ? 'The airport reports have not arrived lately.' : 'Waiting for the airport reports.'}</p>}>
        {row('Hottest', x()!.hot, (m, i) => `${num(m.temp[i])}°C`)}
        {row('Coldest', x()!.cold, (m, i) => `${num(m.temp[i])}°C`)}
        {row('Windiest', x()!.windy, (m, i) => `${num(m.spd[i])} kt`)}
        {row('Lowest pressure', x()!.low, (m, i) => `${num(m.qnh[i])} hPa`)}
      </Show>
    </Tile>
  )
}

function Seas(p: { tsunami: Ev[] }) {
  const buoys = data<Buoys>('buoys')
  const best = (v: (number | null)[] | undefined, s: 1 | -1) => v?.reduce<number>((b, x, i) => (x !== null && (b < 0 || x * s > v[b]! * s) ? i : b), -1) ?? -1
  const wave = createMemo(() => best(buoys()?.wave, 1))
  const warm = createMemo(() => best(buoys()?.sea, 1))
  const wind = createMemo(() => best(buoys()?.wind, 1))
  const at = (i: number) => `${Math.abs(buoys()!.lat[i]).toFixed(0)}°${buoys()!.lat[i] >= 0 ? 'N' : 'S'} ${Math.abs(buoys()!.lon[i]).toFixed(0)}°${buoys()!.lon[i] >= 0 ? 'E' : 'W'}`
  const worst = () => [...p.tsunami].sort((a, b) => b.level - a.level || b.t0 - a.t0)[0]
  return (
    <Tile name="Seas" page="weather" side={<Aside of="buoys">{buoys() ? plural(buoys()!.id.length, 'buoy') : ''}</Aside>}>
      <Show when={wave() >= 0} fallback={<p class="dim">{asleep('buoys') ? 'The buoys have not reported lately.' : 'Waiting for the buoys.'}</p>}>
        <div class="big">{num(buoys()!.wave[wave()], 1)}<small title="The highest waves any buoy measures">m waves, {at(wave())}</small></div>
        <Show when={wind() >= 0}><Kv k={`Strongest wind, ${at(wind())}`} v={`${num(buoys()!.wind[wind()])} kt`} /></Show>
        <Show when={warm() >= 0}><Kv k={`Warmest water, ${at(warm())}`} v={`${num(buoys()!.sea[warm()], 1)}°C`} /></Show>
      </Show>
      <Show when={worst()} fallback={<Kv k="Tsunami bulletins, 3 days" v={blind().has('tsunami') ? 'not known' : 'none'} />}>{(e) => <Kv k={e().title} v={`${ago(e().t0, now())} ago`} ink={`l${e().level}`} go={() => chooseEvent(e().id)} />}</Show>
    </Tile>
  )
}

function Volcano(p: { list: Ev[] }) {
  const ash = data<Sigmet[]>('sigmet')
  const list = createMemo(() => [...p.list].sort((a, b) => b.level - a.level || b.t0 - a.t0))
  const clouds = createMemo(() => (ash() ?? []).filter((s) => s.haz === 'VA' && s.to > beat() && !s.later))
  return (
    <Tile name="Volcanoes" page="seismic" side={list().length ? `${list().length} restless` : ''}>
      <For each={list().slice(0, theatre() ? 4 : 3)} fallback={<p class="dim">{none('None in the week’s report.', 'volcano')}</p>}>{(e) => <Kv k={e.title.replace(/ volcano\b.*$/, '')} v={/colour (\w+)/i.exec(e.why ?? '')?.[1] ?? (e.open ? 'active' : describeAge(e, now()))} ink={`l${e.level}`} go={() => chooseEvent(e.id)} title={e.why} />}</For>
      <Show when={!theatre()}><Kv k="Ash warnings to pilots" v={clouds().length || (asleep('sigmet') ? 'not known' : ash() ? 'none' : '–')} ink={clouds().length ? 'l2' : ''} go={() => setPage('flying')} /></Show>
    </Tile>
  )
}

function Fires(p: { list: Ev[] }) {
  const top = createMemo(() => p.list.filter((e) => e.unit === 'MW').sort((a, b) => (b.mag ?? 0) - (a.mag ?? 0)))
  const area = createMemo(() => p.list.filter((e) => e.unit !== 'MW').sort((a, b) => (b.mag ?? 0) - (a.mag ?? 0))[0])
  const seen = () => feeds.find((f) => f.id === 'firms')?.count
  return (
    <Tile name="Fires" page="fire" side={theatre() ? '' : '24 h, satellite'}>
      <div class="big">{blind().has('fire') ? '–' : theatre() ? num(top().length) : short(seen())}<small>{theatre() ? 'groups of detections' : 'detections'}</small></div>
      <For each={top().slice(0, 2)}>{(e) => <Kv k={fireAt(e.title, theatre() ? countryName(e.iso3) : '')} v={measure(e)} ink={`l${Math.max(1, e.level)}`} go={() => chooseEvent(e.id)} />}</For>
      <Show when={area()}>{(e) => <Kv k={fireAt(e().title, theatre() ? countryName(e().iso3) : '')} v={measure(e())} ink={`l${Math.max(1, e().level)}`} go={() => chooseEvent(e().id)} />}</Show>
      <Show when={!top().length && !area()}><p class="dim">{none('No fire stands out.', 'fire')}</p></Show>
    </Tile>
  )
}

function Air() {
  const list = createMemo(() => (boot()?.theatres ?? []).filter((t) => !theatre() || t.iso3 === theatre()).flatMap((t) => t.cities).map((c) => ({ c, v: sureAir(cityNow(c.id)) })).filter((x): x is { c: City; v: number } => x.v !== null).sort((a, b) => b.v - a.v))
  const bands = createMemo(() => list().reduce((n, { v }) => (n[v <= 50 ? 0 : v <= 100 ? 1 : v <= 150 ? 2 : v <= 200 ? 3 : v <= 300 ? 4 : 5]++, n), [0, 0, 0, 0, 0, 0]))
  return (
    <Tile name="Air quality" page="fire" side={<Aside of="openmeteo-air">{list().length ? plural(list().length, 'city', 'cities') : ''}</Aside>}>
      <Show when={list().length} fallback={<p class="dim">{theatre() && !boot()?.theatres.some((t) => t.iso3 === theatre()) ? 'GIOS follows city air only in the countries on the list. Press Watch beside the name of this one to add it.' : 'City air has not arrived yet.'}</p>}>
        <div style={{ margin: '2px 0 4px' }}><Bands n={bands()} bare /></div>
        <For each={list().slice(0, 3)}>{({ c, v }) => <Kv k={c.name} v={aqi(v)} ink={airInk(v)} go={() => chooseCity(c)} />}</For>
        <Show when={list().length > 4}><Kv k={<>{list().at(-1)!.c.name} <span class="dim">cleanest</span></>} v={aqi(list().at(-1)!.v)} ink={airInk(list().at(-1)!.v)} go={() => chooseCity(list().at(-1)!.c)} /></Show>
      </Show>
    </Tile>
  )
}

function Flying() {
  const metar = data<Metar>('metar')
  const ports = data<Airports>('airports')
  const warn = data<Sigmet[]>('sigmet')
  const faa = data<Faa[]>('faa')
  const n = createMemo(() => {
    const m = metar(), out: Record<string, number> = {}
    if (!m) return null
    const rows = theatre() ? (ports() ? inCountry(m, ports()!, theatre()!) : []) : m.cat.map((_, i) => i)
    for (const i of rows) if (m.cat[i]) out[m.cat[i]] = (out[m.cat[i]] ?? 0) + 1
    return out
  })
  const sum = () => Object.values(n() ?? {}).reduce((a, b) => a + b, 0)
  const by = createMemo(() => {
    const m = new Map<string, number>()
    for (const s of warn() ?? []) if (s.to > beat() && !s.later) m.set(s.haz, (m.get(s.haz) ?? 0) + 1)
    return [...m].sort((a, b) => b[1] - a[1])
  })
  return (
    <Tile name="Flying weather" page="flying" side={<Aside of="metar">{sum() ? plural(sum(), 'airport') : ''}</Aside>}>
      <Show when={sum()} fallback={<p class="dim">{metar() ? 'No airport here tells how far one can see.' : 'Waiting for the airport reports.'}</p>}>
        <div class="bars" style={{ margin: '2px 0 3px' }}><For each={CATEGORIES}>{(c) => <Show when={n()![c]}><i title={`${CATEGORY[c].name}: ${n()![c]}`} style={{ flex: n()![c], background: CATEGORY[c].ink, opacity: c === 'VFR' ? 0.55 : 1 }} /></Show>}</For></div>
        <Kv k="Clear enough to fly by sight" v={`${num(((n()!.VFR ?? 0) / sum()) * 100)}%`} />
        <Kv k="Only by instruments" v={num((n()!.IFR ?? 0) + (n()!.LIFR ?? 0))} ink={(n()!.LIFR ?? 0) + (n()!.IFR ?? 0) > sum() * 0.2 ? 'l2' : ''} />
      </Show>
      <Show when={!theatre()} fallback={<Show when={theatre() === 'USA' && faa()?.length}><Kv k="FAA delays and closures" v={faa()!.length} ink="l2" go={() => setPage('flying')} /></Show>}>
        <Kv k={by().length ? `Warnings: ${by().slice(0, 2).map(([h]) => hazard(h).toLowerCase()).join(', ')}` : 'Warnings to pilots'} v={by().reduce((a, b) => a + b[1], 0) || (asleep('sigmet') ? 'not known' : warn() ? 'none' : '–')} go={() => setPage('flying')} />
      </Show>
    </Tile>
  )
}

// ------------------------------------------------------------- sky and planet

function Sun() {
  const [s] = createResource(() => fed('swpc-kp', 'swpc-wind', 'swpc-xray', 'swpc-context'), () => get<Series>(`/api/series?names=kp,sw.speed,sw.bz,xray&max=100&from=${now() - 86400}`))
  const last = (k: string, h = 3) => { const p = s.latest?.[k]?.at(-1); return p && beat() - p[0] < h * 3600 ? p[1] : undefined }
  const kp = () => last('kp', 9)
  return (
    <Tile name="Space weather" page="space" side={kp() === undefined ? '' : stormScale(kp()!) ? <span class={kp()! >= 6.6 ? 'l2' : 'l1'}>storm G{stormScale(kp()!)}</span> : <span class="good">quiet</span>}>
      <div class="row" style={{ 'align-items': 'flex-end', gap: '10px' }}>
        <div class="big"><Live v={kp()?.toFixed(1) ?? '–'} /><small>Kp</small></div>
        <svg width="72" height="17" aria-hidden="true"><For each={(s.latest?.kp ?? []).slice(-8)}>{([, v], i) => <rect x={i() * 9} width="7.500" y={17 - Math.max(1.5, (v / 9) * 17)} height={Math.max(1.5, (v / 9) * 17)} fill={v >= 7.5 ? RED : v >= 6.5 ? AMBER : v >= 4.5 ? INK : 'var(--dim)'} />}</For></svg>
      </div>
      <Kv k="Solar wind" v={`${num(last('sw.speed'))} km/s`} />
      <Kv k="Magnetic field Bz" v={last('sw.bz') === undefined ? '–' : `${signed(last('sw.bz')!, 1).replace('+', '')} nT`} />
      <Kv k="Solar X-rays" v={xrayClass(last('xray') ?? 0)} />
    </Tile>
  )
}

function Sky() {
  const launches = data<Launch[]>('launches')
  const orbits = data<Record<string, any>[]>('satellites')
  const next = createMemo(() => (launches() ?? []).filter((l) => l.t > beat() - 1800 && !['Success', 'Failure'].includes(l.status)).sort((a, b) => a.t - b.t)[0])
  const m = createMemo(() => moon(beat()))
  const full = createMemo(() => { const t = beat(); return [['Full moon', nextMoon(180, t)], ['New moon', nextMoon(0, t)]].sort((a, b) => (a[1] as number) - (b[1] as number))[0] as [string, number] })
  // Worked out once an hour: three days of orbits for one place.
  const pass = createMemo(() => {
    const row = orbits()?.find((r) => /^ISS \(ZARYA\)/.test(r.OBJECT_NAME)), h = homeCity()
    return row && h ? { h, p: nextPass(json2satrec(row as any), h.lat, h.lon, Math.floor(beat() / 3600) * 3600) } : null
  })
  return (
    <Tile name="Sky" page="space">
      <div class="row" style={{ gap: '9px', height: '30px' }}>
        <svg width="26" height="26" viewBox="-13 -13 26 26" aria-hidden="true"><circle r="12" fill="var(--moon-night)" stroke="var(--edge)" /><path d={moonPath(m().angle, 12)} fill="var(--moon)" transform={(homeCity()?.lat ?? 1) < 0 ? 'scale(-1,1)' : undefined} /></svg>
        <div class="fill"><div class="cut">{m().name}</div><div class="dim" style={{ 'font-size': '10px' }}>{num(m().lit * 100)}% lit, {full()[0].toLowerCase()} {utcDay(full()[1])}</div></div>
      </div>
      <Show when={next()} fallback={<Kv k="Next launch" v={launches() ? 'none listed' : '–'} />}>{(l) => <Kv k={`${l().rocket}, ${l().load ?? l().who ?? ''}`} v={timed(l()) ? `T${l().t > now() ? '−' : '+'}${span(l().t - now())}` : utcDay(l().t)} go={() => setPage('space')} title={`Next launch: ${l().rocket}, ${l().load ?? ''}, from ${l().place ?? ''}`} />}</Show>
      <Show when={pass()}>{(x) => <Kv k="Space station" v={x().p ? `${localDay(x().p!.from, x().h.tz) === localDay(now(), x().h.tz) ? '' : localDay(x().p!.from, x().h.tz) + ' '}${clock(x().p!.from, x().h.tz)}` : 'not in 3 days'} ink="calc" title={x().p ? `Visible from ${x().h.name} for ${span(x().p!.to - x().p!.from)}, up to ${num(x().p!.high)}° high, from the ${compass(x().p!.rise)} to the ${compass(x().p!.set)}, if the sky is clear` : `It does not cross ${x().h.name} in the dark while lit by the sun`} go={() => setPage('space')} />}</Show>
    </Tile>
  )
}

function Planet() {
  const co2 = data<{ months: Pt[]; days: Pt[] }>('co2')
  const warm = data<Warming>('warming')
  const nino = data<Nino[]>('nino')
  const ice = data<{ n?: Ice; s?: Ice }>('ice')
  const row = (k: string, v: string, pts: Pt[], title?: string, zero = false) => <button class="kv" title={title} onClick={() => setPage('planet')}><span>{k}</span><Spark pts={pts} width={40} height={11} zero={zero} /><span style={{ width: '62px', 'text-align': 'right' }}>{v}</span></button>
  return (
    <Tile name="Planet" page="planet">
      {row('CO₂', co2()?.days.length ? `${num(co2()!.days.at(-1)![1], 1)} ppm` : '–', co2()?.months.slice(-120) ?? [], 'Mauna Loa, NOAA')}
      {row('Warming', warm()?.years?.length ? `${signed(warm()!.years!.at(-1)!.v, 2)}°C` : '–', (warm()?.years?.slice(-80) ?? []).map((y): Pt => [y.y, y.v]), `${warm()?.years?.at(-1)?.y ?? 'The year'} so far against 1850 to 1900, NOAA`)}
      {row('Niño 3.4', nino()?.length ? `${signed(nino()!.at(-1)!.a, 1)}°C` : '–', (nino()?.slice(-120) ?? []).map((x): Pt => [x.t, x.a]), 'Central Pacific against normal, NOAA', true)}
      <Kv k="Arctic sea ice" v={ice()?.n ? `${num(ice()!.n!.now, 1)} M km²` : '–'} title={ice()?.n ? `${nth(ice()!.n!.rank) || 'the'} lowest of ${ice()!.n!.of} years for this date` : undefined} go={() => setPage('planet')} />
      <Kv k="Antarctic sea ice" v={ice()?.s ? `${num(ice()!.s!.now, 1)} M km²` : '–'} title={ice()?.s ? `${nth(ice()!.s!.rank) || 'the'} lowest of ${ice()!.s!.of} years for this date` : undefined} go={() => setPage('planet')} />
    </Tile>
  )
}

// ----------------------------------------------------------------- people

function Networks(p: { list: Ev[] }) {
  const kev = data<Kev>('kev')
  const open = createMemo(() => p.list.filter((e) => e.open).sort((a, b) => b.level - a.level || (b.mag ?? 0) - (a.mag ?? 0)))
  const week = () => kev()?.latest.filter((k) => k.t > beat() - 7 * 86400).length ?? 0
  return (
    <Tile name="Networks" page="networks" side={open().length ? `${open().length} disrupted` : ''}>
      <For each={open().slice(0, 3)} fallback={<p class="dim">{none(`No internet disruption ${theatre() ? 'here' : 'now'}.`, 'outage')}</p>}>{(e) => <Kv k={countryName(e.iso3) || e.title} v={measure(e) || describeAge(e, now()).replace('for ', '')} ink={`l${Math.max(1, e.level)}`} go={() => chooseEvent(e.id)} title={e.why} />}</For>
      <Show when={!theatre()}><Kv k="Flaws newly exploited" title="Software flaws that attackers were found to use, added by CISA in 7 days" v={kev() ? week() : '–'} go={() => setPage('networks')} /><Show when={kev()?.latest[0]}>{(k) => <Kv k={k().what} v={k().cve.replace('CVE-', '')} title={k().name} go={() => setPage('networks')} />}</Show>
        <Show when={services()?.length && asleep('services')}><Kv k="Online services" v="not known" go={() => setPage('networks')} /></Show>
        <Show when={services()?.length && !asleep('services')}><Kv k={ailing().length ? `Trouble at ${ailing().slice(0, 2).map((s) => s.name).join(', ')}` : 'Online services'} v={`${services()!.length - ailing().length} of ${services()!.length} fine`} ink={ailing().some((s) => s.state !== 'minor') ? 'l2' : ''} title="What large online services say about themselves" go={() => setPage('networks')} /></Show></Show>
    </Tile>
  )
}

function Society(p: { health: Ev[]; unrest: Ev[] }) {
  const moved = data<Record<string, Uprooted>>('displaced')
  const latest = createMemo(() => [...p.health].sort((a, b) => b.t0 - a.t0))
  const away = createMemo(() => {
    const m = moved()
    if (!m) return null
    if (theatre()) return m[theatre()!] ? m[theatre()!].fled + m[theatre()!].idp + m[theatre()!].fledAsk : null
    return Object.values(m).reduce((a, x) => a + x.fled + x.idp + x.fledAsk, 0)
  })
  return (
    <Tile name="Society" page="society">
      <Show when={away() !== null}><Kv k="Forced to flee" title={theatre() ? 'People from here who live as refugees, wait for asylum or are displaced inside the country, UNHCR' : 'Refugees, asylum seekers and people displaced inside their own country, UNHCR'} v={short(away())} go={() => setPage(theatre() ? 'guide' : 'society')} /></Show>
      <Kv k="Unrest in the news" title="Reports placed by software in 3 days" v={p.unrest.length || (blind().has('unrest') ? 'not known' : 'none')} go={() => setPage('society')} />
      <For each={latest().slice(0, 3)} fallback={<p class="dim">{none('No WHO outbreak notice in 30 days.', 'health')}</p>}>{(e) => <Kv k={e.title} v={utcDay(e.t0)} ink={`l${Math.max(1, e.level)}`} go={() => chooseEvent(e.id)} />}</For>
    </Tile>
  )
}

function Findings() {
  const list = createMemo(() => (analysis()?.relations ?? []).filter((r) => (r.grade === 'stated' || r.grade === 'consistent') && (!theatre() || [r.a, r.b].some((id) => { const e = events.get(id); return e && inScope(e) }))).sort((a, b) => b.t - a.t))
  const audit = () => analysis()?.audit
  return (
    <Tile name="Links" page="links" side={audit() ? <span class={audit()!.trust === 'nominal' ? 'good' : 'l2'} title="Patterns that cannot be real. If they fire, the engine is not to be trusted.">{audit()!.controlsFired} of {audit()!.controls} controls fired</span> : ''}>
      <Show when={analysis()} fallback={<p class="dim">The engine starts once enough events are loaded.</p>}>
        <div class="big">{list().length}<small>found, {num(audit()?.rejected)} set aside</small></div>
        <For each={list().slice(0, 2)} fallback={<p class="dim">{theatre() ? 'None here.' : 'None now.'}</p>}>{(r) => <p class="dim" title={r.statement} style={{ 'font-size': '10px', display: '-webkit-box', '-webkit-line-clamp': 2, '-webkit-box-orient': 'vertical', overflow: 'hidden', 'margin-top': '2px' }}><button onClick={() => follow(`rel:${r.id}`)}>{events.get(r.a)?.title ?? '…'} <span class="calc">→</span> {events.get(r.b)?.title ?? '…'}</button></p>}</For>
      </Show>
    </Tile>
  )
}

const PROFILE = ['gdpPerCapita', 'gdpGrowth', 'inflation', 'unemployment', 'poverty', 'gini', 'life', 'fertility', 'infantMortality', 'urban', 'electricity', 'internet', 'water', 'doctors', 'homicide', 'co2', 'renewable', 'forest']
/** What a country is like, by figures that change once a year, and where it stands among all others. */
function Profile(p: { iso: string }) {
  const rows = createMemo(() => PROFILE.flatMap((key) => {
    const f = factOf(key)!, own = stats()?.[p.iso]?.facts[key]
    if (!own) return []
    const all = Object.values(stats()!).flatMap((s) => (s.facts[key] ? [s.facts[key].v] : []))
    return [{ f, own, rank: 1 + all.filter((v) => v > own.v).length, of: all.length }]
  }))
  return (
    <Show when={rows().length}>
      <Tile name={`${countryName(p.iso)} in figures`} page="compare" side="World Bank, with rank from the highest" full>
        <div class="profile"><For each={rows()}>{(r) => (
          <div class="kv" title={`${r.f.about}, ${r.own.y}. ${nth(r.rank)} highest of ${r.of} countries`}><span class="dim">{r.f.name}</span><small class="dim">{r.own.y < new Date().getUTCFullYear() - 5 ? `${r.own.y}, ` : ''}{nth(r.rank)}</small><span>{r.f.show(r.own.v)}</span></div>
        )}</For></div>
      </Tile>
    </Show>
  )
}

function People() {
  const rate = createMemo(() => {
    const all = stats()
    if (!all) return null
    let born = 0, died = 0
    for (const iso of theatre() ? [theatre()!] : Object.keys(all)) {
      const f = all[iso]?.facts, n = population(iso, beat())
      if (!f || !n) continue
      born += (n * (f.births?.v ?? 0)) / 1000 / 31556952
      died += (n * (f.deaths?.v ?? 0)) / 1000 / 31556952
    }
    return { born, died }
  })
  const day = () => now() % 86400
  const total = () => (theatre() ? population(theatre()!, now()) : worldPopulation(now()))
  return (
    <Tile name="People" page="society" side="estimated">
      <div class="big calc" style={{ 'font-size': total()! > 1e9 ? '16px' : undefined }}>{num(total())}</div>
      <Show when={rate()?.born}>
        <Kv k="Born today" title="Since 00:00 UTC, at each country's latest birth rate" v={num(rate()!.born * day())} ink="calc" />
        <Kv k="Died today" title="Since 00:00 UTC, at each country's latest death rate" v={num(rate()!.died * day())} ink="calc" />
        <Kv k="Births each minute" v={num(rate()!.born * 60, rate()!.born * 60 < 10 ? 1 : 0)} ink="calc" />
      </Show>
    </Tile>
  )
}

function News() {
  const list = createMemo(() => activeAll().filter((e) => e.kind === 'news' && inScope(e)).sort((a, b) => b.t0 - a.t0).slice(0, 5))
  return (
    <Tile name="Headlines" page="alerts" wide side={<span title={newsrooms().quiet.length ? `Nothing in the time window from ${newsrooms().quiet.join(', ')}` : 'All of them had news in the time window'}>{newsrooms().all - newsrooms().quiet.length} of {newsrooms().all} newsrooms</span>}>
      <For each={list()} fallback={<p class="dim">{none(`No headline names ${place() ?? 'a place'} lately.`, 'news')}</p>}>{(e) => <button class="kv" onClick={() => chooseEvent(e.id)}><span>{e.title}</span><span class="dim">{e.tag} {ago(e.t0, now())}</span></button>}</For>
    </Tile>
  )
}

function Reading() {
  const wiki = data<Wiki>('wiki')
  return (
    <Tile name="Most read today" page="society" side="Wikipedia">
      <For each={wiki()?.read.slice(0, 5)} fallback={<p class="dim">{wiki() ? 'No list for this day.' : 'Not received yet'}</p>}>{(r) => <Kv k={r.title} v={short(r.views)} title={r.about} go={() => setPage('society')} />}</For>
    </Tile>
  )
}

/** The country's stations, one press away from sound. */
function Listen(p: { iso: string }) {
  const [own] = createResource(() => get<Station[]>('/api/radio').catch(() => [] as Station[]))
  const list = () => (own.latest ?? []).filter((s) => s.iso3 === p.iso).slice(0, 4)
  return (
    <Tile name="Radio" page="radio">
      <For each={list()} fallback={<button class="kv" onClick={() => setPage('radio')}><span class="pick">Look for stations here</span><span /></button>}>{(s) => <button class="kv" onClick={() => toggle(s)}><span class="row" style={{ gap: '6px' }}><span class="pick"><Icon d={isOn(s) ? STOP : PLAY} size={11} fill /></span><span class="cut">{s.name}</span></span><span class="dim" style={{ 'font-size': '10px' }}>{s.place}</span></button>}</For>
    </Tile>
  )
}

// ---------------------------------------------------------------- machinery

function Feeds() {
  const [at, setAt] = createSignal('')
  const kind = (f: Feed) => (inTrouble(f) ? 'bad' : f.state === 'running' ? 'run' : works(f) ? 'ok' : 'wait')
  const down = () => liveFeeds().filter(inTrouble)
  const asked = () => liveFeeds().filter(awake)
  const able = () => asked().filter(works).length
  return (
    <Tile name="Feeds" page="system" side={down().length ? <span class="l2">{down().length} down</span> : able() === asked().length ? <span class="good">all working</span> : `${able()} of ${asked().length} working`}>
      <div class="dots" style={{ margin: '4px 0 5px' }} onPointerLeave={() => setAt('')}><For each={liveFeeds()}>{(f) => <i class={kind(f)} title={f.name} onPointerEnter={() => setAt(`${f.name}: ${f.last ? `${span(now() - f.last)} ago` : f.state}`)} />}</For></div>
      <p class="dim cut" style={{ 'font-size': '10px' }}>{at() || (down().length ? down().map((f) => f.name).join(', ') : `${liveFeeds().length} sources, each at its own pace`)}</p>
      <p class="dim" style={{ 'font-size': '10px' }}>{num(events.size && (rev(), events.size))} events on record</p>
    </Tile>
  )
}
function Lines() {
  const list = createMemo(() => journal().filter((e) => e.lv > 0).slice(-5).reverse())
  const ink = (e: Entry) => (e.lv >= 2 ? `l${e.lv}` : '')
  return (
    <Tile name="Log" page="log" wide>
      <For each={list()} fallback={<p class="dim">Nothing noted yet.</p>}>{(e) => <button class="kv" onClick={() => (e.ref ? follow(e.ref) : setPage('log'))}><span class={ink(e)}>{e.text}</span><span class="dim">{utc(e.t / 1000)}</span></button>}</For>
    </Tile>
  )
}
