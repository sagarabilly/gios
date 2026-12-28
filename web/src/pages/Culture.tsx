import { createMemo, createSignal, For, Show } from 'solid-js'
import type { Site } from '../lib/types'
import { BELIEFS } from '../lib/facts'
import { num, short } from '../lib/fmt'
import { EDITION, FAITHS, faith, heritage, LISTS, nations, SITE_KIND } from '../lib/nations'
import { chosenSite, setChosenSite } from '../lib/chosen'
import { countryName, living, absent, stats, theatre } from '../state'
import { Choice, Out } from '../ui/bits'
import { Bars, Line, Makeup, Ranks, Standings, Title } from '../ui/nation'
import { lookAt } from '../ui/Scope'

/** Peoples, languages, religions and what they have handed down. */
export function Culture() {
  return (
    <>
      <Title name="Culture" />
      <div class="scroll"><div class="page"><Show when={theatre()} keyed fallback={<World />}>{(iso) => <Country iso={iso} />}</Show></div></div>
    </>
  )
}

function World() {
  const pop = () => Object.values(stats() ?? {}).reduce((a, s) => a + (s.facts.pop?.v ?? 0), 0)
  const rows = createMemo(() => { const w = living()?.WLD?.facts; return w ? FAITHS.flatMap(([k, name]) => (w[k] ? [[name, w[k].v, `About ${short((w[k].v / 100) * pop())} people`] as const] : [])).sort((a, b) => b[1] - a[1]) : [] })
  const most = createMemo(() => { const m = new Map<string, number>(); for (const [k, c] of Object.entries(living() ?? {})) if (k !== 'WLD' && c.words?.faith) m.set(c.words.faith.v, (m.get(c.words.faith.v) ?? 0) + 1); return [...m].sort((a, b) => b[1] - a[1]) })
  return (
    <>
      <div class="two even">
        <section><h3>Religions of the world, 2020</h3><Bars rows={rows()} /><p class="note">Share of all people, counted by the Pew Research Center from censuses and surveys.</p></section>
        <section><h3>Largest group in each country</h3><Bars rows={most().map(([n, v]) => [n === 'Religiously Unaffiliated' ? 'No religion' : n === 'Other Religions' ? 'Other religions' : n, v] as const)} fmt={(v) => num(v)} /><p class="note">Number of countries. The globe is painted by it.</p></section>
      </div>
      <Sites />
      <Customs />
      <Ranks facts={BELIEFS} start="devout" rows={8} />
    </>
  )
}

/** UNESCO's World Heritage, of the world or of one country. */
function Sites(p: { iso?: string }) {
  const [which, setWhich] = createSignal<'new' | 'danger' | 'n'>('new')
  const own = createMemo(() => (heritage()?.sites ?? []).filter((s) => !p.iso || s.iso3.includes(p.iso)))
  const list = createMemo(() => (p.iso ? own() : own().filter((s) => (which() === 'danger' ? s.danger : which() === 'n' ? s.kind !== 'c' : true)).slice(0, which() === 'danger' ? 80 : 24)))
  const open = (s: Site) => { setChosenSite(chosenSite() === s.id ? null : s.id); if (chosenSite()) lookAt(s.lat, s.lon, 0.35) }
  return (
    <section>
      <h3>World Heritage{own().length ? `, ${num(own().length)} places` : ''}<Show when={!p.iso}> <Choice label="Which places" value={which()} onPick={setWhich} options={[['new', 'Newest'], ['danger', `In danger, ${own().filter((s) => s.danger).length}`], ['n', 'Nature']] as const} /></Show></h3>
      <table class="rows">
        <tbody><For each={list()} fallback={<tr><td class="dim">{absent('None is listed.', 'heritage')}</td></tr>}>{(s) => (
          <>
            <tr class="go" aria-selected={chosenSite() === s.id} title="Fly there" onClick={() => open(s)}><td class="cut"><button>{s.name}</button></td><Show when={!p.iso}><td class="cut dim" style={{ width: '26%' }}>{s.iso3.map(countryName).join(', ')}</td></Show><td class="fit dim">{s.danger ? <span class="l2">in danger</span> : SITE_KIND[s.kind]}</td><td class="n fit dim">{s.year}</td></tr>
            <Show when={chosenSite() === s.id}><tr><td class="all" colspan="4"><p class="note">{s.about} <Out url={`https://whc.unesco.org/en/list/${s.id}`}>UNESCO’s page</Out></p></td></tr></Show>
          </>
        )}</For></tbody>
      </table>
    </section>
  )
}

