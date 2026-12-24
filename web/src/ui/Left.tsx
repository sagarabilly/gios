import { createMemo, createResource, For, Show } from 'solid-js'
import type { City, Ev, Kind, Series, Theatre } from '../lib/types'
import { airInk, aqi, aqiBand, clock, measure, num, plural, short, signed, sky } from '../lib/fmt'
import { daily, population, rank, worldPopulation } from '../lib/people'
import { MAGENTA } from '../lib/theme'
import { KIND_ORDER } from '../lib/glyph'
import {
  none, blind, activeAll, beat, boot, byCountry, chooseCity, chooseEvent, chooseTheatre, city, cityNow, data, events, fed, feeds, get, inScope, live, now, rev, serious, setKinds, setPage, stats, tallies, theatre, theatreInfo, time,
} from '../state'
import { CityDeck } from '../city/CityDeck'
import { Glyph, Key, kindName } from './bits'
import { TimeChart } from './chart'

export function Left() {
  return (
    <aside class="left" aria-label="Countries">
      <Theatres />
      <Show when={city()} fallback={<Show when={theatreInfo()} fallback={<World />}>{(t) => <Country t={t()} />}</Show>}>{(c) => <CityDeck c={c()} />}</Show>
    </aside>
  )
}

function Theatres() {
  // Ranked by today's estimate, not by a list somebody typed in.
  const list = createMemo(() => {
    const t = beat()
    return [...(boot()?.theatres ?? [])].sort((a, b) => (population(b.iso3, t) ?? b.pop) - (population(a.iso3, t) ?? a.pop))
  })
  const total = createMemo(() => activeAll().reduce<[number, number]>((n, e) => (e.kind === 'news' ? n : [n[0] + (e.level === 2 ? 1 : 0), n[1] + (e.level === 3 ? 1 : 0)]), [0, 0]))
  return (
    <>
      <div class="head"><h2>Countries</h2><span class="fill" /><span class="dim" style={{ 'font-size': '10.5px' }}>largest populations</span></div>
      <ul class="theatres">
        <li><button aria-current={!theatre()} onClick={() => chooseTheatre(null)}>
          <span class="code">ALL</span><span>Whole world</span><Pips two={total()} /><span class="n calc">{short(worldPopulation(beat()))}</span>
        </button></li>
        <For each={list()}>{(t) => (
          <li><button aria-current={theatre() === t.iso3} onClick={() => chooseTheatre(theatre() === t.iso3 && !city() ? null : t.iso3)}>
            <span class="code">{t.iso3}</span><span class="cut">{t.short}</span>
            <Pips two={[byCountry().get(t.iso3)?.[2] ?? 0, byCountry().get(t.iso3)?.[3] ?? 0]} />
            <span class="n calc">{short(population(t.iso3, beat()) ?? t.pop)}</span>
          </button></li>
        )}</For>
      </ul>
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
              <td><span style={{ display: 'flex', gap: '7px', 'align-items': 'center' }}><span class={`l${t()?.top ?? 0}`}><Glyph kind={k} size={14} /></span><span class="cut">{kindName(k)}</span></span></td>
              <Show when={t() || !why()} fallback={<td colspan="4" class="n dim" style={{ 'max-width': 'none' }}>{why()}</td>}>
                <For each={[0, 1, 2, 3]}>{(l) => <td class={`n fit ${t()?.by[l] ? `l${l}` : ''}`} style={{ color: t()?.by[l] ? undefined : '#33434f' }}>{t()?.by[l] || '·'}</td>}</For>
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
    ['Coldest city', extreme((c) => cityNow(c.id)?.temp, -1), (v: number) => `${num(v, 1)}°C`.replace('-', '−')],
    ['Windiest city', extreme((c) => cityNow(c.id)?.wind, 1), (v: number) => `${num(v)} kt`],
    ['Wettest city', extreme((c) => cityNow(c.id)?.rain, 1), (v: number) => `${num(v, 1)} mm/h`],
    ['Worst air', extreme((c) => cityNow(c.id)?.aqi, 1), (v: number) => `AQI ${aqi(v)}`],
    ['Cleanest air', extreme((c) => cityNow(c.id)?.aqi, -1), (v: number) => `AQI ${aqi(v)}`],
  ] as const)
  return (
    <div class="scroll" style={{ 'border-top': '1px solid var(--line)' }}>
      <KindTable />
      <div class="sub"><h3>{live() ? 'Past 24 hours' : 'The 24 hours before'}</h3></div>
      <table class="rows"><tbody>
        <For each={strongest()}>{([name, e]) => (
          <Show when={e}>{(x) => <tr class="go" onClick={() => chooseEvent(x().id)}><td class="dim fit">{name}</td><td class="cut">{x().title.replace(/^(M [\d.]+|Fire cluster), /, '')}</td><td class="n fit">{measure(x())}</td></tr>}</Show>
        )}</For>
        <Show when={strongest().every(([, e]) => !e)}><tr><td class="dim" style={{ 'white-space': 'normal', height: 'auto' }}>{none('No earthquake, storm or fire stands out.', 'quake', 'storm', 'fire')}</td></tr></Show>
      </tbody></table>
      <div class="sub"><h3>Extremes among 144 cities{live() ? '' : ', now'}</h3></div>
      <table class="rows"><tbody>
        <For each={records()}>{([name, r, f]) => (
          <Show when={r}>{(x) => <tr class="go" onClick={() => chooseCity(x().c)}><td class="dim fit">{name}</td><td class="cut">{x().c.name}</td><td class="n fit calc">{f(x().v)}</td></tr>}</Show>
        )}</For>
        <Show when={records().every(([, r]) => !r)}><tr><td class="dim">City weather has not arrived yet.</td></tr></Show>
      </tbody></table>
    </div>
  )
}

