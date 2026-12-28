import { createMemo, createSignal, For, Show } from 'solid-js'
import { WORK } from '../lib/facts'
import { num, short } from '../lib/fmt'
import { chosenPlant, setChosenPlant, setTrade, trade } from '../lib/chosen'
import { capacity, EDITION, nations, plants, TRADES, tradeOf } from '../lib/nations'
import { pen } from '../lib/theme'
import { countryName, absent, theatre } from '../state'
import { Choice, sorted, Th, type Order } from '../ui/bits'
import { Line, Ranks, Standings, Title } from '../ui/nation'
import { lookAt } from '../ui/Scope'

/** Large works, factories and mines, and what industry means to a country. */
export function Industry() {
  const [by, sort] = createSignal<Order<'name' | 'land' | 'size' | 'co2'>>(['co2', -1])
  const [find, setFind] = createSignal('')
  const [most, setMost] = createSignal(40)
  const kinds = createMemo(() => { const p = plants(); return trade() === null ? (p?.kinds ?? []) : TRADES[trade()!].of })
  const [kind, setKind] = createSignal('')
  const rows = createMemo(() => {
    const p = plants()
    if (!p) return []
    const q = find().trim().toLowerCase(), one = kinds().includes(kind()) ? kind() : ''
    const l = p.name.map((_, i) => i).filter((i) => (!theatre() || p.iso3[i] === theatre()) && (one ? p.kinds[p.kind[i]] === one : kinds().includes(p.kinds[p.kind[i]])) && (!q || `${p.name[i]} ${p.owner[i]}`.toLowerCase().includes(q)))
    return sorted(l, (i) => ({ name: p.name[i], land: countryName(p.iso3[i]), size: p.cap[i] || null, co2: p.co2[i] || null })[by()[0]], by()[1])
  })
  const count = createMemo(() => { const p = plants(), m = TRADES.map(() => 0); if (p) for (let i = 0; i < p.name.length; i++) if (!theatre() || p.iso3[i] === theatre()) m[tradeOf(p.kinds[p.kind[i]])]++; return m })
  const n = () => (theatre() ? nations()?.[theatre()!] : undefined)
  const open = (i: number) => { const p = plants()!; setChosenPlant(chosenPlant() === i ? null : i); if (chosenPlant() !== null) lookAt(p.lat[i], p.lon[i], 0.12) }
  return (
    <>
      <Title name="Industry" />
      <div class="scroll"><div class="page">
        <section>
          <h3>Works, factories and mines{theatre() ? ` in ${countryName(theatre())}` : ''}</h3>
          <div class="quad six"><For each={TRADES}>{(t, i) => <button class="cellar" aria-pressed={trade() === i()} title={t.of.join(', ')} onClick={() => (setTrade(trade() === i() ? null : i()), setKind(''))}><span><i class="spot" style={{ background: pen.kinds[i()] }} />{t.name}</span><b>{num(count()[i()])}</b></button>}</For></div>
          <div class="tools">
            <Show when={trade() !== null && kinds().length > 1}><Choice<string> label="Kind" value={kind()} onPick={setKind} options={[['', 'All'], ...kinds().map((k) => [k, k] as const)]} /></Show>
            <input class="field" type="search" placeholder="Name or owner" aria-label="Find a works by name or owner" value={find()} onInput={(e) => setFind(e.currentTarget.value)} />
            <span class="dim">{num(rows().length)} found</span>
          </div>
          <table class="rows">
            <thead><tr><Th k="name" by={by()} onSort={sort} first={1}>Works</Th><Show when={!theatre()}><Th k="land" by={by()} onSort={sort} first={1}>Country</Th></Show><Th k="size" by={by()} onSort={sort} class="n fit">Can make</Th><Th k="co2" by={by()} onSort={sort} class="n fit" title="Tonnes of greenhouse gases in a year, counted as CO₂">CO₂, t/year</Th></tr></thead>
            <tbody><For each={rows().slice(0, most())} fallback={<tr><td colspan="4" class="dim">{absent('None is listed.', 'plants')}</td></tr>}>{(i) => { const p = plants()!; return (
              <>
                <tr class="go" aria-selected={chosenPlant() === i} title="Fly there" onClick={() => open(i)}><td class="cut"><button><i class="spot" style={{ background: pen.kinds[tradeOf(p.kinds[p.kind[i]])] }} />{p.name[i]}</button></td><Show when={!theatre()}><td class="cut dim" style={{ width: '20%' }}>{countryName(p.iso3[i])}</td></Show><td class="n fit">{capacity(p.kinds[p.kind[i]], p.cap[i]) || '–'}</td><td class="n fit">{p.co2[i] ? short(p.co2[i]) : '–'}</td></tr>
                <Show when={chosenPlant() === i}><tr><td class="all" colspan="4"><p class="note">{[p.kinds[p.kind[i]], countryName(p.iso3[i]), p.owner[i] && `owner ${p.owner[i]}`, p.how[i] && p.how[i] !== 'unknown' && p.how[i]].filter(Boolean).join(', ')}. On the satellite map its halls may be seen from near.</p></td></tr></Show>
              </>
            ) }}</For></tbody>
          </table>
          <Show when={rows().length > most()}><button class="pick" onClick={() => setMost(most() + 80)}>Show more</button></Show>
          <p class="note">From Climate TRACE, the largest of each kind by emissions in {plants()?.year ?? '–'}. Emissions and capacities are its estimates, made with satellites, not reports of the owners. Car, chip and ship works come from Wikidata, which knows only a part of them and no emissions.</p>
        </section>
        <Show when={theatre()} fallback={<Ranks facts={WORK} start="making" />}>{(iso) => (
          <>
            <Standings iso={iso()} facts={WORK} name="Industry in figures" />
            <Show when={n()?.industry || n()?.resources}><section><h3>As the World Factbook put it, {EDITION}</h3><dl class="pairs"><Line k="Industries" v={n()?.industry} /><Line k="In the ground" v={n()?.resources} /></dl></section></Show>
          </>
        )}</Show>
      </div></div>
    </>
  )
}
