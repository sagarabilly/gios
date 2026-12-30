import { openKeys } from './Settings'
import { createEffect, createMemo, createResource, createSignal, For, Match, on, Show, Switch } from 'solid-js'
import type { Course, Exchange, Food, Forecast, Money, Months, Outlook, Policy, Quote, Rates, Story, Yields } from '../lib/types'
import { ago, clock, num, short, signed, span, stamp, utcDay } from '../lib/fmt'
import { amount, bell, change, exchangeOf, exchanges, gained, GROUPS, heat, newest, price, priceAge, quoteIds, quotes, trading } from '../lib/market'
import { exchange, marketView, money, quote, setExchange, setMarketView, setMoney, type MarketView } from '../lib/chosen'
import { homeIso } from '../lib/home'
import { pen } from '../lib/theme'
import { timeTicks } from '../lib/ticks'
import { asleep, beat, boot, chooseTheatre, countryName, data, get, now, place, theatre } from '../state'
import { TimeChart, type Pt } from '../ui/chart'
import { Choice, Key, lines, Live, Out, sorted, Th, useWidth, type Order, inside } from '../ui/bits'
import { Cell, Move } from '../ui/quote'
import { lookAt } from '../ui/Scope'

const VIEWS: readonly (readonly [MarketView, string])[] = [['prices', 'Prices'], ['hours', 'Exchanges'], ['money', 'Currencies'], ['lands', 'Economies'], ['world', 'Big picture']]

/** Prices as they move, who is trading, what money is worth and how countries are doing. */
export function Markets() {
  return (
    <>
      <div class="head"><h2>Markets</h2><span class="dim cut">{place() || 'Worldwide'}</span><span class="fill" /><Choice<MarketView> label="Show" value={marketView()} onPick={setMarketView} options={VIEWS} /></div>
      <div class="scroll"><div class="page">
        <Switch>
          <Match when={marketView() === 'prices'}><Prices /></Match>
          <Match when={marketView() === 'hours'}><Shifts /></Match>
          <Match when={marketView() === 'money'}><Currencies /></Match>
          <Match when={marketView() === 'lands'}><Economies /></Match>
          <Match when={marketView() === 'world'}><World /></Match>
        </Switch>
      </div></div>
    </>
  )
}

// ------------------------------------------------------------------ prices

type Span = 'day' | 'week' | 'month' | 'year'
const LENGTH: Record<Span, number> = { day: 86400, week: 7 * 86400, month: 31 * 86400, year: 366 * 86400 }

