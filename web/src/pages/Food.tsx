import { createMemo, createSignal, For, Show } from 'solid-js'
import type { Food as Prices, Harvest } from '../lib/types'
import { FOOD } from '../lib/facts'
import { num, short, signed, utcDay } from '../lib/fmt'
import { crop, setCrop } from '../lib/chosen'
import { EDITION, harvests, nations } from '../lib/nations'
import { pen } from '../lib/theme'
import { chooseTheatre, countryName, data, absent, now, theatre } from '../state'
import { Choice, Key } from '../ui/bits'
import { TimeChart } from '../ui/chart'
import { Bars, Line, Ranks, Standings, Title } from '../ui/nation'
import { nth } from '../ui/Strip'

const KINDS = [['all', 'All food'], ['cereals', 'Cereals'], ['oils', 'Oils'], ['dairy', 'Dairy'], ['meat', 'Meat'], ['sugar', 'Sugar']] as const

/** What the world grows, what food costs, and who has enough of it. */
export function Food() {
  return (
    <>
      <Title name="Food" />
      <div class="scroll"><div class="page"><Show when={theatre()} keyed fallback={<World />}>{(iso) => <Country iso={iso} />}</Show></div></div>
    </>
  )
}

/** The part of the world's harvest that one country brings in. */
export const shareOf = (h: Harvest, iso: string) => { const i = h.iso3.indexOf(iso); return i < 0 ? null : { rank: i + 1, t: h.t[i], share: (h.t[i] / h.world) * 100 } }

function World() {
  const food = data<Prices>('food')
  const [years, setYears] = createSignal<number>(10)
  const change = (k: (typeof KINDS)[number][0]) => { const v = food()?.v[k]; return v && v.length > 12 ? (v.at(-1)! / v.at(-13)! - 1) * 100 : null }
  const h = createMemo(() => harvests()?.find((x) => x.key === crop()) ?? harvests()?.[0])
  return (
    <>
      <Show when={food()} fallback={<p class="note">{absent('No prices.', 'food')}</p>}>{(f) => (
        <section>
          <h3>What food costs, {utcDay(f().t.at(-1)!, true).replace(/^\d+ /, '')} <Choice<number> label="Years" value={years()} onPick={setYears} options={[[3, '3 years'], [10, '10 years'], [36, 'Since 1990']]} /></h3>
          <div class="quad six"><For each={KINDS}>{([k, name]) => <div title="Average of 2014 to 2016 is 100. Beside it the change within a year"><span>{name}</span><b>{num(f().v[k].at(-1)!, 1)}<small>{change(k) === null ? '' : `${signed(change(k)!, 0)}%`}</small></b></div>}</For></div>
          <TimeChart title="World food prices" height={132} from={Math.max(f().t[0], now() - years() * 31556952)} to={now()} fmt={(v) => num(v, 1)} refs={[{ v: 100, label: '' }]}
            tracks={KINDS.map(([k, name], i) => ({ name, ink: i ? pen.kinds[i - 1] : pen.ink, pts: f().t.map((t, j) => [t, f().v[k][j]]) }))} note="FAO Food Price Index, monthly. The average of 2014 to 2016 is 100." />
        </section>
      )}</Show>
      <section>
        <h3>Who grows it</h3>
        <div class="keys wrap"><For each={harvests()}>{(x) => <Key on={h()?.key === x.key} onPress={() => setCrop(x.key)}>{x.name}</Key>}</For></div>
        <Show when={h()} fallback={<p class="note">{absent('No harvests.', 'harvests')}</p>}>{(x) => (
          <>
            <p style={{ margin: '5px 0 3px' }}><b class="big">{short(x().world)}</b> tonnes in {x().year}. The first three countries bring in {num((x().t.slice(0, 3).reduce((a, b) => a + b, 0) / x().world) * 100)}%.</p>
            <Bars rows={x().iso3.slice(0, 15).map((iso, i) => [countryName(iso), (x().t[i] / x().world) * 100, `${short(x().t[i])} tonnes`] as const)} go={(n) => chooseTheatre(x().iso3.find((i) => countryName(i) === n)!)} />
            <p class="note">Share of the world’s harvest, counted by the FAO. Press a country to see all it grows.</p>
          </>
        )}</Show>
      </section>
      <Ranks facts={FOOD} start="hunger" />
    </>
  )
}

function Country(p: { iso: string }) {
  const n = () => nations()?.[p.iso]
  const grown = createMemo(() => (harvests() ?? []).flatMap((h) => { const s = shareOf(h, p.iso); return s ? [{ h, ...s }] : [] }).sort((a, b) => b.share - a.share))
  return (
    <>
      <section>
        <h3>What {countryName(p.iso)} grows, raises and catches</h3>
        <table class="rows">
          <thead><tr><th>Food</th><th class="n fit">Tonnes</th><th class="n fit">Of the world</th><th class="n fit">Rank</th></tr></thead>
          <tbody><For each={grown()} fallback={<tr><td colspan="4" class="dim">{absent('No harvest is reported.', 'harvests')}</td></tr>}>{(x) => <tr class="go" title={`Who else grows it, ${x.h.year}`} onClick={() => { setCrop(x.h.key); chooseTheatre(null) }}><td class="cut"><button>{x.h.name}</button></td><td class="n fit">{short(x.t)}</td><td class="n fit">{x.share < 0.05 ? '<0.1' : num(x.share, 1)}%</td><td class="n fit dim">{x.rank === 1 ? '1st' : nth(x.rank)}</td></tr>}</For></tbody>
        </table>
        <p class="note">FAO by way of Our World in Data, {grown()[0]?.h.year ?? ''}.</p>
        <dl class="pairs"><Line k="Most by weight" v={n()?.crops} /></dl><Show when={n()?.crops}><p class="note">World Factbook, {EDITION}.</p></Show>
      </section>
      <Standings iso={p.iso} facts={FOOD} name="Farms, food and hunger" />
      <p class="note">Amounts of food are what is on sale for each person, so what is thrown away counts too.</p>
    </>
  )
}
