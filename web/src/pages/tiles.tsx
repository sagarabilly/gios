/** Trade, traffic and power on the overview, for the world or for one country. */
import { createMemo, For, Show } from 'solid-js'
import type { Airport, Outlook, Policy, Straits, Trade, Yields } from '../lib/types'
import { setAirView, setBoardAt, setExchange, setGrid, setHarbour, setMarketView, setMoney, setSeaView, setStrait } from '../lib/chosen'
import { num, plural, short, signed, span, utcDay } from '../lib/fmt'
import { HABITS, HEALTH } from '../lib/facts'
import { absent, living } from '../state'
import { dayAt, due, elections, goods, harvests, heritage, leaders, nations, outstanding, regime, REGIMES, tenure, leader } from '../lib/nations'
import { firstOf } from './Supply'
import { shareOf } from './Food'
import { amount, bell, change, dollar, exchangeOf, exchanges, gained, leading, openNow, pairOf, priceAge, purse, quotes, trading } from '../lib/market'
import { counts, grids, lowCarbon, parts, recent, size, SOURCES } from '../lib/power'
import { against, empty, hush, lately, ports, ships } from '../lib/sea'
import { code, landOf, sky } from '../lib/sky'
import { asleep, beat, countryName, data, now, setPage, theatre } from '../state'
import { Kv, Tile } from '../ui/tile'
import { Live } from '../ui/bits'
import type { Pt } from '../ui/chart'
import { Cell, Move, openQuote } from '../ui/quote'

export function MarketTile() {
  const next = createMemo(() => { const t = now(); return (exchanges() ?? []).map((x) => ({ x, h: trading(x, t) })).filter((e) => !e.h.open && e.h.until).sort((a, b) => a.h.until! - b.h.until!)[0] })
  return (
    <Tile name="Markets" page="markets" wide go={() => { setMarketView('prices'); setPage('markets') }}
      side={<button onClick={() => { setMarketView('hours'); setPage('markets') }}>{priceAge() ? <span class="l2">prices {priceAge()} old</span> : openNow().length ? <span class="good">{plural(openNow().length, 'exchange')} open</span> : next() ? `all closed, ${next()!.x.city} ${bell(next()!.x, now())}` : ''}</button>}>
      <Show when={leading().length} fallback={<p class="dim">{asleep('shares', 'materials', 'dollar') ? 'No prices have arrived lately.' : 'Asking for the first prices.'}</p>}>
        <div class="cells"><For each={leading()}>{(id) => <Cell q={quotes[id]} onPick={() => openQuote(id)} />}</For></div>
      </Show>
    </Tile>
  )
}

