import { createMemo, createResource, createSignal, For, Show, type JSX } from 'solid-js'
import type { Feed, HostUse } from '../lib/types'
import { num, plural, span, stamp } from '../lib/fmt'
import { homeCity } from '../lib/home'
import { PAGE } from '../lib/icons'
import { allowed, setNotify } from '../lib/notify'
import { setVolume } from '../lib/tuner'
import { awake, beat, boot, cut, cutOff, events, feeds, get, inTrouble, link, liveFeeds, now, PAGES, rev, setPage, setSetting, settings, watchLand, works, type Page } from '../state'
import { Choice, Key, Out } from '../ui/bits'
import { ThemeGrid } from '../ui/Themes'
import { chime, setSound, sound } from '../lib/chime'

const STATE: Record<Feed['state'], [string, string]> = {
  ok: ['Working', 'good'], running: ['Fetching', 'good'], waiting: ['Waiting', 'dim'], idle: ['Asleep', 'dim'], done: ['Complete', 'dim'], resting: ['Paused', 'l2'], failing: ['Failing', 'l2'], off: ['Needs a key', 'dim'],
}
const CLASS: Record<string, string> = { official: 'Government or UN', academic: 'University or institute', open: 'Open data project', media: 'Newsroom' }
type Source = { feeds: Feed[]; hosts: HostUse[]; since: Record<string, number>; aside: string[] }
type View = 'feeds' | 'hosts' | 'set'
const RECORDS: [string, string][] = [['usgs', 'Earthquakes, M 4.5+'], ['gdacs', 'Disaster alerts'], ['eonet', 'Natural events'], ['kp', 'Geomagnetic storms'], ['bolide', 'Fireballs'], ['who', 'Outbreak notices'], ['ioda', 'Internet disruptions'], ['aqi', 'City air quality'], ['gdelt', 'Unrest reports'], ['flare', 'Solar flares'], ['firms', 'Satellite fires'], ['nws', 'US warnings'], ['wmo', 'World warnings'], ['tsu', 'Tsunami bulletins']]

/** Where every number comes from, how fresh it is, and the settings. */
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
      <div class="head"><h2>System</h2><span class="fill" /><Choice<View> label="View" value={view()} onPick={setView} options={[['feeds', 'Feeds'], ['hosts', 'Traffic'], ['set', 'Settings']]} /></div>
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
          <Show when={locked().length}><FeedTable list={locked()} title="Only with a free key of your own, see Settings" /></Show>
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
        <Show when={view() === 'set'}><Settings /></Show>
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

function Item(p: { name: string; about: JSX.Element; children: JSX.Element }) {
  return <div class="item"><div><b>{p.name}</b><p class="note">{p.about}</p></div><div>{p.children}</div></div>
}
const onOff = [['off', 'Off'], ['on', 'On']] as const

/** The one free key that opens more. It goes to the local server, which gives it to nobody but that service. */
function ShipKey() {
  const feed = () => feeds.find((f) => f.key === 'aisstream')
  const [text, setText] = createSignal('')
  const [say, setSay] = createSignal('')
  const send = async (value: string) => {
    const r = await fetch('/api/key/aisstream', { method: 'POST', headers: { 'X-GIOS': '1' }, body: value }).catch(() => null)
    const answer = await r?.json().catch(() => null)
    setSay(!r ? 'GIOS did not answer.' : !r.ok ? (answer?.error ?? 'The key was not accepted.') : value ? 'Kept. The first ships should come in within a minute.' : 'Forgotten.')
    if (r?.ok) setText('')
  }
  const has = () => !!feed() && feed()!.state !== 'off'
  const state = () => (!has() ? '' : feed()!.err ? feed()!.err! : feed()!.count ? `${plural(feed()!.count, 'ship')} heard.` : 'A key is kept.')
  return (
    <Item name="Ships on every coast" about={<>Optional. Finland and Norway publish their ships for everybody. For the rest of the world, the volunteers of <Out url="https://aisstream.io/">aisstream.io</Out> share theirs with everyone who signs up there for a free key. It stays in the database on this computer and is sent to aisstream.io alone. <span class={feed()?.err ? 'l2' : 'good'}>{say() || state()}</span></>}>
      <form class="keys" onSubmit={(e) => { e.preventDefault(); if (text().trim()) void send(text().trim()) }}>
        <input class="field" style={{ width: '168px' }} type="password" autocomplete="off" placeholder={has() ? 'Another key' : 'Paste the key'} aria-label="Key of aisstream.io" value={text()} onInput={(e) => setText(e.currentTarget.value)} />
        <Key onPress={() => text().trim() && void send(text().trim())}>Keep</Key><Show when={has()}><Key onPress={() => void send('')}>Forget</Key></Show>
      </form>
    </Item>
  )
}

