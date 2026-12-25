import { createMemo, createResource, createSignal, For, Show } from 'solid-js'
import type { Feed, HostUse } from '../lib/types'
import { num, plural, span, stamp } from '../lib/fmt'
import { beat, events, feeds, get, link, now, rev } from '../state'
import { Choice, Out } from '../ui/bits'
import { setSound, sound } from '../lib/chime'

const STATE: Record<Feed['state'], [string, string]> = {
  ok: ['Working', 'good'], running: ['Fetching', 'good'], waiting: ['Waiting', 'dim'], idle: ['Asleep', 'dim'], done: ['Complete', 'dim'], resting: ['Paused', 'l2'], failing: ['Failing', 'l2'],
}
const CLASS: Record<string, string> = { official: 'Government or UN', academic: 'University or institute', open: 'Open data project', media: 'Newsroom' }
type Source = { feeds: Feed[]; hosts: HostUse[]; since: Record<string, number>; aside: string[] }
const RECORDS: [string, string][] = [['usgs', 'Earthquakes, M 4.5+'], ['gdacs', 'Disaster alerts'], ['eonet', 'Natural events'], ['kp', 'Geomagnetic storms'], ['bolide', 'Fireballs'], ['who', 'Outbreak notices'], ['ioda', 'Internet disruptions'], ['aqi', 'City air quality'], ['gdelt', 'Unrest reports'], ['flare', 'Solar flares'], ['firms', 'Satellite fires'], ['nws', 'US warnings'], ['wmo', 'World warnings'], ['tsu', 'Tsunami bulletins']]

/** Where every number comes from, how fresh it is and what it may be used for. */
export function System() {
  const [view, setView] = createSignal<'feeds' | 'hosts' | 'about'>('feeds')
  const [src] = createResource(() => Math.floor(beat() / 60), () => get<Source>('/api/sources'))
  const live = createMemo(() => feeds.filter((f) => f.every > 0 || f.id === 'emsc-live'))
  const past = createMemo(() => feeds.filter((f) => !(f.every > 0 || f.id === 'emsc-live')))
  const asked = createMemo(() => feeds.filter((f) => f.state !== 'idle').length) // idle ones are read only while needed
  const down = createMemo(() => feeds.filter((f) => f.state === 'failing' || f.state === 'resting').length)
  const sum = (k: 'requests' | 'bytes') => (src.latest?.hosts ?? []).reduce((a, h) => a + h[k], 0)
  return (
    <>
      <div class="head"><h2>Sources and system</h2><span class="fill" /><Choice<'feeds' | 'hosts' | 'about'> label="View" value={view()} onPick={setView} options={[['feeds', 'Feeds'], ['hosts', 'Traffic'], ['about', 'About']]} /></div>
      <div class="scroll"><div class="page">
        <div class="quad">
          <div><span>Feeds working</span><b class={down() > 2 ? 'l2' : 'good'}>{asked() - down()} of {asked()}</b></div>
          <div><span>Events held</span><b>{(rev(), num(events.size))}</b></div>
          <div><span>Requests today</span><b>{num(sum('requests'))}</b></div>
          <div><span>Downloaded today</span><b>{num(sum('bytes') / 1e6)} MB</b></div>
        </div>
        <Show when={link() === 'lost'}><p class="l2">The connection to the local server is lost. Trying again.</p></Show>
        <Show when={src.latest?.aside.length}><p class="note">A damaged database was found when GIOS started, so a new one was begun. The old one is still in the data folder as {src.latest!.aside.join(', ')}. Delete it if you do not need its past reports.</p></Show>
        <Show when={view() === 'feeds'}>
          <FeedTable list={live()} title="Live feeds" />
          <FeedTable list={past()} title="History, downloaded once" />
          <section>
            <h3>How far back each record is complete</h3>
            <p class="note" style={{ margin: '3px 0 6px' }}>The engine only compares feeds over days that both cover, because a gap in coverage looks exactly like a quiet spell.</p>
            <div class="spans"><For each={RECORDS.filter(([k]) => src.latest?.since[k])}>{([k, name]) => {
              const d = () => Math.max(0, now() - src.latest!.since[k])
              return <><span class="cut">{name}</span><i><b style={{ width: `${Math.max(0.6, Math.min(1, d() / (365 * 86400)) * 100)}%` }} /></i><span class="n">{span(d())}</span></>
            }}</For></div>
          </section>
        </Show>
        <Show when={view() === 'hosts'}>
          <section>
            <p class="note" style={{ 'margin-bottom': '6px' }}>GIOS can only reach the hosts in this list. Everything else is refused inside the program, and nothing about you is sent: requests carry a generic name and no account.</p>
            <table class="rows">
              <thead><tr><th>Host</th><th>Used for</th><th class="n fit">Requests</th><th class="n fit">Daily limit</th><th class="n fit">MB</th><th class="n fit">Errors</th></tr></thead>
              <tbody><For each={src.latest?.hosts}>{(h) => (
                <tr title={h.org}><td class="cut">{h.host}</td><td class="cut dim">{h.for}</td><td class="n fit">{num(h.requests)}</td><td class="n fit dim">{h.daily ? `${num(h.cost)} / ${num(h.daily)}` : ''}</td><td class="n fit">{(h.bytes / 1e6).toFixed(1)}</td><td class={`n fit ${h.errors ? 'l2' : 'dim'}`}>{h.errors || '·'}</td></tr>
              )}</For></tbody>
            </table>
          </section>
        </Show>
        <Show when={view() === 'about'}><About /></Show>
      </div></div>
    </>
  )
}

