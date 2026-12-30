import { createMemo, createResource, createSignal, For, Match, onCleanup, Show, Switch, type JSX } from 'solid-js'
import { chime, setSound, sound } from '../lib/chime'
import { plural } from '../lib/fmt'
import { homeCity } from '../lib/home'
import { PAGE } from '../lib/icons'
import { flip, GROUPS, TILES } from '../lib/layout'
import { allowed, setNotify } from '../lib/notify'
import { setStill, still } from '../lib/theme'
import { setVolume } from '../lib/tuner'
import { boot, feeds, get, PAGES, setPage, setSetting, settings, STANDARD, watchLand, type Page } from '../state'
import { Choice, Key, Out } from '../ui/bits'
import { ThemeGrid } from '../ui/Themes'

type View = 'look' | 'layout' | 'places' | 'notes' | 'data'
const onOff = [['off', 'Off'], ['on', 'On']] as const
const [view, setView] = createSignal<View>('look')
/** Opens the settings where the keys are. */
export const openKeys = () => { setView('data'); setPage('settings') }

/** Everything that can be changed. */
export function Settings() {
  return (
    <>
      <div class="head"><h2>Settings</h2><span class="fill" /><Choice<View> label="Part" value={view()} onPick={setView} options={[['look', 'Look'], ['layout', 'Layout'], ['places', 'Places'], ['notes', 'Alerts and sound'], ['data', 'Data and keys']]} /></div>
      <div class="scroll"><div class="page"><section class="items">
        <Switch>
          <Match when={view() === 'look'}><Look /></Match>
          <Match when={view() === 'layout'}><Layout /></Match>
          <Match when={view() === 'places'}><Places /></Match>
          <Match when={view() === 'notes'}><Notes /></Match>
          <Match when={view() === 'data'}><Data /></Match>
        </Switch>
      </section></div></div>
    </>
  )
}

function Item(p: { name: string; about: JSX.Element; children: JSX.Element }) {
  return <div class="item"><div><b>{p.name}</b><p class="note">{p.about}</p></div><div>{p.children}</div></div>
}
/** One that needs the whole width. */
function Wide(p: { name: string; about: JSX.Element; children: JSX.Element }) {
  return <div class="item" style={{ 'grid-template-columns': 'minmax(0, 1fr)' }}><div style={{ 'margin-bottom': '6px' }}><b>{p.name}</b><p class="note">{p.about}</p></div>{p.children}</div>
}
function Switched(p: { name: string; about: JSX.Element; on: boolean; set: (on: boolean) => void }) {
  return <Item name={p.name} about={p.about}><Choice<'on' | 'off'> label={p.name} value={p.on ? 'on' : 'off'} onPick={(v) => p.set(v === 'on')} options={onOff} /></Item>
}

function Look() {
  return (
    <>
      <Wide name="Theme" about="Also behind the key T, on every page. What the colours mean stays the same in all of them."><ThemeGrid /></Wide>
      <Item name="Size of text" about="For everything around the globe. Ctrl and + or − changes the whole window, the globe included."><Choice<number> label="Size of text" value={settings.text} onPick={(v) => setSetting('text', v)} options={[[0.9, 'Small'], [1, 'Normal'], [1.12, 'Large'], [1.25, 'Largest']]} /></Item>
      <Item name="Movement" about="Less stops the drifting wind, the pulses and the running text, which also saves power."><Choice<'auto' | 'less'> label="Movement" value={still() ? 'less' : 'auto'} onPick={(v) => setStill(v === 'less')} options={[['auto', 'As the computer'], ['less', 'Less']]} /></Item>
    </>
  )
}

