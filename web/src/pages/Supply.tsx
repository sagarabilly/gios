import { createMemo, createResource, createSignal, For, Show } from 'solid-js'
import type { Commerce, Good, Straits } from '../lib/types'
import { TRADE } from '../lib/facts'
import { num, short } from '../lib/fmt'
import { good, setGood, setSeaView, setStrait } from '../lib/chosen'
import { against } from '../lib/sea'
import { CHAPTERS, EDITION, goods, nations } from '../lib/nations'
import { chooseTheatre, countryName, data, get, absent, setPage, theatre } from '../state'
import { Choice, sorted, Th, type Order } from '../ui/bits'
import { Bars, Line, Standings, Title } from '../ui/nation'

const GROUPS = [['', 'All'], ['tech', 'Technology'], ['vehicles', 'Vehicles'], ['health', 'Health'], ['energy', 'Energy'], ['raw', 'Raw materials'], ['food', 'Food'], ['wear', 'Clothes']] as const

/** Where the goods everybody needs come from, and how few hands they pass through. */
export function Supply() {
  return (
    <>
      <Title name="Supply" />
      <div class="scroll"><div class="page"><Show when={theatre()} keyed fallback={<World />}>{(iso) => <Country iso={iso} />}</Show></div></div>
    </>
  )
}

/** How much of the exports the first few countries have, in percent. */
export const firstOf = (g: Good, n: number) => (g.out.total ? (g.out.v.slice(0, n).reduce((a, b) => a + b, 0) / g.out.total) * 100 : 0)

function World() {
  const [group, setGroup] = createSignal<string>('')
  const [by, sort] = createSignal<Order<'name' | 'total' | 'one' | 'three'>>(['three', -1])
  const straits = data<Straits>('straits')
  const rows = createMemo(() => sorted((goods()?.of ?? []).filter((g) => !group() || g.group === group()), (g) => ({ name: g.name, total: g.out.total, one: firstOf(g, 1), three: firstOf(g, 3) })[by()[0]], by()[1]))
  const slow = createMemo(() => (straits()?.of ?? []).filter((s) => s.usual >= 5).map((s) => ({ s, k: (against(s) - 1) * 100 })).sort((a, b) => a.k - b.k).slice(0, 6))
  return (
    <>
      <section>
        <h3>Who the world buys from{goods() ? `, ${goods()!.year}` : ''}</h3>
        <Choice label="Kind of goods" value={group()} onPick={setGroup} options={GROUPS} />
        <table class="rows" style={{ 'margin-top': '5px' }}>
          <thead><tr><Th k="name" by={by()} onSort={sort} first={1}>Goods</Th><Th k="total" by={by()} onSort={sort} class="n fit" title="Exports of all countries in US dollars">Sold, US$</Th><th>Largest seller</th><Th k="one" by={by()} onSort={sort} class="n fit" title="The largest seller's part of all exports">Its part</Th><Th k="three" by={by()} onSort={sort} class="n fit" title="The part of the three largest sellers together">First three</Th></tr></thead>
          <tbody><For each={rows()} fallback={<tr><td colspan="5" class="dim">{absent('Nothing here.', 'goods')} The United Nations answer slowly; the first time takes some minutes.</td></tr>}>{(g) => (
            <>
              <tr class="go" aria-selected={good() === g.code} title={g.about} onClick={() => setGood(good() === g.code ? null : g.code)}><td class="cut"><button>{g.name}</button></td><td class="n fit">{short(g.out.total)}</td><td class="cut">{countryName(g.out.iso3[0])}</td><td class="n fit">{num(firstOf(g, 1))}%</td><td class={`n fit ${firstOf(g, 3) >= 75 ? 'l2' : ''}`}>{num(firstOf(g, 3))}%</td></tr>
              <Show when={good() === g.code}><tr><td class="all" colspan="5"><Trade g={g} /></td></tr></Show>
            </>
          )}</For></tbody>
        </table>
        <p class="note">Told by customs to the United Nations (Comtrade), in the value of the goods. Amber where three countries sell three quarters or more: if one of them fails, few others can step in. Goods that only pass through a country may count as its exports. Taiwan, Russia and some others do not report, or not in time, so what they sell is counted by their buyers.</p>
      </section>
      <Show when={slow().length}>
        <section>
          <h3>Narrow passages now</h3>
          <table class="rows"><thead><tr><th>Passage</th><th class="n fit">Ships a day</th><th class="n fit">Usual</th><th class="n fit">Change</th></tr></thead><tbody><For each={slow()}>{({ s, k }) => (
            <tr class="go" onClick={() => { setStrait(s.id); setSeaView('straits'); setPage('shipping') }}><td class="cut"><button>{s.name}</button></td><td class="n fit">{num(s.usual * against(s), 1)}</td><td class="n fit dim">{num(s.usual, 1)}</td><td class={`n fit ${k < -50 ? 'l3' : k < -20 ? 'l2' : ''}`}>{k > 0 ? '+' : k < 0 ? '−' : ''}{num(Math.abs(k))}%</td></tr>
          )}</For></tbody></table>
          <p class="note">Ships that passed in the latest week that is counted, from IMF PortWatch. Press one for its history.</p>
        </section>
      </Show>
    </>
  )
}

