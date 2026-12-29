import { createMemo, createResource, createSignal, For, Show } from 'solid-js'
import type { Feed, HostUse } from '../lib/types'
import { num, plural, span, stamp } from '../lib/fmt'
import { awake, beat, cut, cutOff, events, feeds, get, inTrouble, link, liveFeeds, now, rev, works } from '../state'
import { Choice, Out } from '../ui/bits'

const STATE: Record<Feed['state'], [string, string]> = {
  ok: ['Working', 'good'], running: ['Fetching', 'good'], waiting: ['Waiting', 'dim'], idle: ['Asleep', 'dim'], done: ['Complete', 'dim'], resting: ['Paused', 'l2'], failing: ['Failing', 'l2'], off: ['Needs a key', 'dim'],
}
const CLASS: Record<string, string> = { official: 'Government or UN', academic: 'University or institute', open: 'Open data project', media: 'Newsroom' }
type Source = { feeds: Feed[]; hosts: HostUse[]; since: Record<string, number>; aside: string[] }
type View = 'feeds' | 'hosts'
const RECORDS: [string, string][] = [['usgs', 'Earthquakes, M 4.5+'], ['gdacs', 'Disaster alerts'], ['eonet', 'Natural events'], ['kp', 'Geomagnetic storms'], ['bolide', 'Fireballs'], ['who', 'Outbreak notices'], ['ioda', 'Internet disruptions'], ['aqi', 'City air quality'], ['gdelt', 'Unrest reports'], ['flare', 'Solar flares'], ['firms', 'Satellite fires'], ['nws', 'US warnings'], ['wmo', 'World warnings'], ['tsu', 'Tsunami bulletins']]

/** Where every number comes from, and how fresh it is. */
export function System() {
  const [view, setView] = createSignal<View>('feeds')
  const [src] = createResource(() => Math.floor(beat() / 60), () => get<Source>('/api/sources'))
  const past = createMemo(() => feeds.filter((f) => !f.every && !f.live))
  const locked = createMemo(() => feeds.filter((f) => f.state === 'off'))
  const asked = createMemo(() => feeds.filter(awake).length)
  const down = createMemo(() => feeds.filter(inTrouble).length)
  const able = createMemo(() => feeds.filter((f) => awake(f) && works(f)).length)
  const sum = (k: 'requests' | 'bytes') => (src.latest?.hosts ?? []).reduce((a, h) => a + h[k], 0)
  return (
    <>
      <div class="head"><h2>System</h2><span class="fill" /><Choice<View> label="View" value={view()} onPick={setView} options={[['feeds', 'Feeds'], ['hosts', 'Traffic']]} /></div>
      <div class="scroll"><div class="page">
        <div class="quad">
          <div><span>Feeds working</span><b class={down() > 2 || cut() || cutOff() ? 'l2' : able() >= asked() - 2 ? 'good' : ''}>{able()} of {asked()}</b></div>
          <div><span>Events held</span><b>{(rev(), num(events.size))}</b></div>
          <div><span>Requests today</span><b>{num(sum('requests'))}</b></div>
          <div><span>Downloaded today</span><b>{num(sum('bytes') / 1e6)}<small>MB</small></b></div>
        </div>
        <Show when={link() === 'lost'}><p class="l2">The connection to the local server is lost. Trying again.</p></Show>
        <Show when={src.latest?.aside.length}><p class="note">A damaged database was found when GIOS started, so a new one was begun. The old one is still in the data folder as {src.latest!.aside.join(', ')}. Delete it if you do not need its past reports.</p></Show>
        <Show when={view() === 'feeds'}>
          <FeedTable list={liveFeeds()} title={`Live feeds, ${liveFeeds().length}`} />
          <Show when={locked().length}><FeedTable list={locked()} title="Only with a free key of your own, see Settings, Data and keys" /></Show>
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
              <tbody><For each={[...(src.latest?.hosts ?? [])].sort((a, b) => Number(b.requests > 0) - Number(a.requests > 0) || a.host.localeCompare(b.host))}>{(h) => (
                <tr title={h.org}><td class="cut">{h.host}</td><td class="cut dim">{h.for}</td><td class="n fit">{h.requests ? num(h.requests) : <span class="dim">·</span>}</td><td class="n fit dim">{h.daily ? `${num(h.cost)} / ${num(h.daily)}` : ''}</td><td class="n fit">{h.bytes ? (h.bytes / 1e6).toFixed(1) : <span class="dim">·</span>}</td><td class={`n fit ${h.errors ? 'l2' : 'dim'}`}>{h.errors || '·'}</td></tr>
              )}</For></tbody>
            </table>
          </section>
        </Show>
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
        <thead><tr><th>Feed</th><th>From</th><th class="fit">State</th><th class="n fit">Records</th><th class="n fit">Every</th><th class="n fit">Updated</th></tr></thead>
        <tbody><For each={p.list}>{(f) => (
          <>
            <tr class="go" aria-expanded={open() === f.id} onClick={() => setOpen(open() === f.id ? null : f.id)}>
              <td class="cut"><button class="pick">{f.name}</button></td><td class="cut dim">{f.org}</td><td class={`fit ${f.fails === 1 ? '' : STATE[f.state][1]}`}>{f.state === 'failing' && f.fails === 1 ? 'Trying again' : STATE[f.state][0]}</td><td class="n fit dim">{f.count ? num(f.count) : '·'}</td><td class="n fit dim">{f.live ? 'live' : f.every ? span(f.every) : 'once'}</td><td class="n fit">{f.last ? span(now() - f.last) : '–'}</td>
            </tr>
            <Show when={open() === f.id}>
              <tr><td colspan="6" class="all" style={{ padding: '7px 10px 9px', background: 'var(--raise)' }}>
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
