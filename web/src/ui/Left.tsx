import { createEffect, createMemo, createResource, createSignal, For, on, Show, type JSX } from 'solid-js'
import type { Advice, Airports, City, Ev, Kind, Metar, Series, Theatre } from '../lib/types'
import { apart, aqi, clock, compass, lead, measure, num, plural, short, signed, sky } from '../lib/fmt'
import { airText, airTone, airWords, sureAir } from '../lib/air'
import { PAGE } from '../lib/icons'
import { regime, REGIME_ABOUT, leader } from '../lib/nations'
import { ADVICE, adviceLevel, ECONOMY, fireAt, fromUS, PEOPLE, SERVICES, type Fact } from '../lib/facts'
import { airportName, CATEGORY, inCountry, weatherWords } from '../lib/flying'
import { daily, population, rank, worldPopulation } from '../lib/people'
import { MAGENTA } from '../lib/theme'
import { KIND_ORDER } from '../lib/glyph'
import { page,
  none, blind, activeAll, beat, boot, byCountry, chooseCity, chooseEvent, chooseTheatre, city, cityNow, countryName, data, events, fed, feeds, get, inScope, land, live, now, rev, serious, setKinds, setPage, setSetting, settings, stats, tallies, theatre, theatreInfo, time, warners, watchLand,
} from '../state'
import { Kv, Aside } from './tile'
import { CityDeck } from '../city/CityDeck'
import { NumberLine, Steps } from './safe'
import { Glyph, Key, kindName, sorted, useMore, type Order } from './bits'
import { TimeChart } from './chart'
import { nth } from './Strip'
import { Worth } from './Worth'

export function Left(p: { onSearch: () => void }) {
  return (
    <aside class="left" aria-label="Countries">
      <Theatres onSearch={p.onSearch} />
      <Show when={city()} fallback={<Show when={theatre()} keyed fallback={<World />}>{(iso) => <Country iso={iso} />}</Show>}>{(c) => <CityDeck c={c()} />}</Show>
    </aside>
  )
}

const LANDS = [
  ['all', 'All', 'Every country whose cities are followed'], ['top', 'Top 10', 'The ten with the most people, by today’s estimate'],
  ['g20', 'G20', 'The countries of the G20. The European Union and the African Union are members too'],
] as const
type Column = 'name' | 'time' | 'temp' | 'air' | 'alerts' | 'people'
const [order, setOrder] = createSignal<Order<Column>>(['people', -1])
const capital = (t: Theatre) => t.cities.find((x) => x.capital) ?? t.cities[0]

