import { createMemo, createSignal, For, Show } from 'solid-js'
import type { Election } from '../lib/types'
import { GOVERNMENT } from '../lib/facts'
import { num, plural, utcDay } from '../lib/fmt'
import { atTheTop, dayAt, due, EDITION, elections, leaders, nations, regime, REGIME_ABOUT, REGIMES, tenure, wikipedia, leader } from '../lib/nations'
import { pen } from '../lib/theme'
import { chooseTheatre, countryName, living, absent, now, theatre } from '../state'
import { Choice, Out } from '../ui/bits'
import { Land, Line, Ranks, Standings, Title } from '../ui/nation'

/** Who governs, how they came to, and who sits in parliament. */
export function Politics() {
  return (
    <>
      <Title name="Politics" />
      <div class="scroll"><div class="page"><Show when={theatre()} keyed fallback={<World />}>{(iso) => <Country iso={iso} />}</Show></div></div>
    </>
  )
}

/** The seats of a chamber as one bar, with the parties named below it. */
export function Seats(p: { e: Election; few?: boolean }) {
  const top = () => p.e.by!.slice(0, p.few ? 3 : 7)
  const total = () => Math.max(p.e.seats ?? 0, p.e.by!.reduce((a, x) => a + x.n, 0))
  const rest = () => total() - top().reduce((a, x) => a + x.n, 0)
  const all = () => [...top().map((x, i) => ({ ...x, ink: pen.kinds[i] })), ...(rest() > 0 ? [{ p: 'Others and vacant', n: rest(), ink: pen.off }] : [])]
  return (
    <>
      <div class="bars mixbar" role="img" aria-label={all().map((x) => `${x.p} ${x.n}`).join(', ')}><For each={all()}>{(x) => <i style={{ flex: x.n, background: x.ink }} title={`${x.p}, ${x.n} of ${total()} seats`} />}</For></div>
      <div class="swatches seats"><For each={all()}>{(x) => <span><i style={{ background: x.ink }} />{x.p} <b class="mono">{x.n}</b></span>}</For></div>
    </>
  )
}

function World() {
  const count = createMemo(() => REGIMES.map((r) => Object.entries(living() ?? {}).filter(([k, c]) => k !== 'WLD' && c.words?.regime?.v === r).length))
  const chiefs = createMemo(() => Object.keys(leaders() ?? {}).flatMap((iso) => { const x = leader(iso); return x?.since ? [{ iso, x, t: dayAt(x.since) }] : [] }).sort((a, b) => b.t - a.t))
  const today = () => new Date(now() * 1000).toISOString().slice(0, 10)
  const [ahead, setAhead] = createSignal<number>(12)
  const next = createMemo(() => {
    const end = new Date((now() + ahead() * 30.44 * 86400) * 1000).toISOString().slice(0, 10)
    return (elections() ?? []).filter((e) => !e.named && e.next && e.next >= today() && e.next <= end).sort((a, b) => a.next!.localeCompare(b.next!) || countryName(a.iso3).localeCompare(countryName(b.iso3)))
  })
  return (
    <>
      <section>
        <h3>How the world is governed</h3>
        <div class="quad"><For each={REGIMES}>{(r, i) => <div title={REGIME_ABOUT[r]}><span><i class="spot" style={{ background: pen.around[[0, 1, 4, 5][i()]] }} />{r}</span><b>{count()[i()] || '–'}<small>countries</small></b></div>}</For></div>
        <p class="note">Judged by the V-Dem Institute of the University of Gothenburg with thousands of experts, by way of Our World in Data. Other institutes draw the lines a little differently.</p>
      </section>
      <div class="two even">
        <section>
          <h3>Newest in office</h3>
          <table class="rows"><tbody><For each={chiefs().slice(0, 12)} fallback={<tr><td class="dim">{absent('None.', 'leaders')}</td></tr>}>{(c) => (
            <tr class="go" title={`${c.x.role ?? ''}, since ${utcDay(c.t, true)}`} onClick={() => chooseTheatre(c.iso)}><td class="cut"><button>{countryName(c.iso)}</button></td><td class="cut">{c.x.name}</td><td class="n fit dim">{tenure(c.x.since!, now())}</td></tr>
          )}</For></tbody></table>
        </section>
        <section>
          <h3>Longest in office</h3>
          <table class="rows"><tbody><For each={chiefs().slice(-12).reverse()}>{(c) => (
            <tr class="go" title={`${c.x.role ?? ''}, since ${utcDay(c.t, true)}`} onClick={() => chooseTheatre(c.iso)}><td class="cut"><button>{countryName(c.iso)}</button></td><td class="cut">{c.x.name}</td><td class="n fit dim">{tenure(c.x.since!, now())}</td></tr>
          )}</For></tbody></table>
        </section>
      </div>
      <p class="note">The head of government in parliamentary systems, the head of state in the others. Only those whose first day is known: {chiefs().length} of {Object.keys(leaders() ?? {}).length} countries.</p>
      <section>
        <h3>Parliaments to be elected <Choice<number> label="How far ahead" value={ahead()} onPick={setAhead} options={[[6, '6 months'], [12, '1 year'], [24, '2 years']]} /></h3>
        <table class="rows">
          <thead><tr><th>Country</th><th>Chamber</th><th class="fit">Due</th></tr></thead>
          <tbody><For each={next().slice(0, 40)} fallback={<tr><td colspan="3" class="dim">{absent('None.', 'elections')}</td></tr>}>{(e) => <tr class="go" onClick={() => chooseTheatre(e.iso3)}><td class="cut"><button>{countryName(e.iso3)}</button></td><td class="cut">{e.chamber}</td><td class="fit">{due(e.next!)}</td></tr>}</For></tbody>
        </table>
        <p class="note">Reckoned by the Inter-Parliamentary Union from the length of the terms. Elections may be called earlier or put off.</p>
      </section>
      <section>
        <h3>Latest elections to parliaments</h3>
        <For each={(elections() ?? []).filter((e) => e.by?.length).slice(0, 10)} fallback={<p class="note">{absent('None.', 'elections')}</p>}>{(e) => (
          <div class="ballot"><div class="kv"><span><Land iso={e.iso3} /> <span class="dim">{e.chamber}</span></span><span>{e.turnout ? `${num(e.turnout)}% voted, ` : ''}{utcDay(dayAt(e.day), true)}</span></div><Seats e={e} few /></div>
        )}</For>
      </section>
      <Ranks facts={GOVERNMENT} start="libdem" />
    </>
  )
}

