import { createMemo, createResource, createSignal, For, Match, Show, Switch } from 'solid-js'
import { num, span, stamp } from '../lib/fmt'
import { PAGE } from '../lib/icons'
import { REPO } from '../lib/project'
import { analysis, events, feeds, get, now, PAGES, rev, setPage } from '../state'
import { Logo } from '../ui/Bar'
import { Choice, Out } from '../ui/bits'

interface Facts { version: string; commit?: string; built?: number; modified?: boolean; go: string; system: string; began: number; db: number; tiles: number; layers: number; memory: number; parts: { name: string; version: string }[] | null }
type View = 'what' | 'limits' | 'build' | 'thanks'

/** What GIOS is, how to read it, and what it cannot do. */
export function About() {
  const [view, setView] = createSignal<View>('what')
  const [a] = createResource(() => get<Facts>('/api/about').catch(() => null))
  const working = createMemo(() => feeds.filter((f) => f.every > 0 && (f.state === 'ok' || f.state === 'running')).length)
  return (
    <>
      <div class="head"><h2>About</h2><span class="fill" /><Choice<View> label="Part" value={view()} onPick={setView} options={[['what', 'What it is'], ['limits', 'Limits and privacy'], ['build', 'Version'], ['thanks', 'Sources and thanks']]} /></div>
      <div class="scroll"><div class="page" style={{ gap: '14px' }}>
        <Switch>
          <Match when={view() === 'what'}>
            <div class="row" style={{ gap: '16px' }}><Logo size={62} /><div><div style={{ font: '700 25px/1.1 var(--text)', 'letter-spacing': '0.05em' }}>GIOS</div><div class="dim" style={{ 'font-size': '12px' }}>Global Intelligence Overseer System{a.latest ? `, version ${a.latest.version}` : ''}</div></div></div>
            <section class="prose">
              <p style={{ 'margin-top': 0 }}>GIOS watches the planet from one window: earthquakes, storms, fires, air, volcanoes, floods, the sun, flights, networks, outbreaks and the news. It reads {feeds.filter((f) => f.every > 0).length || 'dozens of'} public sources on their own schedules, puts what they say on one globe and one timeline, and keeps a record on this computer.</p>
              <p>It also looks for links between events. That is easy to get wrong, because on a busy planet something always happens after something else. So every link is tested against chance, shown with the case for it and the case against it, and never called a cause.</p>
            </section>
            <div class="quad">
              <div><span>Events on record</span><b>{(rev(), num(events.size))}</b></div><div><span>Feeds working</span><b>{working()}</b></div>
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
                  <dt class="mono" style={{ color: 'var(--ink)' }}>/</dt><dd>Go to any country, city, airport, station or event</dd><dt class="mono" style={{ color: 'var(--ink)' }}>Esc</dt><dd>Step back out</dd><dt class="mono" style={{ color: 'var(--ink)' }}>+ −</dt><dd>With the arrows: turn and zoom the globe</dd>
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
                <li>Free sources have limits. Flights cover only what volunteers receive, and some data arrives days late.</li>
                <li>Passing a test is not proof. A link that beats chance still says nothing about cause.</li>
              </ul>
            </section>
            <section class="prose"><h3>What leaves this computer</h3>
              <ul style={{ 'list-style': 'disc', 'padding-left': '18px', display: 'grid', gap: '4px', 'margin-top': '5px' }}>
                <li>GIOS has no account, no telemetry and no server of its own. Your settings and the record stay on this computer.</li>
                <li>The program fetches public data from a fixed list of hosts, shown under System, Traffic. Like any website, they see your internet address. The requests carry a generic name and nothing about you.</li>
                <li>Opening a city, an earthquake, a country’s guide or an airport asks a source about that place.</li>
                <li>Map tiles are fetched for the places you look at. A radio station is contacted only while you play it.</li>
                <li>The window itself can reach only this program. Links open in your browser, and unknown sites ask first.</li>
              </ul>
            </section>
            <section class="prose"><h3>For personal use</h3><p>GIOS is free software for private, non-commercial use of the data: several sources, among them OpenSky, Open-Meteo and RainViewer, allow their free service only on that condition. The program itself is under the MIT licence.</p></section>
          </Match>

          <Match when={view() === 'build'}>
            <Show when={a.latest} fallback={<p class="dim">{a.loading ? 'Loading' : 'The program did not answer.'}</p>}>{(x) => (
              <>
                <dl class="pairs">
                  <dt>Version</dt><dd class="mono">{x().version}</dd>
                  <Show when={x().commit}><dt>Source state</dt><dd class="mono">{x().commit}{x().modified ? ', with changes' : ''}{x().built ? `, ${stamp(x().built!, true)}` : ''}</dd></Show>
                  <dt>Runs on</dt><dd class="mono">{x().system}, Go {x().go}</dd><dt>Running since</dt><dd class="mono">{stamp(x().began, true)}</dd>
                  <dt>Record on disk</dt><dd class="mono">{num(x().db / 1e6)} MB, map pictures {num(x().tiles / 1e6)} MB</dd><dt>Memory</dt><dd class="mono">{num(x().memory / 1e6)} MB</dd>
                  <Show when={REPO}><dt>Source code</dt><dd><Out url={REPO}>{REPO.replace('https://', '')}</Out></dd></Show>
                  <dt>Licence</dt><dd>MIT. <a href="/licences.txt" target="_blank" rel="noopener">Licences of everything inside</a></dd>
                </dl>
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
  const more: [string, string, string, string][] = [
    ['© OpenStreetMap contributors', 'City maps, through OpenFreeMap', 'ODbL 1.0', 'https://www.openstreetmap.org/copyright'], ['NASA GIBS', 'Satellite pictures', 'Free, with acknowledgement', 'https://www.earthdata.nasa.gov/engage/open-data-services-software/earthdata-developer-portal/gibs-api'],
    ['Natural Earth', 'Coasts and borders', 'Public domain', 'https://www.naturalearthdata.com/'], ['GeoNames', 'Cities', 'CC BY 4.0', 'https://www.geonames.org/'], ['Peter Bird, 2003', 'Plate boundaries', 'ODC-BY', 'https://github.com/fraxen/tectonicplates'],
    ['RainViewer', 'Rain radar over cities', 'Free for personal use', 'https://www.rainviewer.com/api.html'], ['GOV.UK, ITU, Wikidata', 'Emergency numbers', 'OGL v3.0, CC0 and as published', 'https://www.gov.uk/foreign-travel-advice'], ['Nager.Date', 'Public holidays', 'MIT', 'https://date.nager.at/'],
    ['Radio Browser', 'Station directory', 'Public domain', 'https://www.radio-browser.info/'], ['VLIZ and UNESCO/IOC', 'Tide gauges, DOI 10.14284/482', 'With citation', 'https://www.ioc-sealevelmonitoring.org/'], ['B612, Airbus and ENAC', 'Typeface', 'OFL 1.1', 'https://github.com/polarsys/b612'],
  ]
  return (
    <>
      <p class="prose">GIOS only gathers. The work is done by the agencies, universities, volunteers and newsrooms below, who give it away. Thank you.</p>
      <table class="rows">
        <thead><tr><th>From</th><th style={{ width: '38%' }}>What</th><th style={{ width: '27%' }}>Terms</th></tr></thead>
        <tbody>
          <For each={list()}>{(x) => <tr><td class="cut"><Out url={x.home}>{x.org}</Out></td><td class="cut dim" title={x.names.join(', ')}>{x.names.join(', ')}</td><td class="cut dim" title={x.terms}>{x.terms}</td></tr>}</For>
          <For each={more}>{([org, what, terms, url]) => <tr><td class="cut"><Out url={url}>{org}</Out></td><td class="cut dim" title={what}>{what}</td><td class="cut dim">{terms}</td></tr>}</For>
        </tbody>
      </table>
      <p class="note">None of them has anything to do with GIOS or stands behind it.</p>
    </>
  )
}