function FeedTable(p: { list: Feed[]; title: string }) {
  const [open, setOpen] = createSignal<string | null>(null)
  return (
    <section>
      <h3>{p.title}</h3>
      <table class="rows" style={{ 'margin-top': '3px' }}>
        <thead><tr><th>Feed</th><th>From</th><th class="fit">State</th><th class="n fit">Every</th><th class="n fit">Updated</th></tr></thead>
        <tbody><For each={p.list}>{(f) => (
          <>
            <tr class="go" aria-expanded={open() === f.id} onClick={() => setOpen(open() === f.id ? null : f.id)}>
              <td class="cut"><button style={{ color: 'var(--cyan)' }}>{f.name}</button></td><td class="cut dim">{f.org}</td><td class={`fit ${STATE[f.state][1]}`}>{STATE[f.state][0]}</td><td class="n fit dim">{f.every ? span(f.every) : f.id === 'emsc-live' ? 'live' : 'once'}</td><td class="n fit">{f.last ? span(now() - f.last) : '–'}</td>
            </tr>
            <Show when={open() === f.id}>
              <tr><td colspan="5" style={{ height: 'auto', padding: '7px 10px 9px', 'max-width': 'none', background: 'var(--raise)' }}>
                <dl class="pairs">
                  <dt>Publisher</dt><dd>{f.org}. {CLASS[f.class] ?? f.class}</dd><dt>Site</dt><dd><Out url={f.home}>{f.home}</Out></dd><dt>Terms</dt><dd>{f.terms}</dd>
                  <dt>Last answer</dt><dd class="mono">{f.last ? `${stamp(f.last)}, ${plural(f.count, 'record')}${f.took ? `, ${num(f.took)} ms` : ''}` : 'none yet'}</dd>
                  <Show when={f.next > now()}><dt>Next</dt><dd class="mono">in {span(f.next - now())}</dd></Show>
                  <Show when={f.err}><dt>Problem</dt><dd class="l2">{f.err}</dd></Show><Show when={f.note}><dt>Note</dt><dd>{f.note}</dd></Show>
                </dl>
              </td></tr>
            </Show>
          </>
        )}</For></tbody>
      </table>
    </section>
  )
}

