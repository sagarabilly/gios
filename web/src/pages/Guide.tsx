import { createMemo, createResource, createSignal, For, Show } from 'solid-js'
import type { Advice, Guide as Local, Phone, Uprooted } from '../lib/types'
import { ADVICE, adviceLevel, fromUS, numbersOf, UK_ALERTS } from '../lib/facts'
import { isoDay, num, the, utcDay } from '../lib/fmt'
import { homeIso } from '../lib/home'
import { boot, chooseTheatre, countryName, data, get, now, safety, theatre } from '../state'
import { Choice, Key, Out } from '../ui/bits'
import { Steps } from '../ui/safe'

const CORE = [['any', 'Any emergency'], ['police', 'Police'], ['ambulance', 'Ambulance'], ['fire', 'Fire']] as const
const plain = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
const first = (l?: Phone[]) => l?.map((x) => x.n).join(' or ')

/** Whom to call and what to know, for every country. */
export function Guide() {
  return <Show when={theatre()} keyed fallback={<Directory />}>{(iso) => <One iso={iso} />}</Show>
}

type Sort = 'name' | 'level'
function Directory() {
  const [q, setQ] = createSignal('')
  const [sort, setSort] = createSignal<Sort>('name')
  const advice = data<Record<string, Advice>>('advice')
  const rows = createMemo(() => {
    const words = plain(q()).split(/\s+/).filter(Boolean)
    const all = Object.entries(boot()?.countries ?? {}).map(([iso, name]) => ({ iso, name, n: safety()?.countries[iso], a: advice()?.[iso] }))
      .filter((r) => (r.n || r.a) && words.every((w) => `${plain(r.name)} ${r.iso.toLowerCase()} ${numbersOf(r.n).toLowerCase()}`.includes(w)))
    return all.sort((a, b) => (sort() === 'level' ? (b.a?.level ?? 0) - (a.a?.level ?? 0) : 0) || a.name.localeCompare(b.name))
  })
  const levels = createMemo(() => [1, 2, 3, 4].map((l) => Object.values(advice() ?? {}).filter((a) => a.level === l).length))
  const home = () => homeIso()
  return (
    <>
      <div class="head"><h2>Safety</h2><span class="dim cut">whom to call, in {rows().filter((r) => numbersOf(r.n)).length} countries and territories</span><span class="fill" /><Choice<Sort> label="Sort" value={sort()} onPick={setSort} options={[['name', 'A to Z'], ['level', 'By advice']]} /></div>
      <div class="row" style={{ padding: '7px 11px', 'border-bottom': '1px solid var(--line)' }}>
        <input class="field fill" type="text" placeholder="Find a country or a number" aria-label="Find a country or a number" spellcheck={false} value={q()} onInput={(e) => setQ(e.currentTarget.value)} />
        <Show when={home()}>{(iso) => <Key onPress={() => chooseTheatre(iso())}>{countryName(iso())}</Key>}</Show>
      </div>
      <div class="scroll">
        <table class="rows">
          <thead><tr><th>Country</th><th class="n fit">Any</th><th class="n fit">Police</th><th class="n fit">Ambulance</th><th class="n fit">Fire</th><th style={{ width: '27%' }}>US travel advice</th></tr></thead>
          <tbody><For each={rows()} fallback={<tr><td colspan="6" class="dim all">{safety() ? 'No country matches.' : 'Loading the numbers.'}</td></tr>}>{(r) => (
            <tr class="go" onClick={() => chooseTheatre(r.iso)}>
              <td class="cut"><button class="pick">{r.name}</button></td>
              <For each={CORE}>{([k]) => <td class="n fit" title={r.n?.core[k]?.map((x) => x.n).join(', ')}>{r.n?.core[k]?.[0]?.n ?? <span class="dim">·</span>}</td>}</For>
              <td class="cut"><Show when={fromUS(r.a)}>{(a) => <span class="row" style={{ gap: '6px' }}><Steps level={a().level} /><span class={`cut l${adviceLevel(a().level)}`} style={{ 'font-size': '10px' }}>{ADVICE[a().level]}</span></span>}</Show></td>
            </tr>
          )}</For></tbody>
        </table>
        <div class="page">
          <Show when={levels()[0]}><p class="note">The US State Department rates {levels()[0]} countries at level 1, {levels()[1]} at 2, {levels()[2]} at 3 and {levels()[3]} at 4, “do not travel”. The levels are written for US citizens.</p></Show>
          <p class="note">In many countries 112 also works from a mobile phone and reaches the local service, but not everywhere. Numbers come from <Out url="https://www.gov.uk/foreign-travel-advice">GOV.UK travel advice</Out>, the <Out url="https://www.itu.int/net/itu-t/inrdb/e129_important_numbers.aspx">ITU’s national tables</Out>, <Out url="https://www.wikidata.org/wiki/Property:P2852">Wikidata</Out> and national authorities, checked {safety()?.checked}. They can change. Open a country to see which list says what.</p>
        </div>
      </div>
    </>
  )
}