function Theatres(p: { onSearch: () => void }) {
  let box!: HTMLUListElement
  const [more, watch, look] = useMore()
  // Ranked by today's estimate, not by a list somebody typed in.
  const people = (t: Theatre) => population(t.iso3, beat()) ?? t.pop
  const ranked = createMemo(() => sorted(boot()?.theatres ?? [], people, -1))
  const top = createMemo(() => new Set(ranked().slice(0, 10)))
  const two = (iso: string): [number, number] => [byCountry().get(iso)?.[2] ?? 0, byCountry().get(iso)?.[3] ?? 0]
  const value: Record<Column, (t: Theatre) => string | number | null> = {
    people, name: (t) => t.short, time: (t) => lead(beat(), capital(t).tz), temp: (t) => cityNow(capital(t).id)?.temp ?? null, air: (t) => sureAir(cityNow(capital(t).id)),
    alerts: (t) => two(t.iso3)[1] * 1000 + two(t.iso3)[0],
  }
  // The country that is open stays in sight, whichever ones are listed.
  const list = createMemo(() => sorted(ranked().filter((t) => settings.lands === 'all' || t.iso3 === theatre() || (settings.lands === 'g20' ? t.g20 : top().has(t))), value[order()[0]], order()[1]))
  const other = () => (theatre() && !theatreInfo() ? theatre()! : null)
  const total = createMemo(() => activeAll().reduce<[number, number]>((n, e) => (e.kind === 'news' ? n : [n[0] + (e.level === 2 ? 1 : 0), n[1] + (e.level === 3 ? 1 : 0)]), [0, 0]))
  createEffect(on([theatre, () => list().length], () => queueMicrotask(() => (box.querySelector('[aria-current=true]')?.scrollIntoView({ block: 'nearest' }), look()))))

  const By = (b: { k: Column; about: string; first?: 1 | -1; children: JSX.Element }) => {
    const at = () => order()[0] === b.k
    return <button class="n" aria-pressed={at()} title={`Order by ${b.about}`} onClick={() => setOrder([b.k, at() ? (-order()[1] as 1 | -1) : (b.first ?? -1)])}>{b.children}<i class="way">{at() ? (order()[1] > 0 ? '▲' : '▼') : ''}</i></button>
  }
  return (
    <>
      <div class="head"><h2>Countries</h2><span class="dim">{list().length}</span><span class="fill" /><div class="keys" role="group" aria-label="Countries on the list"><For each={LANDS}>{([v, name, about]) => <Key on={settings.lands === v} title={about} onPress={() => setSetting('lands', v)}>{name}</Key>}</For></div></div>
      <div class="lands" classList={{ more: more() }}><ul class="theatres" ref={(el) => watch((box = el))} onScroll={look}>
        <li><div class="cap"><span /><By k="name" about="name" first={1}>country</By><By k="time" about="how far their day has come">capital</By><By k="temp" about="the temperature in the capital">°C</By><By k="air" about="the air quality index in the capital">air</By><By k="alerts" about="what goes on there">alerts</By><By k="people" about="population">people</By></div></li>
        <li><button aria-current={!theatre()} onClick={() => chooseTheatre(null)}>
          <span class="code">ALL</span><span class="cut" style={{ 'grid-column': 'span 4' }}>Whole world, {plural(Object.keys(boot()?.countries ?? {}).length, 'country', 'countries')}</span><Pips two={total()} /><span class="n calc">{short(worldPopulation(beat()))}</span>
        </button></li>
        <Show when={other()}>{(iso) => (
          <li><button aria-current="true" onClick={() => chooseTheatre(null)}>
            <span class="code">{iso()}</span><span class="cut" style={{ 'grid-column': 'span 4' }}>{countryName(iso())}</span><Pips two={two(iso())} /><span class="n calc">{short(population(iso(), beat()))}</span>
          </button></li>
        )}</Show>
        <For each={list()}>{(t) => {
          const n = () => cityNow(capital(t).id)
          return (
            <li><button aria-current={theatre() === t.iso3} title={`${t.name}. ${capital(t).name}: ${sky(n()?.code)}. ${airWords(n())}. Its clock is ${apart(beat(), capital(t).tz)}`} onClick={() => chooseTheatre(theatre() === t.iso3 && !city() ? null : t.iso3)}>
              <span class="code">{t.iso3}</span><span class="cut">{t.short}</span><span class="n dim">{clock(beat(), capital(t).tz)}</span><span class="n calc">{num(n()?.temp)}</span><span class={`n ${airTone(n())}`}>{airText(n())}</span>
              <Pips two={two(t.iso3)} />
              <span class="n calc">{short(people(t))}</span>
            </button></li>
          )
        }}</For>
        <li><button class="any" onClick={() => p.onSearch()}>Any other country: click it on the globe, or press /</button></li>
      </ul></div>
    </>
  )
}
function Pips(p: { two: [number, number] }) {
  return (
    <span class="pips">
      <Show when={p.two[1]}><span class="pip l3" title={plural(p.two[1], 'warning')}>{p.two[1]}</span></Show>
      <Show when={p.two[0]}><span class="pip l2" title={plural(p.two[0], 'caution')}>{p.two[0]}</span></Show>
    </span>
  )
}