function Trade(p: { g: Good }) {
  const heard = () => p.g.out.iso3.slice(0, 8).filter((i) => p.g.out.heard?.includes(i))
  const side = (f: Good['out']) => f.iso3.slice(0, 8).map((iso, i) => [countryName(iso), (f.v[i] / f.total) * 100, `US$ ${short(f.v[i])}`] as const)
  const open = (f: Good['out']) => (n: string) => { const iso = f.iso3.find((i) => countryName(i) === n); if (iso) chooseTheatre(iso) }
  return (
    <>
      <p class="note">{p.g.about}. {p.g.out.n} countries told what they sell, {p.g.in.n} what they buy.{heard().length ? ` Counted by what their buyers told: ${heard().map(countryName).join(', ')}.` : ''}</p>
      <div class="two even"><section><h3>Sellers</h3><Bars rows={side(p.g.out)} go={open(p.g.out)} /></section><section><h3>Buyers</h3><Bars rows={side(p.g.in)} go={open(p.g.in)} /></section></div>
    </>
  )
}

function Country(p: { iso: string }) {
  const [c] = createResource(() => p.iso, (iso) => get<Commerce>(`/api/commerce/${iso}`))
  const n = () => nations()?.[p.iso]
  const parts = (l: Commerce['sell'], total: number, name: (k: string) => string) => l.slice(0, 10).map((x) => [name(x.k), (x.v / total) * 100, `US$ ${short(x.v)}`] as const)
  const chapter = (k: string) => CHAPTERS[k] ?? `Chapter ${k}`
  const open = (l: Commerce['to']) => (name: string) => { const x = l.find((y) => countryName(y.k) === name); if (x) chooseTheatre(x.k) }
  const strong = createMemo(() => (goods()?.of ?? []).flatMap((g) => { const i = g.out.iso3.indexOf(p.iso); return i >= 0 && i < 10 ? [{ g, rank: i + 1, share: (g.out.v[i] / g.out.total) * 100 }] : [] }).sort((a, b) => b.share - a.share))
  return (
    <>
      <Show when={!c.error} fallback={<p class="note">{String((c.error as Error)?.message ?? 'The United Nations did not answer.')}</p>}>
        <Show when={c()} fallback={<p class="note">Asking the United Nations what {countryName(p.iso)} sells and buys. The first time this takes ten to twenty seconds.</p>}>{(x) => (
          <>
            <div class="quad"><div><span>Sold abroad, {x().year}</span><b>{short(x().out)}<small>US$</small></b></div><div><span>Bought abroad</span><b>{short(x().in)}<small>US$</small></b></div><div><span>{x().out >= x().in ? 'Sold more by' : 'Bought more by'}</span><b>{short(Math.abs(x().out - x().in))}<small>US$</small></b></div></div>
            <div class="two even">
              <section><h3>Sells</h3><Bars rows={parts(x().sell, x().out, chapter)} /></section>
              <section><h3>Buys</h3><Bars rows={parts(x().buy, x().in, chapter)} /></section>
              <section><h3>Sells to</h3><Bars rows={parts(x().to, x().out, countryName)} go={open(x().to)} /></section>
              <section><h3>Buys from</h3><Bars rows={parts(x().from, x().in, countryName)} go={open(x().from)} /></section>
            </div>
            <p class="note">Shares of all goods, from UN Comtrade for {x().year}. Services such as tourism are not counted.</p>
          </>
        )}</Show>
      </Show>
      <Show when={strong().length}>
        <section>
          <h3>Where the world depends on it</h3>
          <table class="rows"><thead><tr><th>Goods</th><th class="n fit">Of all exports</th><th class="n fit">Rank</th></tr></thead><tbody><For each={strong()}>{(s) => <tr class="go" onClick={() => { setGood(s.g.code); chooseTheatre(null) }}><td class="cut"><button>{s.g.name}</button></td><td class="n fit">{num(s.share, 1)}%</td><td class="n fit dim">{s.rank}</td></tr>}</For></tbody></table>
        </section>
      </Show>
      <Standings iso={p.iso} facts={TRADE} name="Trade in figures" />
      <Show when={n()?.sells || n()?.buys}><section><h3>As the World Factbook put it, {EDITION}</h3><dl class="pairs"><Line k="Sells" v={n()?.sells} /><Line k="To" v={n()?.sellsTo} /><Line k="Buys" v={n()?.buys} /><Line k="From" v={n()?.buysFrom} /></dl></section></Show>
    </>
  )
}