/** What governments and central banks pay, and what the world owes. */
export function EconomyTile() {
  const yields = data<Yields>('yields')
  const debt = data<Pt[]>('debt')
  const food = data<{ t: number[]; v: { all: number[] } }>('food')
  const outlook = data<Outlook>('outlook')
  const policy = data<Record<string, Policy>>('policy')
  const last = <T,>(l?: T[]) => l?.at(-1)
  const ten = () => { const y = yields(); return y ? last(y.ten.filter((v) => v !== null)) : undefined }
  const moved = createMemo(() => Object.entries(policy() ?? {}).filter(([iso, p]) => p.was !== undefined && countryName(iso)).sort((a, b) => b[1].since - a[1].since)[0])
  const go = (v: 'lands' | 'world') => () => { setMarketView(v); setPage('markets') }
  const supply = data<Pt[]>('supply')
  const year = () => new Date(now() * 1000).getUTCFullYear()
  const world = (k: 'growth' | 'prices') => outlook()?.of.WLD?.[k]?.find((x) => x[0] === year())?.[1]
  return (
    <Tile name="Economy" page="markets" go={go('world')}>
      <Kv k="US interest, 10 years" v={ten() != null ? `${num(ten()!, 2)}%` : '–'} title="What the US government pays a year to borrow for ten years, US Treasury" go={go('world')} />
      <Kv k="US national debt" v={last(debt()) ? `US$${num(last(debt())![1] / 1e12, 2)}T` : '–'} title="US Treasury" go={go('world')} />
      <Show when={moved()}>{(m) => <Kv k={`Bank rate, ${countryName(m()[0])}`} v={<>{num(m()[1].rate, 2)}% <span class="dim">{m()[1].rate > m()[1].was! ? '▲' : '▼'}</span></>} title={`The latest change by a central bank: ${num(m()[1].was, 2)}% before, since ${utcDay(m()[1].since, true)}. Bank for International Settlements`} go={go('lands')} />}</Show>
      <Kv k="Food prices, world" v={last(food()?.v.all) ? num(last(food()!.v.all), 1) : '–'} title="FAO Food Price Index. 100 is the average of 2014 to 2016" go={go('world')} />
      <Kv k="Supply chains, strain" v={last(supply()) ? signed(last(supply())![1], 1) : '–'} title="Global Supply Chain Pressure Index of the New York Fed. 0 is the usual strain, 1 is unusually high" go={go('world')} />
      <Show when={world('growth') != null}><Kv k={`World growth, ${year()}`} v={change(world('growth'), 1)} ink="calc" title="Growth of all economies together, estimate of the International Monetary Fund" go={go('lands')} /></Show>
      <Show when={world('prices') != null}><Kv k={`World prices, ${year()}`} v={change(world('prices'), 1)} ink="calc" title="Rise of consumer prices all over the world, estimate of the International Monetary Fund" go={go('lands')} /></Show>
    </Tile>
  )
}

export function FlightTile() {
  const alarms = data<{ ac: unknown[] }>('alarms')
  const military = data<{ ac: unknown[] }>('military')
  const f = sky
  const fresh = () => f() && beat() - f()!.t < 3600
  const tally = (key: (i: number) => string | undefined, keep: (i: number) => boolean = () => true) => {
    const m = new Map<string, number>()
    for (let i = 0; i < (f()?.hex.length ?? 0); i++) { const k = keep(i) && key(i); if (k) m.set(k, (m.get(k) ?? 0) + 1) }
    return [...m].sort((a, b) => b[1] - a[1])
  }
  const of = (a?: Airport) => landOf(a) === theatre()
  const x = createMemo(() => {
    const s = f()
    if (!s) return null
    const iso = theatre()
    const goal = tally((i) => s.dst[i], (i) => !iso || of(s.ports[s.dst[i]]))
    const line = tally((i) => s.lines[s.call[i].slice(0, 3)] && s.call[i].slice(0, 3))
    return iso
      ? { n: goal.reduce((n, g) => n + g[1], 0), left: s.org.filter((o) => of(s.ports[o])).length, goal, line }
      : { n: s.hex.length, left: 0, goal, line }
  })
  const board = (icao: string) => () => { setBoardAt(icao); setAirView('board'); setPage('flights') }
  const top = () => x()?.goal[0]
  return (
    <Tile name="Flights" page="flights" side={fresh() ? `${span(now() - f()!.t)} old` : ''}>
      <Show when={fresh() && x()} fallback={<p class="dim">{asleep('opensky') ? 'The positions of aircraft have not arrived lately.' : 'Waiting for the first positions.'}</p>}>{(v) => (
        <>
          <div class="big"><Live v={num(v().n)} /><small>{theatre() ? 'are on their way here' : 'in the air, heard'}</small></div>
          <Show when={top()}>{(t) => <Kv k={`Most to ${f()!.ports[t()[0]]?.city ?? t()[0]}`} v={num(t()[1])} title={`${f()!.ports[t()[0]]?.name ?? t()[0]} (${code(f()!.ports[t()[0]], t()[0])}). Press for its board`} go={board(t()[0])} />}</Show>
          <Show when={theatre()} fallback={<>
            <Show when={v().line[0]}>{(l) => <Kv k={f()!.lines[l()[0]]} v={num(l()[1])} title="The airline with the most aircraft in the air" go={() => { setAirView('busy'); setPage('flights') }} />}</Show>
            <Kv k="Alarm codes" v={alarms() ? alarms()!.ac.length || 'none' : '–'} ink={alarms()?.ac.length ? 'l2' : ''} title="Aircraft whose transponder is set to 7500, 7600 or 7700" go={() => { setAirView('special'); setPage('flights') }} />
            <Kv k="Military, heard" v={military() ? num(military()!.ac.length) : '–'} go={() => { setAirView('special'); setPage('flights') }} />
          </>}>
            <Kv k="Have left from here" v={num(v().left)} />
            <Show when={v().goal[1]}>{(t) => <Kv k={`To ${f()!.ports[t()[0]]?.city ?? t()[0]}`} v={num(t()[1])} go={board(t()[0])} />}</Show>
          </Show>
        </>
      )}</Show>
    </Tile>
  )
}