function Prices() {
  const live = () => quoteIds().filter((id) => quotes[id].live).length
  const direct = () => quoteIds().some((id) => quotes[id].src === 'Finnhub')
  return (
    <Show when={quoteIds().length} fallback={<p class="empty">{asleep('shares', 'materials', 'dollar') ? 'No prices have arrived lately.' : 'Asking for the first prices. This takes up to a minute.'}</p>}>
      <Show when={priceAge()}><p class="l2">The newest of these prices is {priceAge()} old.</p></Show>
      <Show when={quotes[quote()] ?? quotes[quoteIds()[0]]}>{(q) => <One q={q()} />}</Show>
      <For each={GROUPS}>{([g, name, about]) => (
        <Show when={quoteIds(g).length}>
          <section>
            <div class="row" style={{ 'align-items': 'baseline' }}><h3>{name}</h3><span class="dim cut">{g === 'share' && direct() ? 'Prices of the shares themselves, by Finnhub' : about}</span></div>
            <div class="cells"><For each={quoteIds(g)}>{(id) => <Cell q={quotes[id]} />}</For></div>
          </section>
        </Show>
      )}</For>
      <p class="note">
        {num(live())} of these prices move the moment somebody trades, the others are asked for every few minutes. <Show when={direct()} fallback={<>Exchanges sell their live share prices, so the shares here are tokens that follow the real ones. With a <button class="pick" onClick={openKeys}>free key of your own</button> you see the shares themselves. </>}>US shares come from <Out url="https://finnhub.io/">Finnhub</Out> with your key, every two minutes. The charts, and shares it does not know, are tokens that follow the real ones. </Show>The tokens trade day and night on <Out url="https://www.kraken.com/">Kraken</Out> and elsewhere, the latter through <Out url="https://www.coingecko.com/">CoinGecko</Out>. While New York is closed few people trade them, and a price can stray. Currency pairs come from <Out url="https://coin.z.com/jp/">GMO Coin</Out>, <Out url="https://bitso.com/">Bitso</Out> and <Out url="https://indodax.com/">Indodax</Out>. Nothing here is advice to buy or sell.
      </p>
    </Show>
  )
}
/** The chosen price, large, with its past. */
function One(p: { q: Quote }) {
  const [len, setLen] = createSignal<Span>('week')
  const lap = () => Math.floor(beat() / { day: 300, week: 1200, month: 3600, year: 21600 }[len()])
  const [line] = createResource(() => [p.q.id, len(), lap()] as const, ([id, s]) => get<Course>(`/api/market/${encodeURIComponent(id)}/${s}`).catch((e) => ({ id, span: s, src: '', line: [], why: String((e as Error).message) }) as Course & { why?: string }))
  const same = () => { const l = line.latest; return l && l.id === p.q.id && l.span === len() ? l : undefined }
  const pts = createMemo<Pt[]>(() => {
    const l = same()?.line ?? []
    const last = l.at(-1)
    return last && p.q.t > last[0] ? [...l, [p.q.t, p.q.p]] : l
  })
  const span24 = () => (p.q.lo && p.q.hi && p.q.hi > p.q.lo ? ([p.q.lo, p.q.hi] as const) : null)
  const at = () => { const s = span24(); return s ? Math.max(0, Math.min(1, (p.q.p - s[0]) / (s[1] - s[0]))) * 100 : 0 }
  const usa = () => p.q.group === 'index' || p.q.group === 'share'
  return (
    <section class="one">
      <div>
        <div class="row" style={{ 'align-items': 'baseline', gap: '7px' }}><b class="cut" style={{ 'font-size': '13px' }}>{p.q.name}</b><span class="code">{p.q.id}</span></div>
        <div class="dim cut">{p.q.what}</div>
        <div class="big" style={{ 'font-size': '26px', margin: '4px 0 3px' }}>{p.q.unit ? <small style={{ margin: '0 2px 0 0' }}>{p.q.unit}</small> : ''}<Live v={price(p.q)} /></div>
        <dl class="pairs"><For each={[[p.q.src === 'Finnhub' ? 'Since the last close' : '24 hours', p.q.d], ['7 days', p.q.w], ['30 days', p.q.m]] as const}>{([n, v]) => <Show when={v != null}><dt>{n}</dt><dd class="mono"><Move v={v} /></dd></Show>}</For></dl>
        <Show when={span24()}>{(s) => (
          <div style={{ 'margin-top': '5px' }} title={`Lowest and highest price of ${p.q.src === 'Finnhub' ? 'the trading day' : 'the past 24 hours'}`}>
            <div class="gutter"><i style={{ left: `${at()}%` }} /></div>
            <div class="row mono dim" style={{ 'justify-content': 'space-between', 'font-size': '9.5px' }}><span>{price(p.q, s()[0])}</span><span>{price(p.q, s()[1])}</span></div>
          </div>
        )}</Show>
        <div class="dim" style={{ 'margin-top': '4px', 'font-size': '10px', 'line-height': 1.4 }}>
          {p.q.src}, {p.q.live ? 'live' : `${ago(p.q.t, now())}${now() - p.q.t < 45 ? '' : ' old'}`}{p.q.shut ? '. Its market is closed now' : p.q.thin ? '. Hardly anyone is trading it now' : ''}
          <Show when={(p.q.d == null || p.q.w == null || p.q.m == null) && p.q.away}>{(a) => <div>From {utcDay(a()[0])} to {utcDay(a()[1])} this token had left the price of its {p.q.group === 'share' ? 'share' : 'fund'}. GIOS measures no change from then.</div>}</Show>
          <Show when={usa() && exchangeOf().get('USA')}>{(x) => <div>New York {trading(x(), now()).open ? 'is open' : 'is closed'}, {bell(x(), now())}</div>}</Show>
        </div>
      </div>
      <div style={{ 'min-width': 0 }}>
        <Show when={same() && !pts().length} fallback={
          <TimeChart title={`${p.q.group === 'fx' ? p.q.name : 'Price'}${p.q.unit ? `, ${p.q.unit === '$' ? 'US$' : p.q.unit}` : ''}`} height={128} from={now() - LENGTH[len()]} to={now()} tracks={[{ name: p.q.name, pts: pts(), area: true }]} fmt={(v) => price(p.q, v)} />
        }><p class="empty">{(same() as { why?: string }).why?.replace(/^./, (c) => c.toUpperCase()) || 'No past prices are published for this one.'}</p></Show>
        <div class="row" style={{ 'margin-top': '3px', 'justify-content': 'flex-end' }}><span class="dim" style={{ 'font-size': '10px' }}>{line.loading && !same() ? 'Asking for the past prices' : same()?.src}</span><Choice<Span> label="Time shown" value={len()} onPick={setLen} options={[['day', 'Day'], ['week', 'Week'], ['month', 'Month'], ['year', 'Year']]} /></div>
      </div>
    </section>
  )
}

// --------------------------------------------------------------- exchanges