// ----------------------------------------------------------------- country

type FactRow = [key: string, name: string, show: (v: number) => string]
const pct = (v: number) => `${num(v, v < 10 ? 1 : 0)}%`
const PEOPLE: FactRow[] = [
  ['growth', 'Growth a year', (v) => `${signed(v, 2)}%`], ['density', 'People per km²', (v) => num(v)], ['urban', 'In cities', pct],
  ['births', 'Births per 1,000', (v) => num(v, 1)], ['deaths', 'Deaths per 1,000', (v) => num(v, 1)], ['fertility', 'Births per woman', (v) => num(v, 2)],
  ['life', 'Life expectancy', (v) => num(v, 1)], ['infantMortality', 'Infant deaths ‰', (v) => num(v, 1)], ['migration', 'Net migration', (v) => (v > 0 ? '+' : '') + short(v).replace('-', '−')],
]
const ECONOMY: FactRow[] = [
  ['gdp', 'GDP, US$', short], ['gdpPerCapita', 'GDP per person', (v) => short(v)], ['gdpGrowth', 'GDP growth', (v) => `${signed(v, 1)}%`],
  ['inflation', 'Inflation', pct], ['unemployment', 'Unemployment', pct], ['internet', 'Internet users', pct],
  ['electricity', 'Have electricity', pct], ['beds', 'Hospital beds ‰', (v) => num(v, 1)], ['forest', 'Forest cover', pct],
]