function Layout() {
  const full = () => void (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()).catch(() => {})
  const reset = () => { for (const k of ['text', 'wide', 'left', 'time', 'strip', 'lands', 'folded', 'hidden', 'tiles'] as const) setSetting(k, STANDARD[k]) }
  return (
    <>
      <Item name="Width of the page" about="Drag the line between the globe and the page. Press it twice for the usual width, which depends on the page."><Key disabled={!settings.wide} onPress={() => setSetting('wide', 0)}>{settings.wide ? `${settings.wide} px, go back to usual` : 'Usual'}</Key></Item>
      <Switched name="Countries" about="The list on the left, with the open country and its cities." on={settings.left} set={(v) => setSetting('left', v)} />
      <Switched name="Timeline" about="The record of events under the globe, where you can go back in time." on={settings.time} set={(v) => setSetting('time', v)} />
      <Switched name="Gauges" about="The line at the bottom with prices, the radio and headlines." on={settings.strip} set={(v) => setSetting('strip', v)} />
      <Switched name="Globe follows the page" about="Seismic brings up plate boundaries, Flights the aircraft, Planet a satellite measurement, and so on. Off, the globe keeps the layers you chose." on={settings.follow} set={(v) => setSetting('follow', v)} />
      <Item name="Whole screen" about="F11 does the same."><Key onPress={full}>Turn on or off</Key></Item>
      <Item name="First page" about="What the right side shows when GIOS opens.">
        <select class="field" aria-label="First page" onChange={(e) => setSetting('start', e.currentTarget.value as Page)}><For each={PAGES}>{(k) => <option value={k} selected={settings.start === k}>{PAGE[k].name}</option>}</For></select>
      </Item>
      <Wide name="Pages in the rail" about="Press one to take it off the right edge. Its key and the search still open it. A group folds when you press its name there.">
        <div class="picks"><For each={GROUPS}>{(g) => <><span class="dim">{g.name}</span><div class="keys"><For each={g.pages}>{(k) => <Key on={!settings.hidden.includes(k)} title={PAGE[k].about} onPress={() => flip('hidden', k)}>{PAGE[k].name}</Key>}</For></div></>}</For></div>
      </Wide>
      <Wide name="Instruments of the overview" about="Press one to take it off. Some belong to the world only, others to a country.">
        <div class="keys"><For each={TILES}>{([id, name]) => <Key on={!settings.tiles.includes(id)} onPress={() => flip('tiles', id)}>{name}</Key>}</For></div>
      </Wide>
      <Item name="Start afresh" about="Size of text, widths, panels, pages and instruments as they were at first. The theme and everything else stay."><Key onPress={reset}>Put the layout back</Key></Item>
    </>
  )
}

function Places() {
  const [say, setSay] = createSignal('')
  const auto = createMemo(() => (settings.home ? undefined : homeCity()?.name))
  const added = createMemo(() => (boot()?.theatres ?? []).filter((t) => t.added))
  const others = createMemo(() => Object.entries(boot()?.countries ?? {}).filter(([iso]) => !boot()!.theatres.some((t) => t.iso3 === iso)).sort((a, b) => a[1].localeCompare(b[1])))
  const change = (iso: string, yes: boolean) => void watchLand(iso, yes).then(setSay)
  return (
    <>
      <Item name="Home city" about={<>The Overview, notes about nearby events and the sky passes use it. {auto() ? `Guessed from your clock: ${auto()}.` : ''}</>}>
        <select class="field" aria-label="Home city" onChange={(e) => setSetting('home', +e.currentTarget.value)}>
          <option value="0" selected={!settings.home}>Guess from my clock</option>
          <For each={[...(boot()?.theatres ?? [])].sort((a, b) => a.name.localeCompare(b.name))}>{(t) => <optgroup label={t.name}><For each={[...t.cities].sort((a, b) => a.name.localeCompare(b.name))}>{(c) => <option value={c.id} selected={settings.home === c.id}>{c.name}</option>}</For></optgroup>}</For>
        </select>
      </Item>
      <Item name="Distance to watch" about="Events closer than this to your home city count as near you.">
        <Choice<number> label="Distance to watch" value={settings.watch} onPick={(v) => setSetting('watch', v)} options={[[100, '100 km'], [250, '250'], [500, '500'], [1000, '1,000']]} />
      </Item>
      <Item name="Watched countries" about={<>The ten countries with the most people and those of the G20 are always on the list. Up to eight others can join them, with the weather and the air of up to twelve cities each. <Show when={say()}><span class="l2">{say()}</span></Show></>}>
        <div class="keys" style={{ 'max-width': '300px', 'justify-content': 'flex-end' }}>
          <For each={added()}>{(t) => <Key title={`Take ${t.name} off the list`} onPress={() => change(t.iso3, false)}>{t.short} ×</Key>}</For>
          <select class="field" aria-label="Add a country" disabled={added().length >= 8} onChange={(e) => { const iso = e.currentTarget.value; e.currentTarget.value = ''; if (iso) change(iso, true) }}>
            <option value="">Add a country</option><For each={others()}>{([iso, name]) => <option value={iso}>{name}</option>}</For>
          </select>
        </div>
      </Item>
    </>
  )
}

function Notes() {
  return (
    <>
      <Item name="Notes on the desktop" about={allowed() === 'denied' ? <span class="l2">Notifications are blocked for this page in the browser’s settings.</span> : 'For every new warning, and for cautions near your home city, while the window is not in use.'}>
        <Choice<'on' | 'off'> label="Notes on the desktop" value={settings.notify && allowed() === 'granted' ? 'on' : 'off'} onPick={(v) => void setNotify(v === 'on')} options={onOff} />
      </Item>
      <Item name="Sound" about="Two short notes when a new warning, the red level, comes in.">
        <div class="keys"><Key onPress={() => chime()}>Try</Key><Choice<'on' | 'off'> label="Sound" value={sound() ? 'on' : 'off'} onPick={(v) => setSound(v === 'on')} options={onOff} /></div>
      </Item>
      <Item name="Radio volume" about="Also under the player."><input type="range" min="0" max="1" step="0.02" aria-label="Radio volume" value={settings.volume} onInput={(e) => setVolume(+e.currentTarget.value)} /></Item>
    </>
  )
}