/** One and a half days of trading hours around the world, from east to west. */
function Shifts() {
  const from = () => beat() - 6 * 3600, to = () => beat() + 30 * 3600
  const list = () => exchanges() ?? []
  const open = () => list().filter((x) => trading(x, beat()).open)
  const next = createMemo(() => list().filter((x) => !trading(x, beat()).open && x.open?.some(([a]) => a > beat())).sort((a, b) => trading(a, beat()).until! - trading(b, beat()).until!)[0])
  const place = (t: number) => ((Math.max(from(), Math.min(to(), t)) - from()) / (to() - from())) * 100
  const shown = createMemo(() => { const iso = theatre(); return iso ? [...list()].sort((a, b) => Number(b.iso3 === iso) - Number(a.iso3 === iso)) : list() })
  return (
    <>
      <div class="quad">
        <div><span>Trading now</span><b>{list().length ? open().length : '–'}<small>of {list().length || '–'}</small></b></div>
        <div style={{ 'grid-column': 'span 2' }}><span>Next to open</span><b>{next()?.city ?? '–'}<small>{next() ? `in ${span(trading(next()!, beat()).until! - beat())}` : ''}</small></b></div>
        <div style={{ 'grid-column': 'span 2' }}><span>New York</span><b>{exchangeOf().get('USA') ? (trading(exchangeOf().get('USA')!, beat()).open ? 'open' : 'closed') : '–'}<small>{exchangeOf().get('USA') ? bell(exchangeOf().get('USA')!, beat()) : ''}</small></b></div>
      </div>
      <section class="shifts" aria-label="Trading hours">
        <div class="lane top"><span /><i><For each={timeTicks(from(), to(), 9)}>{(t) => <b style={{ left: `${place(t.t)}%` }}>{t.label}</b>}</For></i><span class="dim">UTC</span></div>
        <For each={shown()} fallback={<p class="empty">The trading hours have not arrived yet.</p>}>{(x) => {
          const h = () => trading(x, beat())
          return (
            <button class="lane" aria-pressed={exchange() === x.code} classList={{ here: theatre() === x.iso3 }} title={`${x.name}, ${x.city}. It is ${clock(beat() + x.offset * 60, 'UTC')} there${x.note ? `. ${x.note}` : ''}`} onClick={() => { setExchange(exchange() === x.code ? null : x.code); lookAt(x.lat, x.lon, 0.9) }}>
              <span class="cut">{x.city}{x.sure === false ? <span class="dim"> ?</span> : ''}</span>
              <i><For each={(x.open ?? []).filter(([a, b]) => b > from() && a < to())}>{([a, b]) => <u classList={{ on: a <= beat() && beat() < b }} style={{ left: `${place(a)}%`, width: `${place(b) - place(a)}%` }} />}</For></i>
              <span classList={{ good: h().open, dim: !h().open }}>{bell(x, beat())}</span>
            </button>
          )
        }}</For>
        <div class="needle" style={{ left: `calc(96px + (100% - 192px) * ${place(beat()) / 100})` }} aria-hidden="true" />
      </section>
      <Show when={list().find((x) => x.code === exchange())}>{(x) => <About x={x()} />}</Show>
      <p class="note">Regular hours of the main session, with holidays and pauses at noon. A question mark means that GIOS could not confirm the hours with the exchange itself. Hours from <Out url="https://github.com/gerrymanoim/exchange_calendars">exchange_calendars</Out> and the exchanges’ own notices.</p>
    </>
  )
}
function About(p: { x: Exchange }) {
  return (
    <section class="rel">
      <div class="row"><b class="fill">{p.x.name}</b><Key onPress={() => chooseTheatre(p.x.iso3)}>{countryName(p.x.iso3)}</Key></div>
      <p>{bell(p.x, now()).replace(/^./, (c) => c.toUpperCase())}. Local time {clock(now() + p.x.offset * 60, 'UTC')}. {p.x.note}</p>
      <Show when={p.x.shut?.length}><p class="dim">Closed on {p.x.shut!.slice(0, 6).map((d) => utcDay(Date.parse(d) / 1000)).join(', ')}.</p></Show>
    </section>
  )
}

// -------------------------------------------------------------- currencies

interface Coin { code: string; name: string; m: Money; lands: string[]; size: number }
/** Units of a currency for one US dollar, the newest that is known. */
export function useRates() {
  const day = data<Record<string, Money>>('fx')
  const live = data<Rates>('fxnow')
  const by = createMemo(() => new Map(Object.values(day() ?? {}).map((m) => [m.code, m])))
  return { day, live, by, rate: (code: string) => (code === 'USD' ? 1 : newest(by().get(code))) }
}