function KindTable(p: { silent?: Partial<Record<Kind, string>> }) {
  return (
    <table class="rows">
      <thead><tr><th>{live() ? 'Active now' : 'Active then'}</th><th class="n fit">Info</th><th class="n fit">Adv</th><th class="n fit">Caut</th><th class="n fit">Warn</th></tr></thead>
      <tbody>
        <For each={KIND_ORDER.filter((k) => k !== 'news')}>{(k) => {
          const t = () => tallies().get(k)
          const why = () => (blind().has(k) ? (blind().get(k) === 'waiting' ? 'waiting' : 'no answer') : p.silent?.[k])
          return (
            <tr class="go" onClick={() => { setKinds(new Set([k])); setPage('alerts') }}>
              <td><span style={{ display: 'flex', gap: '7px', 'align-items': 'center' }}><span class={`l${t()?.top ?? 0}`}><Glyph kind={k} size={13} /></span><span class="cut">{kindName(k)}</span></span></td>
              <Show when={t() || !why()} fallback={<td colspan="4" class="n dim" style={{ 'max-width': 'none' }}>{why()}</td>}>
                <For each={[0, 1, 2, 3]}>{(l) => <td class={`n fit ${t()?.by[l] ? `l${l}` : ''}`} style={{ color: t()?.by[l] ? undefined : 'var(--off)' }}>{t()?.by[l] || '·'}</td>}</For>
              </Show>
            </tr>
          )
        }}</For>
      </tbody>
    </table>
  )
}

// ------------------------------------------------------------- whole world

function World() {
  const cities = () => boot()!.theatres.flatMap((t) => t.cities)
  const extreme = (f: (c: City) => number | null | undefined, sign: 1 | -1) => {
    let best: { c: City; v: number } | null = null
    for (const c of cities()) {
      const v = f(c)
      if (v != null && (!best || v * sign > best.v * sign)) best = { c, v }
    }
    return best
  }
  const strongest = createMemo(() => {
    rev()
    const t = live() ? beat() : time()
    let q: Ev | null = null, s: Ev | null = null, f: Ev | null = null
    for (const e of events.values()) {
      if (e.t0 > t) continue
      if (e.kind === 'quake' && e.t0 > t - 86400 && (e.mag ?? 0) > (q?.mag ?? 0)) q = e
      if (e.kind === 'storm' && (e.open || e.t1 > t - 86400) && (e.now ?? e.mag ?? 0) > (s?.now ?? s?.mag ?? 0)) s = e
      if (e.kind === 'fire' && e.unit === 'MW' && e.t1 > t - 86400 && (e.mag ?? 0) > (f?.mag ?? 0)) f = e
    }
    return [['Top quake', q], ['Top storm', s], ['Top fire', f]] as const
  })
  const records = createMemo(() => [
    ['Hottest city', extreme((c) => cityNow(c.id)?.temp, 1), (v: number) => `${num(v, 1)}°C`],
    ['Coldest city', extreme((c) => cityNow(c.id)?.temp, -1), (v: number) => `${num(v, 1)}°C`],
    ['Windiest city', extreme((c) => cityNow(c.id)?.wind, 1), (v: number) => `${num(v)} kt`],
    ['Wettest city', extreme((c) => cityNow(c.id)?.rain, 1), (v: number) => `${num(v, 1)} mm/h`],
    ['Most unusual', extreme((c) => { const n = cityNow(c.id); return n?.temp != null && n.norm != null ? Math.abs(n.temp - n.norm) : null }, 1), (v: number) => `${num(v, 1)}° off`],
    ['Worst air', extreme((c) => sureAir(cityNow(c.id)), 1), (v: number) => `AQI ${aqi(v)}`],
    ['Cleanest air', extreme((c) => cityNow(c.id)?.aqi, -1), (v: number) => `AQI ${aqi(v)}`],
  ] as const)
  return (
    <div class="scroll" style={{ 'border-top': '1px solid var(--line)' }}>
      <KindTable />
      <div class="sub"><h3>{live() ? 'Past 24 hours' : 'The 24 hours before'}</h3></div>
      <table class="rows"><tbody>
        <For each={strongest()}>{([name, e]) => (
          <Show when={e}>{(x) => <tr class="go" onClick={() => chooseEvent(x().id)}><td class="dim fit">{name}</td><td class="cut">{x().kind === 'fire' ? fireAt(x().title) : x().title.replace(/^M [\d.]+, /, '')}</td><td class="n fit">{measure(x())}</td></tr>}</Show>
        )}</For>
        <Show when={strongest().every(([, e]) => !e)}><tr><td class="dim" style={{ 'white-space': 'normal', height: 'auto' }}>{none('No earthquake, storm or fire stands out.', 'quake', 'storm', 'fire')}</td></tr></Show>
      </tbody></table>
      <div class="sub"><h3>Extremes among {cities().length} cities{live() ? '' : ', now'}</h3><Aside of="openmeteo"><span>model</span></Aside></div>
      <table class="rows"><tbody>
        <For each={records()}>{([name, r, f]) => (
          <Show when={r}>{(x) => <tr class="go" onClick={() => chooseCity(x().c)}><td class="dim fit">{name}</td><td class="cut">{x().c.name} <span class="dim">{x().c.iso3}</span></td><td class="n fit calc">{f(x().v)}</td></tr>}</Show>
        )}</For>
        <Show when={records().every(([, r]) => !r)}><tr><td class="dim">City weather has not arrived yet.</td></tr></Show>
      </tbody></table>
    </div>
  )
}