export function ShipTile() {
  const straits = data<Straits>('straits')
  const trade = data<Trade>('trade')
  const own = () => (theatre() ? trade()?.of[theatre()!] : undefined)
  const worst = createMemo(() => (straits()?.of ?? []).filter(empty).sort((a, b) => b.usual - a.usual)[0])
  const suez = () => straits()?.of.find((s) => s.name === 'Suez Canal')
  const port = createMemo(() => { const p = ports(), iso = theatre(); if (!p) return -1; let b = -1; p.week.forEach((v, i) => { if ((!iso || p.iso3[i] === iso) && (b < 0 || v > p.week[b])) b = i }); return b })
  const pct = (a: number, b: number) => (b ? change((a / b - 1) * 100, 0) : '–')
  const strait = (id: string) => () => { setStrait(id); setSeaView('straits'); setPage('shipping') }
  return (
    <Tile name="Shipping" page="shipping" side={straits() ? `to ${utcDay(straits()!.t1)}` : ''}>
      <Show when={!theatre()} fallback={
        <Show when={own()} fallback={<p class="dim">{trade() ? 'No ships of trade call here.' : 'Not received yet'}</p>}>{(t) => (
          <>
            <div class="big">{num(t().calls, t().calls < 10 ? 1 : 0)}<small title="Against the same 30 days a year before">ships a day, {pct(t().calls, t().then.calls)} in a year</small></div>
            <Kv k="Tonnes in, a day" v={<>{short(t().in)} <span class="dim">{pct(t().in, t().then.in)}</span></>} ink="calc" title="Against the same 30 days a year before" go={() => { setSeaView('ports'); setPage('shipping') }} />
            <Kv k="Tonnes out, a day" v={<>{short(t().out)} <span class="dim">{pct(t().out, t().then.out)}</span></>} ink="calc" title="Against the same 30 days a year before" go={() => { setSeaView('ports'); setPage('shipping') }} />
          </>
        )}</Show>
      }>
        <div class="big"><Live v={ships() ? num(ships()!.id.length) : '–'} /><small>ships heard {hush() ? `${hush()} ago` : 'live'}</small></div>
        <Show when={worst()}>{(s) => <Kv k={s().name} v={`${num(lately(s().n), lately(s().n) < 20 ? 1 : 0)} a day, ${pct(against(s()), 1)}`} ink="l2" title={`Ships a day in the latest week that is counted. Usually ${num(s().usual)}`} go={strait(s().id)} />}</Show>
        <Show when={suez()}>{(s) => <Kv k="Suez Canal" v={`${num(lately(s().n))} a day, ${pct(against(s()), 1)}`} ink={empty(s()) ? 'l2' : ''} go={strait(s().id)} />}</Show>
      </Show>
      <Show when={port() >= 0 && ports()!.week[port()]}><Kv k={`Busiest: ${ports()!.name[port()]}`} v={`${num(ports()!.week[port()])} in 7 d`} title="Ships that called in the latest week that is counted" go={() => { setHarbour(ports()!.id[port()]); setSeaView('ports'); setPage('shipping') }} /></Show>
    </Tile>
  )
}