function Customs(p: { iso?: string }) {
  const [open, setOpen] = createSignal('')
  const own = createMemo(() => (heritage()?.customs ?? []).filter((s) => !p.iso || s.iso3.includes(p.iso)))
  return (
    <section>
      <h3>Living traditions{own().length ? `, ${num(own().length)} listed by UNESCO` : ''}</h3>
      <table class="rows">
        <tbody><For each={own().slice(0, p.iso ? 90 : 16)} fallback={<tr><td class="dim">{absent('None is listed.', 'heritage')}</td></tr>}>{(s) => (
          <>
            <tr class="go" aria-selected={open() === s.id} onClick={() => setOpen(open() === s.id ? '' : s.id)}><td class="cut"><button>{s.name}</button></td><Show when={!p.iso}><td class="cut dim" style={{ width: '26%' }}>{s.iso3.map(countryName).join(', ')}</td></Show><td class="fit"><Show when={s.list !== 'RL'}><span class={s.list === 'USL' ? 'l2' : 'dim'}>{s.list === 'USL' ? 'fading' : 'good practice'}</span></Show></td><td class="n fit dim">{s.year}</td></tr>
            <Show when={open() === s.id}><tr><td class="all" colspan="4"><p class="note">{LISTS[s.list] ?? 'Listed'}{s.iso3.length > 1 ? `, shared by ${s.iso3.map(countryName).join(', ')}` : ''}. {s.about}</p></td></tr></Show>
          </>
        )}</For></tbody>
      </table>
    </section>
  )
}

function Country(p: { iso: string }) {
  const n = () => nations()?.[p.iso], w = () => living()?.[p.iso]?.facts
  const pew = createMemo(() => FAITHS.flatMap(([k, name]) => (w()?.[k] ? [[name, w()![k].v] as const] : [])).sort((a, b) => b[1] - a[1]))
  return (
    <>
      <Show when={n()?.story}><section><h3>In short</h3><p class="prose">{n()!.story}</p></section></Show>
      <div class="two even">
        <Makeup name="Peoples" of={n()?.peoples} />
        <Makeup name="Languages" of={n()?.tongues} />
        <Makeup name="Religions" of={n()?.faiths} />
        <section><h3>Religions, 2020</h3><Show when={pew().length} fallback={<p class="note">No count is published.</p>}><Bars rows={pew()} max={100} /><p class="note">Pew Research Center, counted alike for every country{faith(p.iso) ? '' : '. No group is the largest'}.</p></Show></section>
      </div>
      <p class="note">Peoples, languages and religions without another source beside them are as the World Factbook listed them in {EDITION}, mostly from each country’s own census. Countries ask about origin in different ways, and some do not ask at all.</p>
      <Show when={n()}>{(x) => (
        <section>
          <h3>Symbols and days</h3>
          <dl class="pairs"><Line k="In its own words" v={x().own} /><Line k="People are called" v={x().demonym} /><Line k="National holiday" v={x().holiday} /><Line k="Symbols" v={x().symbols} /><Line k="Colours" v={x().colours} /><Line k="Anthem" v={x().anthem} /></dl>
        </section>
      )}</Show>
      <Sites iso={p.iso} />
      <Customs iso={p.iso} />
      <Standings iso={p.iso} facts={BELIEFS} name="What people say in surveys" />
    </>
  )
}
