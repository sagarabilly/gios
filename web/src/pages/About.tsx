import more from '../lib/credits.json'
import { createMemo, createResource, createSignal, For, Match, Show, Switch } from 'solid-js'
import { num, span, stamp } from '../lib/fmt'
import { PAGE } from '../lib/icons'
import { NEWS, REPO } from '../lib/project'
import { boot, analysis, events, feeds, get, liveFeeds, now, PAGES, rev, setPage, works } from '../state'
import { Logo } from '../ui/Bar'
import { Choice, Out } from '../ui/bits'

interface Facts { version: string; commit?: string; built?: number; modified?: boolean; go: string; system: string; began: number; db: number; tiles: number; layers: number; memory: number; parts: { name: string; version: string }[] | null }
type View = 'what' | 'limits' | 'build' | 'thanks'

/** What GIOS is, how to read it, and what it cannot do. */
export function About() {
  const [view, setView] = createSignal<View>('what')
  const [a] = createResource(() => get<Facts>('/api/about').catch(() => null))
  const working = () => liveFeeds().filter(works).length
  return (
    <>
      <div class="head"><h2>About</h2><span class="fill" /><Choice<View> label="Part" value={view()} onPick={setView} options={[['what', 'What it is'], ['limits', 'Limits and privacy'], ['build', 'Version'], ['thanks', 'Sources and thanks']]} /></div>
      <div class="scroll"><div class="page" style={{ gap: '14px' }}>
        <Switch>
          <Match when={view() === 'what'}>
            <div class="row" style={{ gap: '16px' }}><Logo size={62} /><div><div style={{ font: '700 25px/1.1 var(--text)', 'letter-spacing': '0.05em' }}>GIOS</div><div class="dim" style={{ 'font-size': '12px' }}>Global Intelligence Overseer System{a.latest ? `, version ${a.latest.version}` : ''}</div></div></div>
            <section class="prose">
              <p style={{ 'margin-top': 0 }}>GIOS watches the planet from one window: earthquakes, storms, fires, air, volcanoes, floods and the sun, and what people keep in motion: aircraft, ships, prices, currencies, electricity, networks and the news. It also knows what countries are like: who governs them, who lives there, and what they grow, make and sell. It reads {liveFeeds().length || 'dozens of'} public feeds, each at its own pace, puts what they say on one globe and one timeline, and keeps a record on this computer.</p>
              <p>Any place can be opened: click it on the globe, or press /. The ten countries with the most people and those of the G20, {(boot()?.theatres ?? []).filter((t) => !t.added).length || 23} in all, are on the list from the start, with the weather and the air of twelve cities each. Watch, beside the name of any other country, adds it with its own cities. Eight can be added.</p>
              <p>It also looks for links between events. That is easy to get wrong, because on a busy planet something always happens after something else. So every link is tested against chance, shown with the case for it and the case against it, and never called a cause. Prices and traffic take no part in this. They change every minute, so something would always seem to go with them.</p>
            </section>
            <div class="quad">
              <div><span>Events on record</span><b>{(rev(), num(events.size))}</b></div><div><span>Feeds working</span><b>{working()} of {liveFeeds().length}</b></div>
              <div><span>Links tested</span><b>{num(analysis()?.audit.tests)}</b></div><div><span>Set aside</span><b>{num(analysis()?.audit.rejected)}</b></div><div><span>Running for</span><b>{a.latest ? span(now() - a.latest.began) : '–'}</b></div>
            </div>
            <div class="two">
              <section><h3>What the colours mean</h3>
                <dl class="pairs" style={{ 'margin-top': '4px' }}><For each={[['White', 'ink', 'Measured or reported by a source'], ['Magenta', 'magenta', 'Calculated or forecast, by a model or by GIOS'], ['Cyan', 'cyan', 'Can be selected'], ['Green', 'green', 'Normal'], ['Amber', 'amber', 'Caution: be aware'], ['Red', 'red', 'Warning: serious now']]}>{([name, ink, about]) => <><dt style={{ color: `var(--${ink})` }}>{name}</dt><dd>{about}</dd></>}</For></dl>
                <h3 style={{ 'margin-top': '12px' }}>How links are graded</h3>
                <dl class="pairs" style={{ 'margin-top': '4px' }}>
                  <dt>Stated</dt><dd>The responsible agency itself links the two</dd><dt>Fits a process</dt><dd>Order, place and timing match a documented process, more often than chance would</dd><dt>In sequence</dt><dd>One came after the other, which alone means nothing</dd><dt>Chance</dt><dd>Tested and set aside</dd>
                </dl>
              </section>
              <section><h3>Pages and keys</h3>
                <dl class="pairs" style={{ 'margin-top': '4px', gap: '1px 9px' }}><For each={PAGES}>{(k) => <><dt class="mono" style={{ color: 'var(--ink)' }}>{PAGE[k].key.toUpperCase()}</dt><dd class="cut"><button class="pick" onClick={() => setPage(k)}>{PAGE[k].name}</button> <span class="dim">{PAGE[k].about}</span></dd></>}</For>
                  <dt class="mono" style={{ color: 'var(--ink)' }}>T</dt><dd>Change how GIOS looks</dd><dt class="mono" style={{ color: 'var(--ink)' }}>/</dt><dd>Go to any country, city, flight, ship, share or event</dd><dt class="mono" style={{ color: 'var(--ink)' }}>Esc</dt><dd>Step back out</dd><dt class="mono" style={{ color: 'var(--ink)' }}>+ −</dt><dd>With the arrows: turn and zoom the globe</dd>
                </dl>
              </section>
            </div>
          </Match>

          <Match when={view() === 'limits'}>
            <section class="prose"><h3>Not an emergency service</h3><p>Feeds can be late, wrong or missing, and agencies revise their numbers. When safety is at stake, follow your local authorities and call the number on the Safety page.</p></section>
            <section class="prose"><h3>What it cannot see</h3>
              <ul style={{ 'list-style': 'disc', 'padding-left': '18px', display: 'grid', gap: '4px', 'margin-top': '5px' }}>
                <li>Silence is not calm. When a feed stops answering, GIOS says so instead of showing zero.</li>
                <li>Countries differ in what they measure and share. Some send no weather warnings, few have public air sensors, and a quiet place on the map may simply be unobserved.</li>
                <li>Air quality and city weather come from models, and news events are labelled by software. Both can be wrong in places.</li>
                <li>Exchanges sell their live share prices. GIOS shows tokens that stand for a share and follow its price: closely while the exchange is open, loosely at night and at weekends. With a free Finnhub key of your own it shows US shares themselves. Nothing here is advice.</li>
                <li>Aircraft are those that volunteers receive. Their routes are looked up by call sign and can be out of date, and landing times are estimates, except on the boards that airports publish themselves.</li>
                <li>Ships are heard live only where a country shares them, which Finland and Norway do. Ports and straits are counted by the IMF about a week later.</li>
                <li>Figures about a country are averages, often from surveys that are some years old. They say nothing about any one person. GIOS shows the year and the source, and does not explain why countries differ.</li>
                <li>Kinds of government are the judgement of the researchers of V-Dem. Names of leaders come from lists that volunteers keep. Profiles of countries stop at January 2026, when the World Factbook closed.</li>
                <li>The size of most works is estimated from satellite pictures by Climate TRACE. Car plants, chip plants and shipyards come from Wikidata, where many are missing.</li>
                <li>Free sources have limits, and some data arrives days late.</li>
                <li>Passing a test is not proof. A link that beats chance still says nothing about cause.</li>
              </ul>
            </section>
            <section class="prose"><h3>What leaves this computer</h3>
              <ul style={{ 'list-style': 'disc', 'padding-left': '18px', display: 'grid', gap: '4px', 'margin-top': '5px' }}>
                <li>GIOS has no account, no telemetry and no server of its own. Your settings and the record stay on this computer.</li>
                <li>The program fetches public data from a fixed list of hosts, shown under System, Traffic. Like any website, they see your internet address. The requests carry a generic name and nothing about you.</li>
                <li>Opening a city, an earthquake, a country’s guide, an airport, an aircraft or a price asks a source about just that.</li>
                <li>A free key that you enter is kept on this computer, in gios.cfg in the data folder, and sent only to the service it belongs to.</li>
                <li>Map tiles are fetched for the places you look at. A radio station is contacted only while you play it.</li>
                <li>The window itself can reach only this program. Links open in your browser, and unknown sites ask first.</li>
              </ul>
            </section>
            <section class="prose"><h3>For personal use, not for commercial use</h3><p>The code of GIOS is under the MIT licence, but the data belongs to its sources. Several of them, among them Open-Meteo, OpenSky, adsb.fi, CoinGecko, Finnhub and RainViewer, allow their free service only for personal, non-commercial purposes. So GIOS as it stands must not be sold, offered as a paid service or used by a business, and neither must a changed copy that asks the same sources.</p></section>
          </Match>

          <Match when={view() === 'build'}>
            <Show when={a.latest} fallback={<p class="dim">{a.loading ? 'Loading' : 'The program did not answer.'}</p>}>{(x) => (
              <>
                <dl class="pairs">
                  <dt>Version</dt><dd class="mono">{x().version}</dd>
                  <Show when={x().commit}><dt>Source state</dt><dd class="mono">{x().commit}{x().modified ? ', with changes' : ''}{x().built ? `, ${stamp(x().built!, true)}` : ''}</dd></Show>
                  <dt>Runs on</dt><dd class="mono">{x().system}, Go {x().go}</dd><dt>Running since</dt><dd class="mono">{stamp(x().began, true)}</dd>
                  <dt>Record on disk</dt><dd class="mono">{num(x().db / 1e6)} MB, map pictures {num(x().tiles / 1e6)} MB</dd><dt>Memory</dt><dd class="mono">{num(x().memory / 1e6)} MB</dd>
                  <Show when={REPO}><dt>Source code</dt><dd><Out url={REPO}>{REPO.replace('https://', '')}</Out>, <Out url={`${REPO}/issues`}>report something wrong</Out></dd></Show>
                  <dt>Licence</dt><dd>MIT for the code, not for the data. <a href="/licences.txt" target="_blank" rel="noopener">Licences of everything inside</a></dd>
                </dl>
                <section><h3>What each version brought</h3><dl class="pairs" style={{ 'margin-top': '4px' }}><For each={NEWS}>{([v, what]) => <><dt class="mono">{v}</dt><dd>{what}</dd></>}</For></dl></section>
                <section><h3>Built with</h3><p class="note" style={{ 'margin-top': '3px' }}>Go, SQLite, Solid, Three.js, satellite.js, Vite and the B612 typeface, which Airbus had drawn for cockpit screens. All open source.</p>
                  <table class="rows" style={{ 'margin-top': '5px' }}><tbody><For each={x().parts}>{(m) => <tr><td class="cut mono">{m.name}</td><td class="n fit dim">{m.version}</td></tr>}</For></tbody></table>
                </section>
              </>
            )}</Show>
          </Match>

          <Match when={view() === 'thanks'}><Thanks /></Match>
        </Switch>
      </div></div>
    </>
  )
}