function Country(p: { iso: string }) {
  const h = () => leaders()?.[p.iso], n = () => nations()?.[p.iso], r = () => regime(p.iso)
  const chambers = createMemo(() => (elections() ?? []).filter((e) => e.iso3 === p.iso).sort((a, b) => Number(a.upper ?? false) - Number(b.upper ?? false)))
  return (
    <>
      <section>
        <h3>Who leads {countryName(p.iso)}</h3>
        <div class="heads"><For each={atTheTop(h())} fallback={<p class="note">{absent('Nobody is listed.', 'leaders')}</p>}>{(x) => (
          <div>
            <span class="dim cut" title={x.role}>{x.role || 'Member'}</span>
            <b><Out url={wikipedia(x.page)}>{x.name}</Out></b>
            <Show when={x.party}><span class="dim cut" title={x.party}>{x.party}</span></Show>
            <span class="mono">{x.since ? `since ${utcDay(dayAt(x.since), true)}, ${tenure(x.since, now())}` : ''}</span>
          </div>
        )}</For></div>
        <Show when={h()?.other?.length}><p class="note l2">Sources differ: Wikidata still names {h()!.other!.join(' and ')}.</p></Show>
        <p class="note">Names from Wikipedia’s list of current leaders, days and parties from Wikidata and the World Factbook. Volunteers keep the first two, so a change of government may take hours to appear.</p>
      </section>
      <section>
        <h3>How it is governed</h3>
        <Show when={r()}>{(x) => <p style={{ margin: '3px 0 5px' }}><b>{x().v}</b> <span class="dim">by the measure of V-Dem for {x().y}. {REGIME_ABOUT[x().v]}.</span></p>}</Show>
        <dl class="pairs">
          <Line k="Full name" v={n()?.formal} /><Line k="Form" v={n()?.form} /><Line k="Capital" v={n()?.capital} /><Line k="Since" v={n()?.since} /><Line k="Constitution" v={n()?.constitution} /><Line k="Law" v={n()?.law} /><Line k="Who may vote" v={n()?.votes} />
          <Line k="How they are chosen" v={n()?.chosen} /><Line k="Next choice of leader" v={n()?.nextHead} />
        </dl>
        <p class="note">World Factbook, last edition, {EDITION}.</p>
      </section>
      <section>
        <h3>Parliament</h3>
        <For each={chambers()} fallback={<p class="note">{absent('The Inter-Parliamentary Union lists no elected parliament.', 'elections')}</p>}>{(e) => (
          <div class="ballot">
            <div class="kv"><span><b>{e.chamber || 'Parliament'}</b></span><span>{e.named ? 'appointed' : 'elected'} {utcDay(dayAt(e.day), true)}{e.early ? ', early' : ''}</span></div>
            <Show when={e.by?.length} fallback={<p class="note">{e.named ? 'Its members are appointed. The people do not vote for them.' : 'How the seats are shared is not told.'}</p>}><Seats e={e} /></Show>
            <div class="dim">{[e.seats && `${plural(e.seats, 'seat')}${e.part ? ' of this chamber were at stake' : ''}`, e.turnout && `${num(e.turnout, 1)}% voted`, e.women && `${num(e.women, 1)}% of members are women`, e.next && `next ${e.named ? 'term ' : ''}${due(e.next)}`].filter(Boolean).join(', ')}</div>
            <Show when={e.about}><p class="note">{e.about}</p></Show>
          </div>
        )}</For>
        <p class="note">Results as reported to the Inter-Parliamentary Union for the latest election. Seats that changed hands since are not counted.</p>
        <Show when={n()?.parties}><details><summary>All parties named by the Factbook</summary><p class="note">{n()!.parties}</p></details></Show>
      </section>
      <Standings iso={p.iso} facts={GOVERNMENT} name="In figures" />
    </>
  )
}