/** The countries that the reader adds to the first twelve. */
function Lands() {
  const [say, setSay] = createSignal('')
  const added = createMemo(() => (boot()?.theatres ?? []).filter((t) => t.added))
  const others = createMemo(() => Object.entries(boot()?.countries ?? {}).filter(([iso]) => !boot()!.theatres.some((t) => t.iso3 === iso)).sort((a, b) => a[1].localeCompare(b[1])))
  const change = (iso: string, yes: boolean) => void watchLand(iso, yes).then(setSay)
  return (
    <Item name="Watched countries" about={<>The twelve with the most people are always on the list. Up to eight others can join them, with the weather and the air of up to twelve cities each. <Show when={say()}><span class="l2">{say()}</span></Show></>}>
      <div class="keys" style={{ 'max-width': '300px', 'justify-content': 'flex-end' }}>
        <For each={added()}>{(t) => <Key title={`Take ${t.name} off the list`} onPress={() => change(t.iso3, false)}>{t.short} ×</Key>}</For>
        <select class="field" aria-label="Add a country" disabled={added().length >= 8} onChange={(e) => { const iso = e.currentTarget.value; e.currentTarget.value = ''; if (iso) change(iso, true) }}>
          <option value="">Add a country</option><For each={others()}>{([iso, name]) => <option value={iso}>{name}</option>}</For>
        </select>
      </div>
    </Item>
  )
}

/** Kept in this browser window only, but for the countries, which belong to the program. */
function Settings() {
  const auto = createMemo(() => { const named = settings.home; return named ? undefined : homeCity()?.name })
  return (
    <section class="items">
      <div class="item" style={{ 'grid-template-columns': 'minmax(0, 1fr)' }}><div style={{ 'margin-bottom': '6px' }}><b>Theme</b><p class="note">Also behind the last key of the rail, or T. What the colours mean stays the same in all of them.</p></div><ThemeGrid /></div>
      <Lands />
      <Item name="Home city" about={<>The Overview, notes about nearby events and the sky passes use it. {auto() ? `Guessed from your clock: ${auto()}.` : ''}</>}>
        <select class="field" aria-label="Home city" onChange={(e) => setSetting('home', +e.currentTarget.value)}>
          <option value="0" selected={!settings.home}>Guess from my clock</option>
          <For each={[...(boot()?.theatres ?? [])].sort((a, b) => a.name.localeCompare(b.name))}>{(t) => <optgroup label={t.name}><For each={[...t.cities].sort((a, b) => a.name.localeCompare(b.name))}>{(c) => <option value={c.id} selected={settings.home === c.id}>{c.name}</option>}</For></optgroup>}</For>
        </select>
      </Item>
      <Item name="Distance to watch" about="Events closer than this to your home city count as near you.">
        <Choice<number> label="Distance to watch" value={settings.watch} onPick={(v) => setSetting('watch', v)} options={[[100, '100 km'], [250, '250'], [500, '500'], [1000, '1,000']]} />
      </Item>
      <Item name="Notes on the desktop" about={allowed() === 'denied' ? <span class="l2">Notifications are blocked for this page in the browser’s settings.</span> : 'For every new warning, and for cautions near your home city, while the window is not in use.'}>
        <Choice<'on' | 'off'> label="Notes on the desktop" value={settings.notify && allowed() === 'granted' ? 'on' : 'off'} onPick={(v) => void setNotify(v === 'on')} options={onOff} />
      </Item>
      <Item name="Sound" about="Two short notes when a new warning, the red level, comes in.">
        <div class="keys"><Key onPress={() => chime()}>Try</Key><Choice<'on' | 'off'> label="Sound" value={sound() ? 'on' : 'off'} onPick={(v) => setSound(v === 'on')} options={onOff} /></div>
      </Item>
      <Item name="Globe follows the page" about="Seismic brings up plate boundaries, Flights the aircraft, Planet a satellite measurement, and so on. Off, the globe keeps the layers you chose.">
        <Choice<'on' | 'off'> label="Globe follows the page" value={settings.follow ? 'on' : 'off'} onPick={(v) => setSetting('follow', v === 'on')} options={onOff} />
      </Item>
      <Item name="First page" about="What the right side shows when GIOS opens.">
        <select class="field" aria-label="First page" onChange={(e) => setSetting('start', e.currentTarget.value as Page)}><For each={PAGES}>{(k) => <option value={k} selected={settings.start === k}>{PAGE[k].name}</option>}</For></select>
      </Item>
      <ShipKey />
      <Item name="Radio volume" about="Also under the player."><input type="range" min="0" max="1" step="0.02" aria-label="Radio volume" value={settings.volume} onInput={(e) => setVolume(+e.currentTarget.value)} /></Item>
      <p class="note">Settings stay in this window’s own storage on this computer, the added countries and a key in the database of GIOS. What GIOS is, how to read it and what leaves the computer is on the <button class="pick" onClick={() => setPage('about')}>About page</button>.</p>
    </section>
  )
}