// ----------------------------------------------------------------- country

function Country(p: { iso: string }) {
  const t = () => boot()?.theatres.find((x) => x.iso3 === p.iso)
  const facts = () => stats()?.[p.iso]?.facts ?? {}
  const history = () => stats()?.[p.iso]?.history ?? []
  const advice = data<Record<string, Advice>>('advice')
  const ages = () => (['age0', 'age15', 'age65'] as const).map((k) => facts()[k]?.v ?? 0)
  const nthMost = () => rank(p.iso, beat())
  const people = () => population(p.iso, now())
  /** Where a source has nothing for a country, that is said, not shown as calm. */
  const silent = (): Partial<Record<Kind, string>> => (warners().has(p.iso) ? {} : { weather: 'none ever received' })
  const [tone] = createResource(() => t() && ([p.iso, fed('gdelt', 'gdelt-week')] as const), ([iso]) => get<Series>(`/api/series?names=tone.${iso}&from=${now() - 7 * 86400}&max=300`))
  const news = createMemo(() => activeAll().filter((e) => e.kind === 'news' && inScope(e)).sort((a, b) => b.t0 - a.t0).slice(0, 5))
  const worst = createMemo(() => activeAll().filter((e) => inScope(e) && e.level >= 2).sort(serious).slice(0, 4))
  const [no, setNo] = createSignal('')
  const capital = () => t()?.cities.find((x) => x.capital) ?? t()?.cities[0] ?? land()?.first?.[0]
  return (
    <div class="scroll" style={{ 'border-top': '1px solid var(--edge)' }}>
      <div class="pad" style={{ 'padding-bottom': '6px' }}>
        <div class="row" style={{ 'align-items': 'baseline' }}><h3 class="fill cut" style={{ 'font-size': '14.5px' }}>{countryName(p.iso)}</h3>
          <Show when={t() ? t()!.added : land()?.towns !== 0}><Key on={!!t()} title={t() ? 'On the list above. Press to take it off' : 'Puts it on the list above, with the weather and the air of its cities'} onPress={() => void watchLand(p.iso, !t()).then(setNo)}>{t() ? 'Watched' : 'Watch'}</Key></Show>
          <Key onPress={() => chooseTheatre(null)}>Close</Key></div>
        <Show when={no()}><p class="l2">{no()}</p></Show>
        <div class="dim">{t()?.region ?? land()?.region}{nthMost() ? `, ${nth(nthMost()) ? `${nth(nthMost())} ` : ''}most populous country` : ''}</div>
        <Show when={capital()}>{(c) => <div class="dim">{clock(now(), c().tz)} in {c().name}, {apart(now(), c().tz)}</div>}</Show>
        <Show when={people()} fallback={<div class="dim" style={{ 'margin-top': '5px' }}>The World Bank publishes no population for this place.</div>}>
          <div class="row" style={{ 'margin-top': '5px', 'align-items': 'baseline' }}><span class="hero calc">{num(people())}</span><span class="dim cut">people, {signed(daily(p.iso, beat()), 0).replace(/\B(?=(\d{3})+$)/g, ',')} a day</span></div>
        </Show>
      </div>
      <button style={{ display: 'grid', gap: '3px', width: '100%', padding: '5px 10px 6px', 'border-top': '1px solid var(--line)', background: 'var(--bar-a)' }} title="Emergency numbers, travel advice and holidays" onClick={() => setPage('guide')}>
        <NumberLine iso={p.iso} whole />
        <Show when={fromUS(advice()?.[p.iso])}>{(a) => <span class="row" style={{ gap: '6px' }}><span class="dim">US advice</span><Steps level={a().level} /><span class={`cut l${adviceLevel(a().level)}`}>{ADVICE[a().level]}</span></span>}</Show>
      </button>
      <Governs iso={p.iso} />
      <Show when={worst().length}>
        <ul style={{ 'border-top': '1px solid var(--line)', padding: '3px 10px' }}>
          <For each={worst()}>{(e) => <li><button class={`cut l${e.level}`} style={{ width: '100%', height: '18px', display: 'block' }} onClick={() => chooseEvent(e.id)}>{e.title}</button></li>}</For>
        </ul>
      </Show>
      <Show when={t()} fallback={<Ports iso={p.iso} />}>{(x) => <Cities t={x()} />}</Show>
      <div style={{ height: '5px' }} />
      <KindTable silent={silent()} />

      <div class="sub"><h3>People</h3><span>World Bank</span></div>
      <Facts rows={PEOPLE} facts={facts()} />
      <Show when={ages()[1]}>
        <div class="pad" style={{ 'padding-block': '6px' }}>
          <div class="bars"><For each={ages()}>{(v, i) => <i style={{ flex: v, background: `color-mix(in srgb, var(--glow) ${[80, 50, 26][i()]}%, var(--glass))` }} />}</For></div>
          <div class="dim" style={{ display: 'flex', 'justify-content': 'space-between', 'font-size': '9.5px', 'margin-top': '3px' }}>
            <span>Under 15: {num(ages()[0])}%</span><span>15 to 64: {num(ages()[1])}%</span><span>65+: {num(ages()[2])}%</span>
          </div>
        </div>
      </Show>
      <Show when={history().length > 5}>
        <div class="pad" style={{ 'padding-block': '2px 6px' }}>
          <TimeChart title="Population since 1960" height={76} from={Date.UTC(1960, 0, 1) / 1000} to={now()} tracks={[{ name: 'Population', pts: history().map(([y, v]) => [Date.UTC(y, 6, 1) / 1000, v]), area: true }]} fmt={short} min={0} />
        </div>
      </Show>

      <Worth iso={p.iso} />
      <div class="sub"><h3>Economy</h3><span>World Bank</span></div>
      <Facts rows={ECONOMY} facts={facts()} />
      <div class="sub"><h3>Services and safety</h3></div>
      <Facts rows={SERVICES} facts={facts()} />

      <Show when={(tone.latest?.[`tone.${p.iso}`]?.length ?? 0) > 4}>
        <div class="pad" style={{ 'padding-bottom': '4px' }}>
          <TimeChart title="Tone of world news" height={68} from={now() - 7 * 86400} to={now()} tracks={[{ name: 'Tone', pts: tone.latest![`tone.${p.iso}`], ink: MAGENTA }]} fmt={(v) => signed(v, 1)} refs={[{ v: 0, label: 'neutral' }]} note="Scored by GDELT's software. Lower is more negative." />
        </div>
      </Show>
      <Show when={news().length}>
        <div class="sub"><h3>In the headlines</h3></div>
        <ul style={{ padding: '0 10px 10px' }}><For each={news()}>{(e) => <li style={{ 'margin-top': '4px' }}><button onClick={() => chooseEvent(e.id)}>{e.title} <span class="dim">{e.tag}</span></button></li>}</For></ul>
      </Show>
    </div>
  )
}