export const hasGrid = (iso: string | null) => !!iso && (grids() ?? []).some((g) => g.iso3 === iso)
export function PowerTile() {
  const list = () => (grids() ?? []).filter((g) => !theatre() || g.iso3 === theatre())
  const fresh = createMemo(() => list().filter(recent))
  const told = createMemo(() => list().filter(counts))
  const mix = createMemo(() => SOURCES.map((_, i) => told().reduce((n, g) => n + parts(g)[i], 0)))
  const all = () => mix().reduce((a, b) => a + b, 0)
  const low = () => (all() ? (mix().reduce((n, v, i) => n + (SOURCES[i].low ? v : 0), 0) / all()) * 100 : null)
  const best = createMemo(() => [...told()].sort((a, b) => lowCarbon(b)! - lowCarbon(a)!))
  const first = () => mix().map((v, i) => [v, i] as const).sort((a, b) => b[0] - a[0])[0]
  const open = (id: string) => () => { setGrid(id); setPage('power') }
  return (
    <Tile name="Power" page="power" side={theatre() ? list().map((g) => g.name).join(', ') : fresh().length ? `${fresh().length} grids` : ''}>
      <Show when={fresh().length} fallback={<p class="dim">{theatre() && list().length ? `The grid’s latest figures are ${span(now() - Math.max(...list().map((g) => g.t)))} old.` : list().length || asleep('power-gb', 'power-fr', 'power-de') ? 'No grid has answered lately.' : 'Asking the grids.'}</p>}>
        <Show when={all()}><div class="bars" style={{ margin: '2px 0 3px' }}><For each={SOURCES}>{(s, i) => <Show when={mix()[i()] > 0}><i title={`${s.name}: ${num((mix()[i()] / all()) * 100)}%`} style={{ flex: mix()[i()], background: s.ink }} /></Show>}</For></div></Show>
        <Kv k="Used right now" v={`${num(fresh().reduce((n, g) => n + size(g), 0) / 1000)} GW`} />
        <Show when={low() !== null} fallback={<Kv k="Made from" v="not told" />}>
          <Kv k="Without coal, oil, gas" v={`${num(low())}%`} />
          <Show when={!theatre()} fallback={<Kv k={`Most from ${SOURCES[first()[1]].name.toLowerCase()}`} v={`${num((first()[0] / all()) * 100)}%`} />}>
            <Show when={best()[0]}>{(g) => <Kv k={`${g().name}, cleanest`} v={`${num(lowCarbon(g()))}%`} go={open(g().id)} />}</Show>
            <Show when={best().length > 1 && best().at(-1)}>{(g) => <Kv k={`${g().name}, least clean`} v={`${num(lowCarbon(g()))}%`} go={open(g().id)} />}</Show>
          </Show>
        </Show>
      </Show>
    </Tile>
  )
}