function Currencies() {
  const { day, live, by, rate } = useRates()
  const outlook = data<Outlook>('outlook')
  const [q, setQ] = createSignal('')
  const [order, setOrder] = createSignal<Order<'name' | 'rate' | 'day' | 'week' | 'month' | 'year' | 'size'>>(['size', -1])
  const all = createMemo<Coin[]>(() => {
    const m = new Map<string, Coin>()
    for (const [iso, x] of Object.entries(day() ?? {})) {
      const c = m.get(x.code) ?? { code: x.code, name: x.name, m: x, lands: [], size: 0 }
      c.lands.push(iso)
      c.size += outlook()?.of[iso]?.gdp?.[0]?.[1] ?? 0
      m.set(x.code, c)
    }
    return [...m.values()]
  })
  const chosen = () => money() ?? day()?.[theatre() ?? '']?.code ?? day()?.[homeIso() ?? '']?.code ?? 'EUR'
  const key = (c: Coin): string | number | null => ({ name: c.name, size: c.size, rate: rate(c.code) ?? null, day: gained(c.m, c.m.day), week: gained(c.m, c.m.week), month: gained(c.m, c.m.month), year: gained(c.m, c.m.year) })[order()[0]]
  const rows = createMemo(() => {
    const w = q().trim().toLowerCase().split(/\s+/).filter(Boolean)
    const l = all().filter((c) => c.code !== 'USD' && w.every((x) => `${c.code} ${c.name} ${c.lands.map(countryName).join(' ')}`.toLowerCase().includes(x)))
    return sorted(l, key, order()[1]).slice(0, w.length || order()[0] !== 'size' ? 200 : 48)
  })
  const head = (k: ReturnType<typeof order>[0], name: string, first: 1 | -1 = -1) => <Th k={k} by={order()} onSort={setOrder} first={first} class={k === 'name' ? '' : 'n fit'}>{name}</Th>
  return (
    <Show when={day()} fallback={<p class="empty">{asleep('fx') ? 'No exchange rates have arrived lately.' : 'The exchange rates have not arrived yet.'}</p>}>
      <Converter rate={rate} codes={[...by().keys()].sort()} from={chosen() === 'USD' ? 'EUR' : 'USD'} to={chosen()} at={live()?.t} />
      <Show when={by().get(chosen())}>{(m) => <CoinChart code={chosen()} m={m()} rate={rate(chosen()) ?? m().rate} lands={all().find((c) => c.code === chosen())?.lands ?? []} />}</Show>
      <section>
        <div class="row"><h3>What one US dollar buys, and how each currency has fared against it</h3><span class="fill" /><input class="field" style={{ width: '150px' }} type="text" placeholder="Find: peso, Kenya, IDR" aria-label="Find a currency" spellcheck={false} value={q()} onInput={(e) => setQ(e.currentTarget.value)} /></div>
        <table class="rows" style={{ 'margin-top': '4px' }}>
          <thead><tr><th class="fit">Code</th>{head('name', 'Currency', 1)}{head('rate', 'For US$1')}{head('day', 'Day')}{head('week', 'Week')}{head('month', 'Month')}{head('year', 'Year')}</tr></thead>
          <tbody><For each={rows()} fallback={<tr><td colspan="7" class="dim all">No currency matches.</td></tr>}>{(c) => (
            <tr class="go" aria-selected={chosen() === c.code} onClick={() => setMoney(c.code)}>
              <td class="fit code" style={{ color: 'var(--cyan)' }}>{c.code}</td><td class="cut">{c.name} <span class="dim">{c.lands.length > 1 ? `${c.lands.length} places` : c.lands[0]}</span></td>
              <td class="n fit"><Live v={amount(rate(c.code) ?? c.m.rate)} /></td>
              <For each={[c.m.day, c.m.week, c.m.month, c.m.year]}>{(then, i) => { const v = gained(c.m, then); return <td class="n fit"><span class="tint" style={{ '--heat': heat(v, [0.8, 1.5, 3, 12][i()]) }}>{change(v, i() > 1 ? 1 : 2)}</span></td> }}</For>
            </tr>
          )}</For></tbody>
        </table>
        <Show when={!q() && order()[0] === 'size'}><p class="note">The {rows().length} of the largest economies. Press a heading to rank all {all().length} by it.</p></Show>
        <p class="note" style={{ 'margin-top': '4px' }}>Changes compare the daily reference rates that central banks publish, gathered by <Out url="https://frankfurter.dev/">Frankfurter</Out>. Blue: the currency gained against the dollar. Brown: it lost. {live() ? `${Object.keys(live()!.rates).length} rates are renewed within minutes on trading days, last at ${stamp(live()!.t)}.` : ''}</p>
      </section>
    </Show>
  )
}
function Converter(p: { rate: (code: string) => number | undefined; codes: string[]; from: string; to: string; at?: number }) {
  const [v, setV] = createSignal('100')
  const [a, setA] = createSignal(p.from)
  const [b, setB] = createSignal(p.to)
  createEffect(on(() => p.to, (to) => { setB(to); if (a() === to) setA(to === 'USD' ? 'EUR' : 'USD') }, { defer: true }))
  const n = () => Number(v().replace(/[\s,]/g, ''))
  const out = () => { const x = p.rate(a()), y = p.rate(b()); return x && y && Number.isFinite(n()) ? (n() / x) * y : null }
  const Pick = (s: { at: string; set: (c: string) => void; name: string }) => <select class="field" aria-label={s.name} onChange={(e) => s.set(e.currentTarget.value)}><For each={['USD', ...p.codes.filter((c) => c !== 'USD')]}>{(c) => <option value={c} selected={c === s.at}>{c}</option>}</For></select>
  return (
    <section class="row" style={{ gap: '6px', 'flex-wrap': 'wrap' }}>
      <input class="field mono" style={{ width: '110px', 'text-align': 'right', 'font-size': '13px', height: '26px' }} inputmode="decimal" aria-label="Amount" value={v()} onInput={(e) => setV(e.currentTarget.value)} />
      <Pick at={a()} set={setA} name="From" />
      <Key label="Swap the two currencies" title="Swap" onPress={() => { const x = a(); setA(b()); setB(x) }}>⇄</Key>
      <Pick at={b()} set={setB} name="To" />
      <b class="big" style={{ 'margin-left': '4px' }}>{out() === null ? '–' : amount(out()!)}<small>{b()}</small></b>
      <span class="fill" />
      <span class="dim">1 {a()} = {p.rate(a()) && p.rate(b()) ? amount(p.rate(b())! / p.rate(a())!) : '–'} {b()}</span>
    </section>
  )
}
function CoinChart(p: { code: string; m: Money; rate: number; lands: string[] }) {
  const [years, setYears] = createSignal<1 | 5 | 20>(1)
  const [line] = createResource(() => p.code !== 'USD' && ([p.code, years()] as const), ([c, y]) => get<Course>(`/api/course/${c}/${y}`).then((l) => ({ ...l, key: `${c}${y}` }), () => ({ key: `${c}${y}`, line: [] as Pt[] })))
  const pts = createMemo<Pt[]>(() => (line.latest?.key === `${p.code}${years()}` ? line.latest.line : []))
  return (
    <Show when={p.code !== 'USD'}>
      <section>
        <TimeChart title={`${p.m.name || p.code}, for one US dollar`} height={104} from={now() - years() * 366 * 86400} to={now()} tracks={[{ name: p.code, pts: pts(), area: true }]} fmt={amount} unit={p.code} />
        <div class="row" style={{ 'margin-top': '3px' }}><span class="dim cut fill" style={{ 'font-size': '10px' }}>A rising line means that the currency loses value. Used in {p.lands.slice(0, 5).map(countryName).join(', ')}{p.lands.length > 5 ? ` and ${p.lands.length - 5} more` : ''}.</span><Choice<1 | 5 | 20> label="Years shown" value={years()} onPick={setYears} options={[[1, '1 year'], [5, '5 years'], [20, '20 years']]} /></div>
      </section>
    </Show>
  )
}