/** Who leads the country and how, and the pages that tell more about it. */
function Governs(p: { iso: string }) {
  const c = () => leader(p.iso)
  return (
    <div style={{ padding: '4px 10px 6px', 'border-top': '1px solid var(--line)' }}>
      <Show when={c()}>{(x) => <Kv k={x().role || 'Led by'} v={x().name} go={() => setPage('politics')} title={x().party} />}</Show>
      <Show when={regime(p.iso)}>{(r) => <Kv k="V-Dem calls it" v={r().v} go={() => setPage('politics')} title={`${REGIME_ABOUT[r().v]}. V-Dem, ${r().y}`} />}</Show>
      <div class="keys wrap" style={{ 'margin-top': '4px' }}><For each={['politics', 'culture', 'life', 'food', 'industry', 'supply'] as const}>{(k) => <Key on={page() === k} title={PAGE[k].about} onPress={() => setPage(k)}>{PAGE[k].name}</Key>}</For></div>
    </div>
  )
}

export function Facts(p: { rows: Fact[]; facts: Record<string, { v: number; y: number }> }) {
  return (
    <dl class="facts">
      <For each={p.rows}>{(r) => {
        const f = () => p.facts[r.key]
        return <div title={f() ? `${r.about}, ${f()!.y}` : `${r.about}: no figure published`}><dt>{r.name}</dt><dd>{f() ? r.show(f()!.v) : '–'} <small>{f() ? `’${String(f()!.y).slice(2)}` : ''}</small></dd></div>
      }}</For>
    </dl>
  )
}

