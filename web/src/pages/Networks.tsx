import { createMemo, createSignal, For, Show } from 'solid-js'
import type { Ev, Kev } from '../lib/types'
import { ago, measure, plural, span, the, utcDay } from '../lib/fmt'
import { asleep, beat, blind, chooseEvent, countryName, data, events, feeds, inScope, none, now, place, rev, selected, stale } from '../state'
import { BarChart } from '../ui/chart'
import { Out } from '../ui/bits'
import { ailing, byTrouble, SAYS, services } from '../lib/services'

/** The health of the internet: whole countries going dark, and flaws that attackers are using. */
export function Networks() {
  const outages = createMemo(() => {
    rev()
    return [...events.values()].filter((e) => e.kind === 'outage' && inScope(e) && (e.open || Math.max(e.t0, e.t1) > beat() - 7 * 86400)).sort((a, b) => Number(!!b.open) - Number(!!a.open) || b.level - a.level || b.t0 - a.t0)
  })
  const set = createMemo(() => feeds.find((f) => f.id === 'ioda')?.note)
  const open = () => outages().filter((e) => e.open)
  const kev = data<Kev>('kev')
  const [q, setQ] = createSignal('')
  const flaws = createMemo(() => (kev()?.latest ?? []).filter((k) => q().toLowerCase().split(/\s+/).every((w) => `${k.cve} ${k.what} ${k.name}`.toLowerCase().includes(w))))
  const [at, setAt] = createSignal<string | null>(null)
  const since = (d: number) => kev()?.latest.filter((k) => k.t > beat() - d * 86400).length ?? 0
  return (
    <>
      <div class="head"><h2>Networks</h2><span class="dim cut">{place() || 'Worldwide'}</span><span class="fill" /></div>
      <div class="scroll"><div class="page">
        <div class="quad">
          <div><span>Countries disrupted now</span><b class={open().some((e) => e.level >= 2) ? 'l2' : ''}>{blind().has('outage') ? '–' : new Set(open().map((e) => e.iso3)).size}</b></div>
          <div><span>Disruptions, 7 days</span><b>{blind().has('outage') ? '–' : outages().length}</b></div>
          <div><span>Flaws exploited, 7 days</span><b>{kev() ? since(7) : '–'}</b></div>
          <div><span>Online services in trouble</span><b class={!asleep('services') && ailing().some((s) => s.state !== 'minor') ? 'l2' : ''}>{services() && !asleep('services') ? ailing().length : '–'}<small>{services() ? `of ${services()!.length}` : ''}</small></b></div>
        </div>
        <section>
          <h3>Internet disruptions, 7 days</h3>
          <table class="rows" style={{ 'margin-top': '2px' }}>
            <thead><tr><th>Country</th><th class="n fit">Drop</th><th>Measured by IODA</th><th class="n fit">Lasted</th><th class="n fit">Began</th></tr></thead>
            <tbody><For each={outages().slice(0, 24)} fallback={<tr><td colspan="5" class="dim all">{none(`None ${place() ? `in ${the(place())}` : 'on record'}.`, 'outage')}</td></tr>}>{(e: Ev) => (
              <tr class="go" aria-selected={selected() === e.id} onClick={() => chooseEvent(e.id)}>
                <td class="cut"><button class={`l${Math.max(1, e.level)}`}>{countryName(e.iso3)}</button></td><td class="n fit">{measure(e)}</td><td class="cut dim">{e.why?.replace(/^.*, s/, 'S')}</td><td class="n fit">{e.open ? 'ongoing' : span(e.t1 - e.t0)}</td><td class="n fit dim">{ago(e.t0, now())}</td>
              </tr>
            )}</For></tbody>
          </table>
          <p class="note" style={{ 'margin-top': '5px' }}>{set()} A drop that lasts for weeks is often a change in how the networks are run, so it stays an advisory. From <Out url="https://ioda.inetintel.cc.gatech.edu/">IODA</Out>, Georgia Tech.</p>
        </section>
        <Online />
        <Show when={kev()} fallback={<p class="note">{asleep('kev') ? 'The list of exploited flaws has not arrived lately.' : 'The list of exploited flaws has not arrived yet.'}</p>}>{(k) => (
          <>
            <BarChart title="Software flaws newly found in use by attackers, by month" height={84} bars={k().months.map((m) => ({ name: utcDay(m.t, true).replace(/^\d+ /, ''), label: new Date(m.t * 1000).getUTCMonth() ? utcDay(m.t).split(' ')[1] : String(new Date(m.t * 1000).getUTCFullYear()), v: m.n }))} read={`${k().months.at(-1)?.n ?? 0} this month`} />
            <section>
              <div class="row"><h3>Latest flaws in use by attackers</h3><span class="fill" /><input class="field" style={{ width: '190px' }} type="text" placeholder="Find: Cisco, Windows, CVE" aria-label="Find a flaw" spellcheck={false} value={q()} onInput={(e) => setQ(e.currentTarget.value.trimStart())} /></div>
              <table class="rows" style={{ 'margin-top': '4px' }}>
                <thead><tr><th class="fit">Added</th><th class="fit">Number</th><th>Product</th><th style={{ width: '46%' }}>Flaw</th></tr></thead>
                <tbody><For each={flaws().slice(0, 60)} fallback={<tr><td colspan="4" class="dim all">None of the latest {k().latest.length} matches.</td></tr>}>{(f) => (
                  <>
                    <tr class="go" aria-expanded={at() === f.cve} onClick={() => setAt(at() === f.cve ? null : f.cve)}><td class="fit mono dim">{utcDay(f.t)}</td><td class="fit code" style={{ color: 'var(--cyan)' }}>{f.cve}</td><td class="cut">{f.what}</td><td class="cut dim">{f.name.replace(f.what, '').replace(/ Vulnerability$/, '').trim()}{f.ransom ? <span class="l2"> ransomware</span> : ''}</td></tr>
                    <Show when={at() === f.cve}><tr><td colspan="4" class="all" style={{ background: 'var(--raise)', padding: '6px 9px 8px' }}><p>{f.about}</p><p class="note" style={{ 'margin-top': '3px' }}>{f.ransom ? 'Known to be used by ransomware gangs. ' : ''}<Out url={`https://nvd.nist.gov/vuln/detail/${f.cve}`}>Details at the US National Vulnerability Database</Out></p></td></tr></Show>
                  </>
                )}</For></tbody>
              </table>
              <p class="note" style={{ 'margin-top': '5px' }}>The US agency <Out url="https://www.cisa.gov/known-exploited-vulnerabilities-catalog">CISA</Out> lists a flaw once there is evidence that attackers use it. If you run one of these products, install its update. The list holds {plural(k().total, 'flaw')}, and here are the latest {k().latest.length}.</p>
            </section>
          </>
        )}</Show>
      </div></div>
    </>
  )
}