function Thanks() {
  const list = createMemo(() => {
    const m = new Map<string, { org: string; terms: string; home: string; names: string[] }>()
    for (const f of feeds) {
      const k = f.org
      const x = m.get(k) ?? m.set(k, { org: f.org, terms: f.terms, home: f.home, names: [] }).get(k)!
      if (!x.names.includes(f.name)) x.names.push(f.name)
    }
    return [...m.values()].sort((a, b) => a.org.localeCompare(b.org))
  })
  return (
    <>
      <p class="prose">GIOS only gathers. The work is done by the agencies, universities, volunteers and newsrooms below, who give it away. Thank you.</p>
      <table class="rows">
        <thead><tr><th>From</th><th style={{ width: '38%' }}>What</th><th style={{ width: '27%' }}>Terms</th></tr></thead>
        <tbody>
          <For each={list()}>{(x) => <tr><td class="cut"><Out url={x.home}>{x.org}</Out></td><td class="cut dim" title={x.names.join(', ')}>{x.names.join(', ')}</td><td class="cut dim" title={x.terms}>{x.terms}</td></tr>}</For>
          <For each={more as [string, string, string, string][]}>{([org, what, terms, url]) => <tr><td class="cut"><Out url={url}>{org}</Out></td><td class="cut dim" title={what}>{what}</td><td class="cut dim">{terms}</td></tr>}</For>
        </tbody>
      </table>
      <p class="note">None of them has anything to do with GIOS or stands behind it.</p>
    </>
  )
}