function Cities(p: { t: Theatre }) {
  const waiting = () => feeds.find((f) => f.id === 'openmeteo')?.state !== 'ok'
  return (
    <table class="rows" style={{ 'border-top': '1px solid var(--line)' }}>
      <thead><tr><th>City</th><th class="n fit">Local</th><th class="fit">Sky</th><th class="n fit">°C</th><th class="n fit">Air</th></tr></thead>
      <tbody>
        <For each={p.t.cities}>{(c) => {
          const n = () => cityNow(c.id)
          const off = () => (n()?.temp != null && n()?.norm != null ? n()!.temp! - n()!.norm! : null)
          return (
            <tr class="go" aria-selected={city()?.id === c.id} onClick={() => chooseCity(c)}>
              <td><button class="cut" style={{ width: '100%', color: 'var(--cyan)' }}>{c.name}</button></td>
              <td class="n fit dim">{clock(beat(), c.tz)}</td>
              <td class="fit">{waiting() && !n() ? '' : sky(n()?.code)}</td>
              <td class="n fit calc" title={off() !== null ? `${signed(off()!, 1)}° against the last 30 days at this hour` : undefined}>{num(n()?.temp)}<Show when={off() !== null && Math.abs(off()!) >= 4}>{off()! > 0 ? '↑' : '↓'}</Show></td>
              <td class={`n fit ${airTone(n())}`} title={airWords(n())}>{airText(n())}</td>
            </tr>
          )
        }}</For>
      </tbody>
    </table>
  )
}

/** Where GIOS follows no cities, the airports tell the weather. */
function Ports(p: { iso: string }) {
  const metar = data<Metar>('metar')
  const ports = data<Airports>('airports')
  const list = createMemo(() => (metar() && ports() ? inCountry(metar()!, ports()!, p.iso).filter((i) => metar()!.temp[i] !== null).slice(0, 10) : null))
  return (
    <table class="rows" style={{ 'border-top': '1px solid var(--line)' }}>
      <thead><tr><th>Airport, measured</th><th>Weather</th><th class="n fit">Wind</th><th class="n fit">°C</th></tr></thead>
      <tbody>
        <For each={list() ?? []} fallback={<tr><td colspan="4" class="dim all">{list() ? 'No airport here shares its weather report.' : 'Airport reports have not arrived yet.'}</td></tr>}>{(i) => {
          const m = () => metar()!
          return (
            <tr title={m().raw[i]}>
              <td class="cut"><i style={{ display: 'inline-block', width: '6px', height: '6px', 'border-radius': '50%', 'margin-right': '5px', background: CATEGORY[m().cat[i]]?.ink ?? 'var(--off)' }} />{airportName(ports(), m().id[i])}</td>
              <td class="cut dim">{weatherWords(m().wx[i]) || (CATEGORY[m().cat[i]]?.name ?? '')}</td><td class="n fit">{num(m().spd[i])}<span class="dim"> {m().dir[i] === null ? '' : compass(m().dir[i]!)}</span></td><td class="n fit">{num(m().temp[i])}</td>
            </tr>
          )
        }}</For>
      </tbody>
    </table>
  )
}