function One(p: { iso: string }) {
  const n = () => safety()?.countries[p.iso]
  const src = (id: string) => safety()?.sources[id]
  const advice = data<Record<string, Advice>>('advice')
  const moved = data<Record<string, Uprooted>>('displaced')
  const [g] = createResource(() => p.iso, (iso) => get<Local>(`/api/guide/${iso}`).catch(() => null))
  const a = () => advice()?.[p.iso]
  const today = () => isoDay(now())
  const next = createMemo(() => (g.latest?.holidays ?? []).filter((h) => h.date >= today()).slice(0, 9))
  const when = (d: string) => Date.parse(`${d}T00:00Z`) / 1000
  const lists = (l: string[]) => l.map((id) => src(id)?.name.split(/[,(]/)[0].trim() ?? id)
  const used = createMemo(() => [...new Set([...CORE.flatMap(([k]) => n()?.core[k]?.flatMap((x) => x.by) ?? []), ...(n()?.more ?? []).map((x) => x.src), ...(n()?.differ ?? []).map((x) => x.src)])].filter((id) => src(id)))
  return (
    <>
      <div class="head"><h2>Safety in {the(countryName(p.iso))}</h2><span class="fill" /><Key onPress={() => chooseTheatre(null)}>All countries</Key></div>
      <div class="scroll"><div class="page">
        <Show when={safety()} fallback={<p class="empty">Loading the numbers.</p>}>
          <Show when={n() && CORE.some(([k]) => n()!.core[k])} fallback={<p class="note">No list GIOS knows gives a number for {the(countryName(p.iso))}. {n()?.notes?.join(' ')} Ask locally, or your embassy.</p>}>
            <section>
              <div class="dials"><For each={CORE.filter(([k]) => n()!.core[k])}>{([k, name]) => (
                <div class="dial">
                  <span>{name}</span><b>{first(n()!.core[k]!.slice(0, 1))}</b>
                  <For each={n()!.core[k]!}>{(x, i) => <small>{i() ? <b style={{ font: '700 12px var(--num)', color: 'var(--ink)' }}>{x.n} </b> : ''}{lists(x.by).join(', ')}</small>}</For>
                </div>
              )}</For></div>
              <For each={n()!.notes}>{(t) => <p class="l2" style={{ 'margin-top': '6px' }}>{t}</p>}</For>
              <p class="note" style={{ 'margin-top': '6px' }}>Each number stands with the lists that name it. Checked {safety()!.checked}.</p>
            </section>
          </Show>
          <Show when={n()?.more?.length || n()?.differ?.length}>
            <div class="two">
              <Show when={n()?.more?.length}><section>
                <h3>Other lines</h3>
                <table class="rows" style={{ 'margin-top': '2px' }}><tbody><For each={n()!.more}>{(x) => <tr><td class="fit mono" style={{ color: 'var(--ink)' }}>{x.n}</td><td class="all dim" title={src(x.src)?.name}>{x.for}</td></tr>}</For></tbody></table>
              </section></Show>
              <Show when={n()?.differ?.length}><section>
                <h3>Another list says</h3>
                <table class="rows" style={{ 'margin-top': '2px' }}><tbody><For each={n()!.differ}>{(x) => <tr><td class="fit mono">{x.n}</td><td class="all dim">{x.for}. {src(x.src)?.name.split(' ')[0]}{x.year ? `, ${x.year}` : ''}</td></tr>}</For></tbody></table>
                <p class="note" style={{ 'margin-top': '3px' }}>The lists do not agree here. These may be older or additional numbers.</p>
              </section></Show>
            </div>
          </Show>
          <Show when={used().length}><p class="note">Lists used: <For each={used()}>{(id, i) => <>{i() ? ', ' : ''}<Out url={src(id)!.url}>{src(id)!.name}</Out></>}</For>.</p></Show>
        </Show>

        <div class="two">
          <section>
            <h3>Travel advice, United States</h3>
            <Show when={fromUS(a())} fallback={<p class="note">{advice() ? 'None published for this place.' : 'Not received yet.'}</p>}>{(x) => (
              <>
                <div class="row" style={{ 'margin-top': '4px' }}><Steps level={x().level} /><b class={`l${adviceLevel(x().level)}`}>Level {x().level}: {ADVICE[x().level]}</b></div>
                <p class="note" style={{ 'margin-top': '4px' }}>{x().why?.slice(0, 420)}{(x().why?.length ?? 0) > 420 ? '…' : ''}</p>
                <p class="note"><Out url={x().url}>State Department</Out>, {utcDay(x().t, true)}</p>
              </>
            )}</Show>
          </section>
          <section>
            <h3>Travel advice, United Kingdom</h3>
            <Show when={g.latest?.uk} fallback={<p class="note">{g.loading ? 'Asking GOV.UK.' : a()?.ukwhat ? `${a()!.ukwhat} (${utcDay(a()!.ukt!, true)})` : g.latest?.missing.includes('uk') ? 'GOV.UK has not answered.' : 'None published for this place.'}</p>}>{(u) => (
              <>
                <Show when={u().alerts?.length} fallback={<p style={{ 'margin-top': '4px' }}>No general advice against travel</p>}><For each={u().alerts}>{(k) => <b class={k.startsWith('avoid_all_travel') ? 'l3' : 'l2'} style={{ display: 'block', 'margin-top': '4px' }}>{UK_ALERTS[k] ?? k.replaceAll('_', ' ')}</b>}</For></Show>
                <p class="note" style={{ 'margin-top': '4px' }}>{u().changed}</p>
                <Show when={u().lines?.length}><p class="note">Its emergency numbers today: {u().lines!.map((l) => l.replace(/[.\s]+$/, '')).join('. ')}.</p></Show>
                <p class="note"><Out url={`https://www.gov.uk/foreign-travel-advice/${u().slug}`}>GOV.UK</Out>, {utcDay(u().t, true)}</p>
              </>
            )}</Show>
          </section>
          <section>
            <h3>Next public holidays</h3>
            <Show when={next().length} fallback={<p class="note">{g.loading ? 'Loading.' : 'The open holiday calendar has none for this country, which does not mean there are none.'}</p>}>
              <table class="rows" style={{ 'margin-top': '2px' }}><tbody><For each={next()}>{(h) => <tr title={h.local}><td class="fit mono dim">{utcDay(when(h.date))}</td><td class="cut">{h.name}{h.parts ? <span class="dim">, in parts</span> : ''}</td><td class="n fit dim">{h.date === today() ? 'today' : `${Math.round((when(h.date) - when(today())) / 86400)} d`}</td></tr>}</For></tbody></table>
            </Show>
          </section>
          <Show when={moved()?.[p.iso]}>{(m) => (
            <section>
              <h3>People forced to flee, {m().year}</h3>
              <table class="rows" style={{ 'margin-top': '2px' }}><tbody>
                <For each={([['Fled this country, refugees', m().fled], ['Fled this country, asylum pending', m().fledAsk], ['Displaced inside the country', m().idp], ['Refugees sheltered here', m().ref], ['Asylum seekers here', m().asy]] as [string, number][]).filter(([, v]) => v > 0)} fallback={<tr><td class="dim">None recorded.</td></tr>}>{([k, v]) => <tr><td class="cut dim">{k}</td><td class="n fit">{num(v)}</td></tr>}</For>
              </tbody></table>
              <p class="note" style={{ 'margin-top': '3px' }}><Out url="https://www.unhcr.org/refugee-statistics">UNHCR</Out>, counted at the end or middle of the year.</p>
            </section>
          )}</Show>
        </div>
        <p class="note">GIOS is not an emergency service. These pages are kept as current as their sources, and no more.</p>
      </div></div>
    </>
  )
}
