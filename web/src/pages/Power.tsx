import { createMemo, createResource, createSignal, For, Show } from 'solid-js'
import type { PowerGrid, Series } from '../lib/types'
import { grid, setGrid } from '../lib/chosen'
import { num, span } from '../lib/fmt'
import { complete, counts, grids, lacks, lowCarbon, parts, PLACE, recent, size, SOURCES } from '../lib/power'
import { asleep, beat, countryName, feeds, get, live, now, place, theatre } from '../state'
import { Spark, TimeChart, type Pt } from '../ui/chart'
import { Choice, Live, Out } from '../ui/bits'
import { lookAt } from '../ui/Scope'

type By = 'size' | 'clean' | 'name'
const gw = (mw: number) => num(mw / 1000, mw < 9950 ? 1 : 0)

/** What makes electricity at this moment, wherever a grid operator tells. */
export function Power() {
  const [by, setBy] = createSignal<By>('size')
  const all = () => grids() ?? []
  const rows = createMemo(() => {
    const iso = theatre()
    return [...all()].sort((a, b) => Number(b.iso3 === iso) - Number(a.iso3 === iso) || (by() === 'name' ? a.name.localeCompare(b.name) : by() === 'clean' ? (lowCarbon(b) ?? -1) - (lowCarbon(a) ?? -1) : size(b) - size(a)))
  })
  const present = createMemo(() => all().filter(recent))
  const told = createMemo(() => all().filter(counts))
  const share = () => { let low = 0, sum = 0; for (const g of told()) parts(g).forEach((v, i) => ((sum += v), (low += SOURCES[i].low ? v : 0))); return sum ? (low / sum) * 100 : null }
  const ranked = createMemo(() => [...told()].sort((a, b) => lowCarbon(b)! - lowCarbon(a)!))
  const every = createMemo(() => SOURCES.map((_, i) => told().reduce((n, g) => n + parts(g)[i], 0)))
  const made = () => every().reduce((a, b) => a + b, 0)
  /** For each source: the grid that makes most of it, and the one that leans on it most. */
  const lead = createMemo(() => SOURCES.slice(0, -1).map((s, i) => {
    const l = told().map((g) => { const p = parts(g); return { g, mw: p[i], part: p[i] / p.reduce((a, b) => a + b, 0) } })
    return { s, i, all: every()[i], most: [...l].sort((a, b) => b.mw - a.mw)[0], leans: [...l].sort((a, b) => b.part - a.part)[0] }
  }).filter((x) => x.all > 0))
  const [day] = createResource(() => [all().map((g) => g.id).join(), Math.floor(beat() / 900)] as const, ([ids]) => (ids ? get<Series>(`/api/series?names=${ids.split(',').map((id) => `power.${id}`).join()}&from=${now() - 86400}&max=60`).catch(() => ({}) as Series) : ({} as Series)))
  const off = () => feeds.filter((f) => f.id.startsWith('power-') && f.fails > 1).map((f) => f.name.replace('Electricity: ', ''))
  return (
    <>
      <div class="head"><h2>Power</h2><span class="dim cut">{place() && all().some((g) => g.iso3 === theatre()) ? place() : 'Wherever a grid tells'}</span><span class="fill" /><Choice<By> label="Order" value={by()} onPick={setBy} options={[['size', 'Largest'], ['clean', 'Cleanest'], ['name', 'By name']]} /></div>
      <div class="scroll"><div class="page">
        <Show when={!live()}><p class="note">These figures stay live while the globe replays the past.</p></Show>
        <div class="quad">
          <div><span>Grids that tell</span><b>{present().length || '–'}<small>{present().length < all().length ? `of ${all().length}` : ''}</small></b></div>
          <div><span>Used right now, together</span><b><Live v={present().length ? gw(present().reduce((n, g) => n + size(g), 0)) : '–'} /><small>GW</small></b></div>
          <div><span>Made without coal, oil, gas</span><b>{share() === null ? '–' : `${num(share())}%`}</b></div>
          <div><span>Cleanest now</span><b>{ranked()[0]?.name ?? '–'}<small>{ranked()[0] ? `${num(lowCarbon(ranked()[0]))}%` : ''}</small></b></div>
        </div>
        <p class="swatches dim" style={{ 'font-size': '10px' }}><For each={SOURCES}>{(s) => <span><i style={{ background: s.ink }} />{s.name}</span>}</For></p>
        <Show when={theatre() && all().length && !all().some((g) => g.iso3 === theatre())}><p class="note">{countryName(theatre())} has no grid operator that publishes this for everyone, or GIOS has not found one. These are the others.</p></Show>
        <div class="grids"><Show when={told().length > 1}><div class="gridrow cap"><span /><span>made from</span><span>used, 24 h</span><span class="n">now</span><span class="n" title="Made without coal, oil and gas">clean</span></div><div class="gridrow all"><span title="All that tell from what they make it">{told().length} together</span><Bars v={every()} /><span /><span class="mono n"><Live v={gw(made())} /><small> GW</small></span><span class="mono n">{share() === null ? '–' : `${num(share())}%`}</span></div></Show><For each={rows()} fallback={<p class="empty">{asleep('power-gb', 'power-fr', 'power-de') ? 'No grid has answered lately.' : 'Asking the grids. The first answers come within a minute.'}</p>}>{(g) => <Row g={g} day={(day.latest?.[`power.${g.id}`] ?? []) as Pt[]} />}</For></div>
        <Show when={lead().length > 1}>
          <section>
            <h3>By source, in the {told().length} grids that tell all of it</h3>
            <table class="rows" style={{ 'margin-top': '3px' }}>
              <thead><tr><th style={{ width: '23%' }}>Source</th><th class="n fit">Together</th><th class="n fit">Share</th><th>Most of it in</th><th class="n fit" /><th>Leans on it most</th><th class="n fit" /></tr></thead>
              <tbody><For each={lead()}>{(x) => <tr><td class="cut"><i class="spot" style={{ background: x.s.ink }} />{x.s.name}</td><td class="n fit">{gw(x.all)} <small class="dim">GW</small></td><td class="n fit">{num((x.all / made()) * 100)}%</td><td class="cut">{x.most.g.name}</td><td class="n fit dim">{gw(x.most.mw)} GW</td><td class="cut">{x.leans.g.name}</td><td class="n fit dim">{num(x.leans.part * 100)}%</td></tr>}</For></tbody>
            </table>
          </section>
        </Show>
        <p class="note">Each operator publishes its own figures, some every five minutes and some once an hour, and each leaves out different things, such as small solar roofs. A grid also uses what its neighbours send, so what is made in a country is not exactly what comes out of its sockets.{off().length ? ` No answer lately from ${off().join(', ')}.` : ''}</p>
      </div></div>
    </>
  )
}