// --------------------------------------------------------------- economies

const IMF = [['growth', 'Growth', 'Growth of output after inflation'], ['prices', 'Prices', 'Rise of consumer prices'], ['jobless', 'No job', 'Share of the labour force without work'], ['debt', 'Debt', 'Government debt as a share of output']] as const
type Col = 'name' | 'gdp' | 'each' | 'rate' | 'money' | (typeof IMF)[number][0]

function Economies() {
  const outlook = data<Outlook>('outlook')
  const policy = data<Record<string, Policy>>('policy')
  const day = data<Record<string, Money>>('fx')
  const [year, setYear] = createSignal(new Date().getUTCFullYear())
  const [q, setQ] = createSignal('')
  const [all, setAll] = createSignal(false)
  const [order, setOrder] = createSignal<Order<Col>>(['gdp', -1])
  const of = (f: Forecast | undefined, k: keyof Forecast, y = year()) => f?.[k]?.find((x) => x[0] === y)?.[1] ?? null
  const years = createMemo(() => [...new Set(Object.values(outlook()?.of ?? {}).slice(0, 12).flatMap((f) => (f.growth ?? []).map((x) => x[0])))].sort())
  const own = createMemo(() => new Set(boot()?.theatres.map((t) => t.iso3)))
  const most = lines()
  const key = (iso: string): string | number | null => {
    const [k] = order(), f = outlook()?.of[iso]
    return k === 'name' ? countryName(iso) : k === 'rate' ? (policy()?.[iso]?.rate ?? null) : k === 'money' ? gained(day()?.[iso], day()?.[iso]?.year) : of(f, k)
  }
  const rows = createMemo(() => {
    const w = q().trim().toLowerCase()
    const l = sorted(Object.keys(outlook()?.of ?? {}).filter((iso) => countryName(iso) && (!w || `${countryName(iso)} ${iso}`.toLowerCase().includes(w))), key, order()[1])
    return w || all() ? l : l.slice(0, most)
  })
  const head = (k: Col, name: string, title?: string, first: 1 | -1 = -1) => <Th k={k} by={order()} onSort={setOrder} first={first} class={k === 'name' ? '' : 'n fit'} title={title}>{name}</Th>
  return (
    <Show when={outlook()} fallback={<p class="empty">{asleep('outlook') ? 'The figures have not arrived lately.' : 'The figures of the International Monetary Fund have not arrived yet.'}</p>}>
      <Show when={theatre()} keyed>{(iso) => <Economy iso={iso} />}</Show>
      <section>
        <div class="row"><h3>Economies side by side</h3><span class="fill" /><input class="field" style={{ width: '120px' }} type="text" placeholder="Find a country" aria-label="Find a country" spellcheck={false} value={q()} onInput={(e) => setQ(e.currentTarget.value)} /><Choice<number> label="Year" value={year()} onPick={setYear} options={years().map((y) => [y, String(y)] as const)} /></div>
        <table class="rows" style={{ 'margin-top': '4px' }}>
          <thead><tr>{head('name', 'Country', undefined, 1)}{head('gdp', 'Output', 'Gross domestic product in US dollars')}{head('each', 'Per person', 'Output per person in US dollars')}<For each={IMF}>{([k, name, about]) => head(k, name, about, k === 'growth' ? -1 : -1)}</For>{head('rate', 'Bank rate', 'The interest rate set by the central bank, today')}{head('money', 'Currency', 'Against the US dollar over the past year')}</tr></thead>
          <tbody><For each={rows()} fallback={<tr><td colspan="9" class="dim all">No country matches.</td></tr>}>{(iso) => {
            const f = () => outlook()!.of[iso], r = () => policy()?.[iso]
            const m = () => gained(day()?.[iso], day()?.[iso]?.year)
            return (
              <tr class="go" aria-selected={theatre() === iso} onClick={() => chooseTheatre(theatre() === iso ? null : iso)}>
                <td class="cut"><button class={own().has(iso) ? 'pick' : ''}>{countryName(iso)}</button></td>
                <td class="n fit calc">{short(of(f(), 'gdp'))}</td><td class="n fit calc">{num(of(f(), 'each'))}</td>
                <For each={IMF}>{([k]) => <td class="n fit calc">{of(f(), k) === null ? <span class="dim">–</span> : `${k === 'growth' ? signed(of(f(), k)!, 1) : num(of(f(), k), 1)}%`}</td>}</For>
                <td class="n fit" title={r() ? `${r()!.was !== undefined ? `${num(r()!.was, 2)}% before. ` : ''}Set ${utcDay(r()!.since, true)}` : 'Not in the list of the Bank for International Settlements'}>{r() ? <>{num(r()!.rate, 2)}%{r()!.was !== undefined && now() - r()!.since < 120 * 86400 ? <i class="way">{r()!.rate > r()!.was! ? '▲' : '▼'}</i> : ''}</> : <span class="dim">–</span>}</td>
                <td class="n fit"><Show when={iso !== 'USA' && m() !== null} fallback={<span class="dim">–</span>}><span class="tint" style={{ '--heat': heat(m(), 12) }}>{change(m(), 1)}</span></Show></td>
              </tr>
            )
          }}</For></tbody>
        </table>
        <Show when={!q()}><div class="row" style={{ 'margin-top': '5px' }}><Key onPress={() => setAll(!all())}>{all() ? `Show the first ${most}` : `Show all ${Object.keys(outlook()!.of).length}`}</Key><span class="dim" style={{ 'font-size': '10px' }}>Blue names are the countries GIOS follows by city.</span></div></Show>
        <p class="note" style={{ 'margin-top': '5px' }}>Magenta figures are the estimates and forecasts of the <Out url="https://www.imf.org/en/Publications/WEO">World Economic Outlook</Out>, IMF, {utcDay(outlook()!.issued, true).replace(/^\d+ /, '')}. Central bank rates come from the <Out url="https://data.bis.org/">Bank for International Settlements</Out> and are {span(now() - Math.max(0, ...Object.values(policy() ?? {}).map((x) => x.at)))} old at the least. An arrow marks a change in the past four months.</p>
      </section>
    </Show>
  )
}