interface Service { name: string; title: string; adds: string; home: string; feed: string; kept: boolean; used: boolean; problem?: string }
interface Config { path: string; services: Service[] }

/** The optional keys. They stand in gios.cfg, which can be edited by hand as well. */
function Data() {
  const [cfg, { mutate, refetch }] = createResource(() => get<Config>('/api/config').catch(() => undefined))
  const again = setInterval(() => document.hidden || void refetch(), 3000) // the file may be open in an editor
  onCleanup(() => clearInterval(again))
  const [say, setSay] = createSignal<Record<string, string>>({})
  const send = async (what: string, path: string, body = '') => {
    const r = await fetch(path, { method: 'POST', headers: { 'X-GIOS': '1' }, body }).catch(() => null)
    const answer = r?.status === 204 ? null : await r?.json().catch(() => null)
    setSay({ ...say(), [what]: !r ? 'GIOS did not answer.' : r.ok ? '' : (answer?.error ?? 'That did not work.') })
    if (r?.ok && answer?.services) mutate(answer)
    return !!r?.ok
  }
  return (
    <>
      <p class="note">GIOS needs no key: all but two of its feeds work without one. These services give a free key to whoever signs up, and each adds something. A key stays on this computer and is sent only to the service it belongs to.</p>
      <For each={cfg.latest?.services.map((s) => s.name)}>{(name) => <OneKey s={() => cfg.latest!.services.find((s) => s.name === name)!} say={() => say()[name]} send={(path, body) => send(name, path, body)} />}</For>
      <Item name="Settings file" about={<>The same keys as plain text, for editing by hand. GIOS notices within a few seconds when you save it. <span class="mono" style={{ 'overflow-wrap': 'anywhere', 'user-select': 'text' }}>{cfg.latest?.path}</span> <span class="l2">{say().file}</span></>}>
        <Key onPress={() => void send('file', '/api/config/edit')}>Open gios.cfg</Key>
      </Item>
      <Item name="All sources" about="Every feed with its state, and every host GIOS may reach."><Key onPress={() => setPage('system')}>Open System</Key></Item>
      <p class="note">Everything else on these pages stays in this window’s own storage, the added countries in the database of GIOS.</p>
    </>
  )
}

function OneKey(p: { s: () => Service; say: () => string | undefined; send: (path: string, body: string) => Promise<boolean> }) {
  const [text, setText] = createSignal('')
  const s = p.s
  const feed = () => feeds.find((f) => f.id === s().feed)
  const keep = () => void (text().trim() && p.send(`/api/key/${s().name}`, text().trim()).then((ok) => ok && setText('')))
  /** What to tell, and whether something is wrong. */
  const state = (): [string, boolean] => {
    const f = feed(), own = !!f?.key
    if (p.say()) return [p.say()!, true]
    if (s().problem) return [s().problem!, true]
    if (!s().kept) return ['No key yet.', false]
    if (!s().used) return ['Switched off. The key is kept.', false]
    if (f?.err) return [f.err, true]
    return [own && f?.count && f.state !== 'off' ? `Works: ${plural(f.count, s().feed === 'finnhub' ? 'price' : 'ship')} received.` : 'The key is in use.', false]
  }
  return (
    <Item name={s().title} about={<>{s().adds} <Out url={s().home}>Get a free key</Out>. <span class={state()[1] ? 'l2' : s().kept && s().used ? 'good' : ''}>{state()[0]}</span></>}>
      <div style={{ display: 'grid', gap: '4px', 'justify-items': 'end' }}>
        <form class="keys" onSubmit={(e) => { e.preventDefault(); keep() }}>
          <input class="field" style={{ width: '168px' }} type="password" autocomplete="off" placeholder={s().kept ? 'Another key' : 'Paste the key'} aria-label={`Key of ${s().title}`} value={text()} onInput={(e) => setText(e.currentTarget.value)} />
          <Key onPress={keep}>Keep</Key>
        </form>
        <Show when={s().kept}><div class="keys"><Key onPress={() => void p.send(`/api/key/${s().name}`, '')}>Forget</Key><Choice<'on' | 'off'> label={`Use ${s().title}`} value={s().used ? 'on' : 'off'} onPick={(v) => void p.send(`/api/use/${s().name}`, v === 'on' ? 'yes' : 'no')} options={onOff} /></div></Show>
      </div>
    </Item>
  )
}