function About() {
  const credit: [string, string, string][] = [
    ['Earthquakes', 'USGS, EMSC, BMKG, JMA', 'https://earthquake.usgs.gov/'], ['Disaster alerts', 'GDACS, United Nations and European Commission', 'https://www.gdacs.org/'], ['Fires and imagery', 'NASA FIRMS, EONET and GIBS', 'https://www.earthdata.nasa.gov/'],
    ['Volcanoes', 'Smithsonian Global Volcanism Program', 'https://volcano.si.edu/'], ['City weather and air', 'Open-Meteo and Copernicus CAMS, CC BY 4.0', 'https://open-meteo.com/'], ['Weather model and space weather', 'NOAA', 'https://www.swpc.noaa.gov/'],
    ['Geomagnetic index', 'GFZ Potsdam, CC BY 4.0', 'https://kp.gfz.de/'], ['Aircraft', 'OpenSky Network and ADSB.lol', 'https://opensky-network.org/'], ['Internet outages', 'IODA, Georgia Tech', 'https://ioda.inetintel.cc.gatech.edu/'],
    ['News events', 'The GDELT Project', 'https://www.gdeltproject.org/'], ['Population and economy', 'World Bank, CC BY 4.0', 'https://data.worldbank.org/'], ['Outbreaks', 'World Health Organization', 'https://www.who.int/emergencies/disease-outbreak-news'],
    ['City maps', '© OpenStreetMap contributors, via OpenFreeMap', 'https://www.openstreetmap.org/copyright'], ['Borders and coasts', 'Natural Earth, public domain', 'https://www.naturalearthdata.com/'], ['Cities and place names', 'GeoNames, CC BY 4.0', 'https://www.geonames.org/'],
  ]
  return (
    <>
      <section class="prose"><h3>What the colours mean</h3>
        <dl class="pairs" style={{ 'margin-top': '5px', 'font-size': '12px' }}>
          <For each={[['White', 'ink', 'Measured or reported by a source'], ['Magenta', 'magenta', 'Calculated or forecast, by a model or by GIOS'], ['Cyan', 'cyan', 'Can be selected'], ['Green', 'green', 'Normal'], ['Amber', 'amber', 'Caution: be aware'], ['Red', 'red', 'Warning: serious now']]}>
            {([name, ink, about]) => <><dt style={{ color: `var(--${ink})` }}>{name}</dt><dd>{about}</dd></>}
          </For>
        </dl>
      </section>
      <section class="prose">
        <div style={{ display: 'flex', 'align-items': 'center', gap: '10px' }}><h3 style={{ flex: 1 }}>Sound</h3><Choice<'on' | 'off'> label="Sound" value={sound() ? 'on' : 'off'} onPick={(v) => setSound(v === 'on')} options={[['off', 'Off'], ['on', 'On']]} /></div>
        <p class="note">Two short notes when a new warning, the red level, comes in.</p>
      </section>
      <section class="prose"><h3>What GIOS is not</h3><p class="note">It is not an emergency service. Feeds can be late, wrong or missing, and agencies revise their numbers. When safety is at stake, follow your local authorities.</p></section>
      <section><h3>Thanks to</h3><dl class="pairs" style={{ 'margin-top': '5px' }}><For each={credit}>{([a, b, u]) => <><dt>{a}</dt><dd><Out url={u}>{b}</Out></dd></>}</For></dl></section>
      <section><h3>Keys</h3><dl class="pairs" style={{ 'margin-top': '5px' }}>
        <dt class="mono">/</dt><dd>Go to a place, event or page</dd><dt class="mono">1 to 9</dt><dd>Pages</dd><dt class="mono">Esc</dt><dd>Step back out</dd><dt class="mono">Arrows, + and −</dt><dd>Turn and zoom the globe, or move along the timeline</dd>
      </dl></section>
    </>
  )
}