const SERIES = [
  ['prices', 'Consumer prices, change on a year ago', '%'], ['jobless', 'Unemployment', '%'], ['stocks', 'Share prices, official index', ''], ['industry', 'Industrial output, change on a year ago', '%'], ['reserves', 'Reserves of the central bank', 'US$'],
] as const
/** One country month by month. */
function Economy(p: { iso: string }) {
  const months = data<Months>('months')
  const policy = data<Record<string, Policy>>('policy')
  const outlook = data<Outlook>('outlook')
  const day = data<Record<string, Money>>('fx')
  const m = () => months()?.of[p.iso] ?? {}
  const x = () => exchangeOf().get(p.iso)
  const from = (l: Pt[]) => Math.min(now() - 700 * 86400, l[0]?.[0] ?? now())
  const trade = () => (m().exports || m().imports ? [...(m().exports ? [{ name: 'Exports', pts: m().exports!, ink: pen.kinds[0] }] : []), ...(m().imports ? [{ name: 'Imports', pts: m().imports!, ink: pen.kinds[5] }] : [])] : null)
  const rate = () => policy()?.[p.iso]
  const nothing = () => !Object.keys(m()).length && !rate()
  return (
    <section>
      <div class="row" style={{ 'align-items': 'baseline', 'flex-wrap': 'wrap', gap: '3px 14px' }}>
        <h3 style={{ 'font-size': '13px' }}>{countryName(p.iso)}</h3>
        <Show when={x()}>{(e) => <button class="pick" onClick={() => { setExchange(e().code); setMarketView('hours') }}>{e().name}: {bell(e(), now())}</button>}</Show>
        <Show when={day()?.[p.iso]}>{(c) => <button class="pick" onClick={() => { setMoney(c().code); setMarketView('money') }}>{c().name}: {amount(c().rate)} for a dollar</button>}</Show>
      </div>
      <Show when={!nothing()} fallback={<p class="note">No monthly figures are published for this country in the sources GIOS reads.</p>}>
        <div class="two" style={{ 'margin-top': '6px' }}>
          <Show when={rate()?.line.length}><TimeChart title="Central bank rate" unit="%" height={78} gap={1e12} from={from(rate()!.line)} to={now()} tracks={[{ name: 'Rate', pts: [...rate()!.line, [now(), rate()!.rate]], step: true }]} fmt={(v) => num(v, 2)} /></Show>
          <For each={SERIES}>{([k, name, unit]) => <Show when={(m()[k]?.length ?? 0) > 2}><TimeChart title={name} unit={unit} height={78} gap={125 * 86400} from={from(m()[k]!)} to={now()} tracks={[{ name, pts: m()[k]! }]} fmt={(v) => (k === 'reserves' ? short(v) : num(v, 1))} yfmt={k === 'reserves' ? short : undefined} refs={k === 'industry' ? [{ v: 0, label: '' }] : undefined} /></Show>}</For>
          <Show when={trade()}>{(t) => <TimeChart title="Trade a month" unit="US$" height={78} gap={125 * 86400} from={from(t()[0].pts)} to={now()} tracks={t()} fmt={short} yfmt={short} />}</Show>
          <Show when={(outlook()?.of[p.iso]?.growth?.length ?? 0) > 1}>
            <TimeChart title="Growth and prices, IMF forecast" unit="%" height={78} gap={1e9} from={yearOf(outlook()!.of[p.iso].growth![0][0]) - 60 * 86400} to={yearOf(outlook()!.of[p.iso].growth!.at(-1)![0]) + 60 * 86400}
              tracks={[{ name: 'Growth', pts: outlook()!.of[p.iso].growth!.map(([y, v]) => [yearOf(y), v]), ink: 'var(--magenta)' }, { name: 'Prices', pts: (outlook()!.of[p.iso].prices ?? []).map(([y, v]) => [yearOf(y), v]), ink: 'var(--calc-dim)', dash: true }]} fmt={(v) => num(v, 1)} />
          </Show>
        </div>
        <p class="note" style={{ 'margin-top': '4px' }}>Monthly figures from national offices, gathered by the <Out url="https://datacatalog.worldbank.org/search/dataset/0037798">World Bank</Out>{months()?.oecd[p.iso] ? <> and the <Out url="https://data-explorer.oecd.org/">OECD</Out></> : ''}. They appear weeks or months after the month they describe. Trade is in goods with the whole world, from the <Out url="https://data.imf.org/en/datasets/IMF.STA:IMTS">IMF</Out>, which fills gaps with estimates from what the partner countries report.</p>
      </Show>
    </section>
  )
}
const yearOf = (y: number) => Date.UTC(y, 6, 1) / 1000