/** Clouds and services that much else runs on, by their own word. */
function Online() {
  const [at, setAt] = createSignal<string | null>(null)
  return (
    <section>
      <div class="row"><h3>Online services, by their own word</h3><Show when={stale('services')}><span class="l2">{stale('services')} ago</span></Show></div>
      <Show when={services()?.length} fallback={<p class="note" style={{ 'margin-top': '3px' }}>{asleep('services') ? 'Their status pages have not answered lately.' : 'Asking their status pages.'}</p>}>
        <table class="rows" style={{ 'margin-top': '2px' }}>
          <thead><tr><th>Service</th><th class="fit">State</th><th style={{ width: '50%' }}>What its makers say</th><th class="n fit">Since</th></tr></thead>
          <tbody><For each={byTrouble()}>{(s) => (
            <>
              <tr class="go" aria-expanded={at() === s.id} onClick={() => setAt(at() === s.id ? null : s.id)}><td class="cut"><button class="pick">{s.name}</button> <span class="dim">{s.about}</span></td><td class={`fit ${stale('services') ? 'dim' : SAYS[s.state][1]}`}>{SAYS[s.state][0]}</td><td class="cut dim">{s.open?.[0] ?? s.text}</td><td class="n fit dim">{s.since && s.open?.length ? ago(s.since, now()) : ''}</td></tr>
              <Show when={at() === s.id}><tr><td colspan="4" class="all" style={{ background: 'var(--raise)', padding: '6px 9px 8px' }}>
                <p>{s.about}. {s.text}{/[.!?]$/.test(s.text) ? '' : '.'}</p>
                <Show when={s.open?.length}><ul style={{ 'margin-top': '3px' }}><For each={s.open}>{(o) => <li>{o}</li>}</For></ul></Show>
                <p class="note" style={{ 'margin-top': '3px' }}><Out url={s.home}>Its status page</Out></p>
              </td></tr></Show>
            </>
          )}</For></tbody>
        </table>
        <p class="note" style={{ 'margin-top': '5px' }}>Makers of a service often take a while to admit a fault, so all well here is their word and not a measurement.</p>
      </Show>
    </section>
  )
}