const Bars = (p: { v: number[] }) => {
  const sum = () => p.v.reduce((a, b) => a + b, 0)
  return <span class="bars mixbar"><For each={SOURCES}>{(s, i) => <Show when={p.v[i()] > 0}><i title={`${s.name}: ${num(p.v[i()])} MW, ${num((p.v[i()] / sum()) * 100)}%`} style={{ flex: p.v[i()], background: s.ink }} /></Show>}</For></span>
}

function Row(p: { g: PowerGrid; day: Pt[] }) {
  const on = () => grid() === p.g.id || (!grid() && theatre() === p.g.iso3)
  const low = () => lowCarbon(p.g)
  const v = createMemo(() => parts(p.g))
  return (
    <div classList={{ open: on() }}>
      <button class="gridrow" aria-expanded={on()} onClick={() => { setGrid(grid() === p.g.id ? '' : p.g.id); const at = PLACE[p.g.id]; if (grid() && at) lookAt(at[0], at[1], 0.7) }}>
        <span class="cut">{p.g.name}<Show when={now() - p.g.t > 5400}><small class={recent(p.g) ? 'dim' : 'l2'}> {span(now() - p.g.t)} old</small></Show><Show when={p.g.lack}><small class="dim" title={`The operator has not told the share of ${lacks(p.g)} yet`}>{now() - p.g.t > 5400 ? ',' : ''} {lacks(p.g)} ?</small></Show></span>
        <Show when={complete(p.g)} fallback={<span class="dim cut" style={{ 'font-size': '10px' }}>{v()[3] > 0 ? `Sun ${gw(v()[3])} GW. ` : ''}{p.g.note}</span>}>
          <Bars v={v()} />
        </Show>
        <span><Show when={p.day.length > 2}><Spark pts={p.day} width={72} height={15} gap={5400} /></Show></span>
        <span class="mono n"><Live v={gw(size(p.g))} /><small> GW</small></span>
        <span class="mono n">{low() === null ? <span class="dim">–</span> : `${num(low())}%`}</span>
      </button>
      <Show when={on()}><Detail g={p.g} /></Show>
    </div>
  )
}