// ------------------------------------------------------------- big picture

function World() {
  const yields = data<Yields>('yields')
  const debt = data<Pt[]>('debt')
  const food = data<Food>('food')
  const supply = data<Pt[]>('supply')
  const news = data<Story[]>('business')
  const [only, setOnly] = createSignal<'all' | 'bank'>('all')
  const stories = createMemo(() => (news() ?? []).filter((s) => only() === 'all' || s.bank).slice(0, 26))
  const year = () => { const l = debt(); return l && l.length > 1 ? l.at(-1)![1] - (l.findLast((p) => p[0] <= l.at(-1)![0] - 364 * 86400) ?? l[0])[1] : null }
  const pairs = (f: Food, k: keyof Food['v']): Pt[] => f.t.map((t, i) => [t, f.v[k][i]])
  return (
    <>
      <Show when={yields()} fallback={<p class="note">The US Treasury’s interest rates have not arrived yet.</p>}>{(y) => (
        <div class="two">
          <Curve y={y()} />
          <TimeChart title="Interest on US debt" unit="%" height={132} from={y().days[0]} to={now()} tracks={[{ name: '2 years', pts: y().days.map((t, i): Pt => [t, y().two[i] ?? NaN]), ink: pen.kinds[0] }, { name: '10 years', pts: y().days.map((t, i): Pt => [t, y().ten[i] ?? NaN]), ink: pen.kinds[5] }]} fmt={(v) => num(v, 2)} note="When two years cost more than ten, investors usually expect rates to fall." />
        </div>
      )}</Show>
      <div class="two">
        <Show when={debt()?.length}><TimeChart title="US national debt" unit="US$" yfmt={(v) => `${num(v / 1e12, 1)}T`} height={92} gap={40 * 86400} from={debt()![0][0]} to={now()} tracks={[{ name: 'Debt', pts: debt()!, area: true }]} fmt={short} note={year() ? `${short(year()!)} more than a year before, or US$${num(year()! / 365 / 86400)} every second. US Treasury.` : 'US Treasury.'} /></Show>
        <Show when={supply()?.length}><TimeChart title="Pressure on supply chains" height={92} gap={70 * 86400} from={supply()![0][0]} to={now()} tracks={[{ name: 'Index', pts: supply()! }]} fmt={(v) => signed(v, 2)} refs={[{ v: 0, label: 'usual' }]} note="Above zero, freight costs more and deliveries take longer than usual. Federal Reserve Bank of New York." /></Show>
      </div>
      <Show when={food()}>{(f) => (
        <TimeChart title="World food prices" height={124} from={Math.max(f().t[0], now() - 7 * 31556952)} to={now()} fmt={(v) => num(v, 1)} refs={[{ v: 100, label: '' }]}
          tracks={([['all', 'All'], ['cereals', 'Cereals'], ['oils', 'Oils'], ['dairy', 'Dairy'], ['meat', 'Meat'], ['sugar', 'Sugar']] as const).map(([k, name], i) => ({ name, pts: pairs(f(), k), ink: i ? pen.kinds[i - 1] : undefined }))} note={`FAO Food Price Index, ${utcDay(f().t.at(-1)!, true).replace(/^\d+ /, '')}. 100 is the average of 2014 to 2016. A new month appears in the first week of the next.`} />
      )}</Show>
      <section>
        <div class="row"><h3>Business headlines</h3><span class="fill" /><Choice<'all' | 'bank'> label="Which" value={only()} onPick={setOnly} options={[['all', 'All'], ['bank', 'Central banks']]} /></div>
        <ul class="items"><For each={stories()} fallback={<li class="dim">{asleep('business') ? 'No newsroom has answered lately.' : 'Nothing has arrived yet.'}</li>}>{(s) => <li class="kv" style={{ height: '18.5px', 'border-bottom': '1px solid var(--hair)' }}><Out url={s.url}>{s.text}</Out><span class="dim" style={{ 'font-size': '10px' }}>{s.from.replace(/^US /, '')}, {ago(s.t, now())}</span></li>}</For></ul>
      </section>
    </>
  )
}