/** What a country's money does, and when its shares trade. */
export function MoneyTile(p: { iso: string }) {
  const m = () => purse()?.[p.iso]
  const policy = data<Record<string, Policy>>('policy')
  const id = () => pairOf(p.iso)
  const outlook = data<Outlook>('outlook')
  const x = () => exchangeOf().get(p.iso)
  const year = () => new Date(now() * 1000).getUTCFullYear() + (new Date(now() * 1000).getUTCMonth() > 9 ? 1 : 0)
  const next = (k: 'growth' | 'prices') => outlook()?.of[p.iso]?.[k]?.find((v) => v[0] === year())?.[1]
  const rate = () => dollar(p.iso)
  return (
    <Tile name="Money" page="markets" go={() => { setMarketView('money'); setMoney(m()?.code ?? null); setPage('markets') }} side={m()?.code}>
      <Show when={p.iso !== 'USA' && rate()}><button class="big" style={{ display: 'block', 'font-size': '15px' }} title={`Units of ${m()?.name} for one US dollar${id() ? ', live' : ''}`} onClick={() => (id() ? openQuote(id()!) : (setMarketView('money'), setMoney(m()?.code ?? null), setPage('markets')))}><Live v={amount(rate()!)} /><small>{m()?.code} for a dollar</small></button></Show>
      <Show when={p.iso !== 'USA' && m()?.year}><Kv k="Against US$, 1 year" v={<Move v={gained(m(), m()!.year)} digits={1} />} title="Up means that this money buys more dollars than a year ago" /></Show>
      <Show when={policy()?.[p.iso]}>{(r) => <Kv k="Central bank rate" v={`${num(r().rate, 2)}%`} title={r().was !== undefined ? `${num(r().was, 2)}% before, since ${utcDay(r().since, true)}` : undefined} />}</Show>
      <Show when={x()}>{(e) => <Kv k={`${e().city} exchange`} v={trading(e(), now()).open ? 'open' : bell(e(), now())} ink={trading(e(), now()).open ? 'good' : ''} go={() => { setExchange(e().code); setMarketView('hours'); setPage('markets') }} title={`${e().name}, ${bell(e(), now())}`} />}</Show>
      <Show when={next('growth') != null}><Kv k={`Growth, prices ’${String(year()).slice(2)}`} v={`${change(next('growth'), 1)}, ${change(next('prices'), 1)}`} ink="calc" title="Forecast of the International Monetary Fund" go={() => { setMarketView('lands'); setPage('markets') }} /></Show>
      <Show when={!m() && !policy()?.[p.iso] && !x()}><p class="dim">{purse() ? 'No list tells about its money.' : 'Not received yet'}</p></Show>
    </Tile>
  )
}

/** Who governs here, or what changed lately in the governments of the world. */
export function PoliticsTile() {
  const iso = theatre
  const lead = () => leader(iso())
  const soon = createMemo(() => { const d = new Date(now() * 1000).toISOString().slice(0, 10); return (elections() ?? []).filter((e) => !e.named && e.next && e.next >= d && (!iso() || e.iso3 === iso())).sort((a, b) => a.next!.localeCompare(b.next!)) })
  const appointed = () => (elections() ?? []).find((e) => e.named && !e.upper && e.iso3 === iso())?.chamber
  const fresh = createMemo(() => Object.keys(leaders() ?? {}).flatMap((k) => { const x = leader(k); return x?.since ? [{ k, x }] : [] }).sort((a, b) => b.x.since!.localeCompare(a.x.since!)).slice(0, 3))
  const free = () => Object.entries(living() ?? {}).filter(([k, c]) => k !== 'WLD' && REGIMES.indexOf(c.words?.regime?.v as (typeof REGIMES)[number]) >= 2).length
  const go = () => setPage('politics')
  return (
    <Tile name="Politics" page="politics">
      <Show when={iso()} fallback={
        <>
          <For each={fresh()} fallback={<p class="dim">{absent('Nothing here.', 'leaders')}</p>}>{(f) => <Kv k={`New in ${countryName(f.k)}`} v={f.x.name} title={`${f.x.role}, since ${utcDay(dayAt(f.x.since!), true)}`} go={go} />}</For>
          <Kv k="Democracies" v={free() ? `${free()} countries` : '–'} title="Electoral and liberal democracies by the measure of V-Dem" go={go} />
          <Show when={soon()[0]}>{(e) => <Kv k={`Votes next, ${countryName(e().iso3)}`} v={due(e().next!)} title={e().chamber} go={go} />}</Show>
        </>
      }>
        <Kv k={lead()?.role ?? 'Led by'} v={lead()?.name ?? '–'} go={go} />
        <Kv k="In office" v={lead()?.since ? tenure(lead()!.since!, now()) : '–'} go={go} />
        <Kv k="Party" v={lead()?.party || '–'} title={lead()?.party} go={go} />
        <Kv k="V-Dem calls it" v={regime(iso()!)?.v ?? '–'} title="By the measure of V-Dem" go={go} />
        <Kv k="Next election" v={soon()[0] ? due(soon()[0].next!) : appointed() ? 'none, appointed' : '–'} title={soon()[0]?.chamber ?? (appointed() ? `The members of its ${appointed()} are appointed` : undefined)} go={go} />
      </Show>
    </Tile>
  )
}