function Detail(p: { g: PowerGrid }) {
  const v = createMemo(() => parts(p.g))
  const sum = () => v().reduce((a, b) => a + b, 0)
  const names = () => [`power.${p.g.id}`, `power.${p.g.id}.low`]
  const [past] = createResource(() => [p.g.id, Math.floor(beat() / 900)] as const, () => get<Series>(`/api/series?names=${names().join()}&from=${now() - 3 * 86400}&max=300`).catch(() => ({}) as Series))
  const line = (i: number) => (past.latest?.[names()[i]] ?? []) as Pt[]
  const store = () => p.g.mw.storage ?? 0
  return (
    <div class="griddetail">
      <div class="row dim" style={{ gap: '3px 14px', 'flex-wrap': 'wrap' }}>
        <span>{span(Math.max(0, now() - p.g.t))} old</span>
        <Show when={p.g.net !== undefined}><span>{Math.abs(p.g.net!) < 1 ? 'nothing goes over the border' : `${p.g.net! > 0 ? 'brings in' : 'sends out'} ${gw(Math.abs(p.g.net!))} GW`}</span></Show>
        <Show when={store()}><span>{store() > 0 ? `${gw(store())} GW from storage` : `${gw(-store())} GW into storage`}</span></Show>
        <Show when={p.g.co2}><span><b style={{ color: 'var(--ink)' }}>{num(p.g.co2)} g</b> CO₂ for each kWh</span></Show>
        <span><Out url={p.g.home}>{p.g.org}</Out></span>
      </div>
      <Show when={complete(p.g)}>
        <div class="spans" style={{ 'grid-template-columns': '150px minmax(0, 1fr) 62px 34px', 'margin-top': '4px' }}><For each={SOURCES}>{(s, i) => <Show when={v()[i()] > 0}><span class="cut"><i class="spot" style={{ background: s.ink }} />{s.name}</span><i><b style={{ width: `${(v()[i()] / Math.max(...v())) * 100}%`, background: s.ink }} /></i><span class="mono" style={{ 'text-align': 'right' }}>{num(v()[i()])} <small class="dim">MW</small></span><span class="mono dim" style={{ 'text-align': 'right' }}>{num((v()[i()] / sum()) * 100, v()[i()] / sum() < 0.01 ? 1 : 0)}%</span></Show>}</For></div>
      </Show>
      <Show when={p.g.note && complete(p.g)}><p class="note">{p.g.note}</p></Show>
      <Show when={p.g.lack}><p class="note">The operator has published nothing about {lacks(p.g)} for a while, so nobody can tell its share now.</p></Show>
      <Show when={line(0).length > 3}>
        <div class="two" style={{ 'margin-top': '5px' }}>
          <TimeChart title={p.g.load ? 'Used' : 'Made'} unit="GW" height={70} from={Math.max(now() - 3 * 86400, line(0)[0][0])} to={now()} tracks={[{ name: 'GW', pts: line(0).map(([t, x]): Pt => [t, x / 1000]), area: true }]} />
          <Show when={line(1).length > 3}><TimeChart title="Without coal, oil and gas" unit="%" height={70} from={Math.max(now() - 3 * 86400, line(1)[0][0])} to={now()} tracks={[{ name: 'Share', pts: line(1) }]} /></Show>
        </div>
      </Show>
    </div>
  )
}