/** Interest by how long the money is lent, now and earlier. */
function Curve(p: { y: Yields }) {
  const [w, ref] = useWidth()
  const [at, setAt] = createSignal<number | null>(null)
  const H = 132, L = 34, B = 16, T = 5
  const lines = (): [string, (number | null)[], string, number][] => [['now', p.y.now, pen.ink, 2], ['a week ago', p.y.week, pen.kinds[0], 1.3], ['a month ago', p.y.month, pen.kinds[5], 1.3], ['start of the year', p.y.start, pen.kinds[3], 1.3]]
  const all = () => lines().flatMap((l) => l[1]).filter((v): v is number => v !== null)
  const lo = () => Math.floor(Math.min(...all()) * 4 - 0.3) / 4, hi = () => Math.ceil(Math.max(...all()) * 4 + 0.3) / 4
  const x = (i: number) => L + 8 + (i / (p.y.terms.length - 1)) * (w() - L - 16)
  const y = (v: number) => T + (1 - (v - lo()) / (hi() - lo())) * (H - B - T)
  const name = (t: number) => (t < 1 ? `${Math.round(t * 12)} mo` : `${t} y`)
  const d = (l: (number | null)[]) => l.map((v, i) => (v === null ? '' : `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(v).toFixed(1)}`)).join('')
  const ticks = () => { const s = hi() - lo() > 1.6 ? 0.5 : 0.25; return Array.from({ length: Math.floor((hi() - lo()) / s) + 1 }, (_, i) => lo() + i * s) }
  const read = (l: (number | null)[]) => num(l[at() ?? p.y.terms.indexOf(10)], 2)
  return (
    <figure class="chart" ref={ref}>
      <figcaption class="cap"><h3>US interest by length</h3><span class="read">{name(p.y.terms[at() ?? p.y.terms.indexOf(10)])} {read(p.y.now)}%</span></figcaption>
      <svg height={H} role="img" aria-label={`Interest on US government bonds. Ten years: ${num(p.y.now[p.y.terms.indexOf(10)], 2)} percent`} onPointerLeave={() => setAt(null)} onPointerMove={(e) => setAt(Math.max(0, Math.min(p.y.terms.length - 1, Math.round(((inside(e).x - L - 8) / (w() - L - 16)) * (p.y.terms.length - 1)))))}>
        <For each={ticks()}>{(v) => <g><line x1={L} x2={w()} y1={y(v)} y2={y(v)} stroke="var(--grid)" /><text x={L - 5} y={y(v) + 3} text-anchor="end">{+v.toFixed(2)}</text></g>}</For>
        <For each={p.y.terms}>{(t, i) => <Show when={w() > 330 || i() % 2 === 0}><text x={x(i())} y={H - 3} text-anchor="middle">{name(t)}</text></Show>}</For>
        <For each={lines().reverse()}>{(l) => <path d={d(l[1])} fill="none" stroke={l[2]} stroke-width={l[3]} stroke-linejoin="round" />}</For>
        <Show when={at() !== null}><line x1={x(at()!)} x2={x(at()!)} y1={T} y2={H - B} stroke="var(--cyan)" opacity="0.7" /><For each={lines()}>{(l) => <Show when={l[1][at()!] !== null}><circle cx={x(at()!)} cy={y(l[1][at()!]!)} r="3.5" fill={l[2]} stroke="var(--glass)" stroke-width="1.5" /></Show>}</For></Show>
        <rect x={L} width={Math.max(0, w() - L)} height={H} fill="transparent" />
      </svg>
      <p class="legend dim" style={{ 'font-size': '10px', 'flex-wrap': 'wrap' }}><For each={lines()}>{(l) => <span><i style={{ color: l[2] }} />{l[0]} {read(l[1])}</span>}</For></p>
    </figure>
  )
}