export function CultureTile(p: { iso: string }) {
  const n = () => nations()?.[p.iso], first = (l?: { text?: string; of?: [string, number][] }) => (l?.of?.[0] ? `${l.of[0][0]} ${num(l.of[0][1])}%` : l?.text?.split(/[,;(]/)[0].trim() || '–'), go = () => setPage('culture')
  const count = (l?: { iso3: string[] }[]) => (l ? num(l.filter((x) => x.iso3.includes(p.iso)).length) : '–')
  return (
    <Tile name="Culture" page="culture">
      <Kv k="Largest people" v={first(n()?.peoples)} title={n()?.peoples?.text} go={go} /><Kv k="Language" v={first(n()?.tongues)} title={n()?.tongues?.text} go={go} /><Kv k="Religion" v={first(n()?.faiths)} title={n()?.faiths?.text} go={go} />
      <Kv k="World Heritage" v={count(heritage()?.sites)} go={go} /><Kv k="Living traditions" v={count(heritage()?.customs)} go={go} />
    </Tile>
  )
}

export function LifeTile(p: { iso: string }) {
  const rows = createMemo(() => outstanding(p.iso, [...HABITS, ...HEALTH].map((f) => f.key), 5))
  return (
    <Tile name="What sets it apart" page="life">
      <For each={rows()} fallback={<p class="dim">{absent('Close to the middle of the world in everything that is measured.', 'habits')}</p>}>{(r) => <Kv k={<>{r.share > 0.5 ? '▲' : '▼'} {r.fact.name}</>} v={r.fact.show(r.v)} title={`${r.fact.about}. The middle of the world is ${r.fact.show(r.middle)}`} go={() => setPage('life')} />}</For>
    </Tile>
  )
}

/** On whom the world depends, or what a country grows and sells more than others. */
export function SupplyTile() {
  const tight = createMemo(() => [...(goods()?.of ?? [])].sort((a, b) => firstOf(b, 1) - firstOf(a, 1)).slice(0, 5))
  const own = createMemo(() => {
    const iso = theatre()
    if (!iso) return []
    const a = (goods()?.of ?? []).flatMap((g) => { const i = g.out.iso3.indexOf(iso); return i < 0 ? [] : [{ name: `${g.name} sold`, share: (g.out.v[i] / g.out.total) * 100, how: 'of world exports', page: 'supply' as const }] })
    const b = (harvests() ?? []).flatMap((h) => { const s = shareOf(h, iso); return s ? [{ name: `${h.name} grown`, share: s.share, how: 'of the world’s harvest', page: 'food' as const }] : [] })
    return [...a, ...b].sort((x, y) => y.share - x.share).slice(0, 5)
  })
  return (
    <Tile name={theatre() ? 'What it gives the world' : 'Who supplies the world'} page="supply">
      <Show when={theatre()} fallback={<For each={tight()} fallback={<p class="dim">{absent('Nothing here.', 'goods')}</p>}>{(g) => <Kv k={g.name} v={`${countryName(g.out.iso3[0])} ${num(firstOf(g, 1))}%`} title={`Its part of all exports in ${goods()!.year}`} go={() => setPage('supply')} />}</For>}>
        <For each={own()} fallback={<p class="dim">{absent('Nothing here.', 'harvests')}</p>}>{(x) => <Kv k={x.name} v={`${x.share < 0.1 ? '<0.1' : num(x.share, 1)}%`} title={x.how} go={() => setPage(x.page)} />}</For>
      </Show>
    </Tile>
  )
}