function Country(p: { t: Theatre }) {
  const facts = () => stats()?.[p.t.iso3]?.facts ?? {}
  const history = () => stats()?.[p.t.iso3]?.history ?? []
  const fx = data<Record<string, { code: string; rate: number; date: string }>>('fx')
  const ages = () => (['age0', 'age15', 'age65'] as const).map((k) => facts()[k]?.v ?? 0)
  const place = () => rank(p.t.iso3, beat())
  /** Where a source has nothing for a country, that is said, not shown as calm. */
  const silent = createMemo<Partial<Record<Kind, string>>>(() => {
    rev()
    const wmo = [...events.values()].some((e) => e.kind === 'weather' && e.iso3 === p.t.iso3)
    return wmo || p.t.iso3 === 'USA' || p.t.iso3 === 'IDN' ? {} : { weather: 'no feed received' }
  })
  const [tone] = createResource(() => [p.t.iso3, fed('gdelt', 'gdelt-week')] as const, ([iso]) => get<Series>(`/api/series?names=tone.${iso}&from=${now() - 7 * 86400}&max=300`))
  const news = createMemo(() => activeAll().filter((e) => e.kind === 'news' && inScope(e)).sort((a, b) => b.t0 - a.t0).slice(0, 5))
  const worst = createMemo(() => activeAll().filter((e) => inScope(e) && e.level >= 2).sort(serious).slice(0, 4))
  return (
    <div class="scroll" style={{ 'border-top': '1px solid var(--edge)' }}>
      <div class="pad" style={{ 'padding-bottom': '8px' }}>
        <div style={{ display: 'flex', 'align-items': 'baseline', gap: '8px' }}><h3 style={{ 'font-size': '16px', flex: 1 }}>{p.t.name}</h3><Key onPress={() => chooseTheatre(null)}>Close</Key></div>
        <div class="dim">{p.t.region}{place() ? `, ${nth(place())} most populous country` : ''}</div>
        <div class="hero calc" style={{ 'margin-top': '7px' }}>{num(population(p.t.iso3, now()))}</div>
        <div class="dim">people now, estimated. {signed(daily(p.t.iso3, beat()), 0).replace(/\B(?=(\d{3})+$)/g, ',')} a day</div>
      </div>
      <Show when={worst().length}>
        <ul style={{ 'border-top': '1px solid var(--line)', padding: '4px 10px' }}>
          <For each={worst()}>{(e) => <li><button class={`cut l${e.level}`} style={{ width: '100%', height: '21px' }} onClick={() => chooseEvent(e.id)}>{e.title}</button></li>}</For>
        </ul>
      </Show>
      <Cities t={p.t} />
      <div style={{ height: '6px' }} />
      <KindTable silent={silent()} />

      <div class="sub"><h3>People</h3><span>World Bank</span></div>
      <Facts rows={PEOPLE} facts={facts()} />
      <Show when={ages()[1]}>
        <div class="pad" style={{ 'padding-block': '8px' }}>
          <div style={{ display: 'flex', height: '9px', gap: '2px' }}><For each={ages()}>{(v, i) => <div style={{ flex: v, background: ['#9fd8e6', '#4f8ea3', '#2b5566'][i()] }} />}</For></div>
          <div class="dim" style={{ display: 'flex', 'justify-content': 'space-between', 'font-size': '10.5px', 'margin-top': '3px' }}>
            <span>Under 15: {pct(ages()[0])}</span><span>15 to 64: {pct(ages()[1])}</span><span>65+: {pct(ages()[2])}</span>
          </div>
        </div>
      </Show>
      <Show when={history().length > 5}>
        <div class="pad" style={{ 'padding-block': '2px 8px' }}>
          <TimeChart title="Population since 1960" height={84} from={Date.UTC(1960, 0, 1) / 1000} to={now()} tracks={[{ name: 'Population', pts: history().map(([y, v]) => [Date.UTC(y, 6, 1) / 1000, v]), area: true }]} fmt={short} min={0} />
        </div>
      </Show>

      <div class="sub"><h3>Economy and services</h3><Show when={fx()?.[p.t.iso3]}>{(r) => <span title={r().date}>US$1 = <span class="mono">{num(r().rate, r().rate < 100 ? 2 : 0)}</span> {r().code}</span>}</Show></div>
      <Facts rows={ECONOMY} facts={facts()} />

      <Show when={(tone.latest?.[`tone.${p.t.iso3}`]?.length ?? 0) > 4}>
        <div class="pad" style={{ 'padding-bottom': '4px' }}>
          <TimeChart title="Tone of world news" height={74} from={now() - 7 * 86400} to={now()} tracks={[{ name: 'Tone', pts: tone.latest![`tone.${p.t.iso3}`], ink: MAGENTA }]} fmt={(v) => signed(v, 1)} refs={[{ v: 0, label: 'neutral' }]} note="Scored by GDELT's software. Lower is more negative." />
        </div>
      </Show>
      <Show when={news().length}>
        <div class="sub"><h3>In the headlines</h3></div>
        <ul style={{ padding: '0 10px 12px' }}><For each={news()}>{(e) => <li style={{ 'margin-top': '5px' }}><button onClick={() => chooseEvent(e.id)}>{e.title} <span class="dim">{e.tag}</span></button></li>}</For></ul>
      </Show>
    </div>
  )
}
const nth = (n: number) => `${n}${n % 100 > 10 && n % 100 < 14 ? 'th' : (['th', 'st', 'nd', 'rd'][n % 10] ?? 'th')}`

function Facts(p: { rows: FactRow[]; facts: Record<string, { v: number; y: number }> }) {
  return (
    <dl class="facts">
      <For each={p.rows}>{([k, name, show]) => {
        const f = () => p.facts[k]
        return <div title={f() ? `${name}, ${f()!.y}` : `${name}: no figure published`}><dt>{name}</dt><dd>{f() ? show(f()!.v) : '–'} <small>{f() ? `’${String(f()!.y).slice(2)}` : ''}</small></dd></div>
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
              <td class={`n fit ${airInk(n()?.aqi)}`} title={aqiBand(n()?.aqi).name}>{aqi(n()?.aqi)}</td>
            </tr>
          )
        }}</For>
      </tbody>
    </table>
  )
}
