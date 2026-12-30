/**
 * Everything the interface knows, in one place. The server sends a full
 * picture once and then only changes. Filtering, scrubbing through time and
 * ranking all happen here, so they answer at once.
 */
import { batch, createMemo, createResource, createRoot, createSignal, untrack, type Accessor } from 'solid-js'
import { createStore, reconcile } from 'solid-js/store'
import type { Analysis, Boot, City, CityNow, Desk, Entry, Ev, Feed, Kind, Land, Level, Relation, Safety, Living, Stats, Theatre } from './lib/types'
import { setAirView, setMarketView, setMoney, setPlane, setQuote, setSeaView, setStrait } from './lib/chosen'
import { span } from './lib/fmt'
import { distance } from './lib/sphere'
import { isOver } from './lib/spell'
import { merge } from './lib/journal'

export async function get<T>(path: string): Promise<T> {
  const r = await fetch(path)
  if (!r.ok) throw new Error((await r.json().catch(() => null))?.error ?? `The server answered ${r.status}.`)
  return r.json()
}

export const [boot, setBoot] = createSignal<Boot>()
export const [link, setLink] = createSignal<'starting' | 'live' | 'lost'>('starting')

// ------------------------------------------------------------------ time

export const wall = () => Math.floor(Date.now() / 1000)
export const [now, setNow] = createSignal(wall())
/** Changes every 20 seconds, for work too heavy to repeat each second. */
export const [beat, setBeat] = createSignal(wall())
/** A moment in the past being replayed, or null while live. */
const [playhead, movePlayhead] = createSignal<number | null>(null)
export { playhead }
export const time = () => playhead() ?? now()
export const live = () => playhead() === null

setInterval(() => {
  const t = wall()
  setNow(t)
  if (t - beat() >= 20) setBeat(t)
}, 1000)

// ---------------------------------------------------------------- events

export const events = new Map<string, Ev>()
/** Goes up by one whenever the event map changes. */
export const [rev, setRev] = createSignal(0)
/**
 * Live, an event is judged by how it stands now. A replay shows it at its
 * strongest instead, because today's figures say nothing about back then.
 */
const today = new WeakMap<Ev, Ev>()
function seen(e: Ev): Ev {
  if (live() || !e.worst) return e
  const past = { ...e, ...e.worst, now: undefined }
  today.set(past, e)
  return past
}
export function setPlayhead(to: number | null | ((p: number | null) => number | null)) {
  untrack(() => batch(() => {
    const was = live()
    movePlayhead(to as number | null)
    if (live() === was) return
    for (const [id, e] of events) if (e.worst) events.set(id, seen(today.get(e) ?? e))
    setRev(rev() + 1)
  }))
}
export const event = (id: string | null | undefined) => (rev(), id ? events.get(id) : undefined)

export interface Notice { ev: Ev; at: number; raised: boolean }
/** Events that appeared, or became more serious, since this window opened. */
export const [notices, setNotices] = createSignal<Notice[]>([])
/** Prices that just moved: when, and for each its name, the price and the change of the day in percent. */
export interface Tick { t: number; q: [id: string, p: number, d: number | null][] }
const tickers = new Set<(m: Tick) => void>()
export const onTick = (f: (m: Tick) => void) => (tickers.add(f), () => void tickers.delete(f))
const watchers = new Set<(n: Notice) => void>()
export const onNotice = (f: (n: Notice) => void) => (watchers.add(f), () => void watchers.delete(f))

let seq = -1
let ahead = -1 // the latest change heard of while the record was loading
let loading: Promise<void> | null = null

function resync(): Promise<void> {
  return (loading ??= (async () => {
    try {
      let tries = 0
      do {
        const s = await get<{ seq: number; events: Ev[] }>('/api/snapshot')
        events.clear()
        for (const e of s.events) events.set(e.id, seen(e))
        seq = s.seq
        setRev(rev() + 1)
      } while (ahead > seq && ++tries < 4)
    } finally {
      ahead = -1
      loading = null
    }
  })())
}

function apply(d: { seq: number; up?: Ev[]; gone?: string[] }) {
  if (loading) return void (ahead = Math.max(ahead, d.seq))
  if (d.seq <= seq) return
  if (d.seq !== seq + 1) return void resync().catch(() => {}) // the next change asks again
  seq = d.seq
  const fresh: Notice[] = []
  const t = wall()
  for (const id of d.gone ?? []) events.delete(id)
  for (const e of d.up ?? []) {
    const shown = events.get(e.id)
    const old = shown && (today.get(shown) ?? shown)
    events.set(e.id, seen(e))
    const recent = Math.max(e.t0, e.t1) > t - 6 * 3600
    if (recent && e.kind !== 'news' && (old ? e.level > old.level && e.level >= 2 : e.level >= 1)) fresh.push({ ev: e, at: t, raised: !!old })
  }
  batch(() => {
    setRev(rev() + 1)
    // A feed's first delivery arrives all at once and is not breaking news.
    if (fresh.length && fresh.length < 40) {
      setNotices([...fresh, ...notices()].slice(0, 200))
      for (const n of fresh) for (const f of watchers) f(n)
    }
  })
}

// ------------------------------------------------- feeds and shared data

export const [feeds, setFeeds] = createStore<Feed[]>([])
/** The feeds that keep coming, without the one-off readings of the past and what waits for a key. Every page counts these. */
export const liveFeeds = createRoot(() => createMemo(() => feeds.filter((f) => (f.every > 0 || f.live) && f.state !== 'off')))
/** Changes whenever one of these feeds delivers, so charts refresh with their data. */
export const fed = (...ids: string[]) => feeds.filter((f) => ids.includes(f.id)).map((f) => f.last).join()

/**
 * Who speaks for each kind of event. One feed of every group is needed: with a
 * whole group silent, an empty list says nothing about the world. Feeds that
 * cover only a part of it, like the US hurricane centre, do not count.
 */
const SPEAKS: Record<Kind, string[][]> = {
  quake: [['usgs', 'emsc']], tsunami: [['tsu-pac'], ['tsu-us']], volcano: [['gvp']], storm: [['gdacs']], flood: [['gdacs'], ['wmo']], weather: [['nws'], ['wmo']],
  fire: [['firms']], air: [['openmeteo-air']], drought: [['gdacs']], space: [['swpc-kp'], ['swpc-xray']], outage: [['ioda']], unrest: [['gdelt']], health: [['who']],
  object: [['cad'], ['fireball']], news: [['news']],
}
/**
 * Feeds that cannot judge before they have seen the past: until a week of
 * fires has shown which heat never goes out, any gas flare may be a wildfire,
 * and until a month of air is known, nobody can say what is usual in a city.
 */
const LEARNS: Record<string, string> = { firms: 'firms-week', 'openmeteo-air': 'city-month' }
/**
 * A feed that failed more than once in a row, or that was told to rest until long after its data was due.
 * A single broken answer is asked for again at once, and a pause of a minute on a busy day is nothing.
 */
export const inTrouble = (f: Feed) => (f.state === 'resting' && f.next - f.last > f.every + 900) || (f.fails > 1 && awake(f))
/** Meant to be asked now: not one that is only read while needed, or that waits for a key. */
export const awake = (f: Feed) => f.state !== 'idle' && f.state !== 'off'
const fresh = (f: Feed, t: number) => f.last > 0 && t - f.last <= Math.max(4 * f.every, 3600)
/** It has answered, and nothing went wrong since, or what it brought is still fresh. */
export const works = (f: Feed) => f.last > 0 && !inTrouble(f) && (!f.fails || fresh(f, now()))
/** Since when the program behind this window reaches nobody, or 0. It finds out within a minute or two. */
export const [cut, setCut] = createSignal(0)
/** How many feeds do not answer, if that is most of them. Then something is wrong with the line, not with the feeds. */
export const cutOff = createRoot(() => createMemo(() => { const l = feeds.filter((f) => awake(f) && !f.own), n = l.filter((f) => f.fails > 0).length; return n * 2 > l.length ? n : 0 }))
/** Live feeds that have not delivered lately. */
export const silent = createRoot(() => createMemo(() => feeds.filter((f) => f.every > 0 && awake(f) && !fresh(f, beat()))))
/** Still on its very first request, which is normal in the first minute. */
const early = (f: Feed) => !f.last && !f.fails && (f.state === 'waiting' || f.state === 'running')
export type Hush = 'waiting' | 'silent'
/** Kinds of event that GIOS cannot see right now, which is not the same as calm. */
export const blind = createRoot(() =>
  createMemo<ReadonlyMap<Kind, Hush>>(() => {
    const off = new Map(silent().map((f) => [f.id, f]))
    for (const [id, past] of Object.entries(LEARNS)) {
      const f = feeds.find((f) => f.id === past)
      if (f && !f.last && f.state !== 'done' && !off.has(id)) off.set(id, f)
    }
    const out = new Map<Kind, Hush>()
    if (live()) for (const k of Object.keys(SPEAKS) as Kind[]) {
      const lost = SPEAKS[k].filter((g) => g.every((id) => off.has(id)))
      if (lost.length) out.set(k, lost.every((g) => g.some((id) => early(off.get(id)!))) ? 'waiting' : 'silent')
    }
    return out
  }),
)
/**
 * Countries whose weather service has sent a warning at least once. Many never
 * pass theirs on to the World Meteorological Organization, and for those "none
 * received" must not read as "none in force".
 */
export const warners = createRoot(() =>
  createMemo<ReadonlySet<string>>(
    () => {
      rev()
      const out = new Set(['USA', 'IDN']) // these two are asked directly
      for (const e of events.values()) if (e.kind === 'weather' && e.iso3) out.add(e.iso3)
      return out
    },
    new Set(),
    { equals: (a, b) => a.size === b.size },
  ),
)
/**
 * Set while no feed from outside has delivered lately. Only failures make that
 * a silence, as without internet: the morning after, all that is known dates
 * from yesterday, and the first answers are simply on their way.
 */
export const hushed = createRoot(() =>
  createMemo<Hush | null>(() => {
    const quiet = silent()
    if (!quiet.length || quiet.length < feeds.filter((f) => f.every > 0 && awake(f) && !f.own).length) return null
    return quiet.filter((f) => f.fails > 0).length * 2 > quiet.length ? 'silent' : 'waiting'
  }),
)
/** Whether any of these feeds has kept silent for too long to trust what is missing from its data. One on its very first request has not. */
export const asleep = (...ids: string[]) => silent().some((f) => ids.includes(f.id) && !early(f))
/** How old the word of this feed is, such as "11 h", once it has kept silent for too long. Otherwise nothing. */
export const stale = (id: string) => { const f = asleep(id) && feeds.find((f) => f.id === id); return f && f.last ? span(now() - f.last) : '' }
/** When something last arrived from outside, or 0. */
export const newest = createRoot(() => createMemo(() => Math.max(0, ...feeds.filter((f) => !f.own).map((f) => f.last))))
/** What stands where a list is empty: the calm words only if someone would have told otherwise. */
export const none = (calm: string, ...of: Kind[]) => {
  const why = of.map((k) => blind().get(k))
  return why.includes('silent') ? 'Not known right now: a feed that would tell has not answered lately.' : why.includes('waiting') ? 'Waiting for the first answer.' : calm
}
/** The same for a list that one feed brings whole. */
export const absent = (calm: string, id: string) => { const f = feeds.find((x) => x.id === id); return f?.last ? calm : f?.err ? 'Its source has not answered yet. GIOS keeps asking.' : 'Waiting for the first answer.' }
export const [analysis, setAnalysis] = createSignal<Analysis | null>(null)
export const [desk, setDesk] = createSignal<Desk>()
export const [reportDays, setReportDays] = createSignal<string[]>([])

interface Slot { read: Accessor<unknown>; write: (v: unknown) => void; at: Accessor<number>; stamp: (t: number) => void; bin: boolean; asked: number; shown: number }
const slots = new Map<string, Slot>()

async function pull(name: string) {
  const s = slots.get(name)!, turn = ++s.asked
  const r = await fetch('/api/blob/' + name)
  if (!r.ok || r.status === 204) return // nothing received yet
  const v = s.bin ? await r.arrayBuffer() : await r.json()
  if (turn < s.shown) return // a later question has been answered already
  s.shown = turn
  batch(() => {
    s.write(v)
    s.stamp(Number(r.headers.get('X-At')) || wall())
  })
}
function slot(name: string, bin: boolean): Slot {
  let s = slots.get(name)
  if (!s) {
    s = createRoot(() => {
      const [read, write] = createSignal<unknown>(undefined, { equals: false })
      const [at, stamp] = createSignal(0)
      return { read, write: (v: unknown) => write(() => v), at, stamp, bin, asked: 0, shown: 0 }
    })
    slots.set(name, s)
    void pull(name)
  }
  return s
}
/** A shared data set by name, refreshed whenever the server gets a new one. */
export const data = <T>(name: string) => slot(name, false).read as Accessor<T | undefined>
export const binary = (name: string) => slot(name, true).read as Accessor<ArrayBuffer | undefined>
export const dataAt = (name: string) => slots.get(name)?.at() ?? 0

export const cityNow = createRoot(() => {
  const all = data<CityNow[]>('cities')
  const by = createMemo(() => new Map((all() ?? []).map((c) => [c.id, c])))
  return (id: number) => by().get(id)
})
/** Habits, beliefs and government, with the world as a whole under WLD where a source publishes it. */
export const living = createRoot(() => data<Record<string, Living>>('habits'))
/** Every figure about every country, whoever measured it. */
export const stats = createRoot(() => {
  const bank = data<Record<string, Stats>>('stats')
  return createMemo(() => {
    const a = bank(), b = living()
    if (!a || !b) return a
    const out: Record<string, Stats> = { ...a }
    for (const [iso, l] of Object.entries(b)) if (iso !== 'WLD') out[iso] = { ...out[iso], facts: { ...l.facts, ...out[iso]?.facts } }
    return out
  })
})

/** Emergency numbers of every country, asked for once, by whoever needs them first. */
export const safety = createRoot(() => {
  const [all, setAll] = createSignal<Safety>()
  let asked = false
  return () => {
    if (!asked) {
      asked = true
      get<Safety>('/api/safety').then(setAll, () => (asked = false))
    }
    return all()
  }
})

// ----------------------------------------------------------------- journal

/** What GIOS has done and noticed, oldest first. */
export const [journal, setJournal] = createSignal<Entry[]>([])
const write = (more: Entry[]) => setJournal(merge(journal(), more, 6000))
/** The song or programme each radio station says it is playing. */
export const [playing, setPlaying] = createSignal<{ id: string; title: string }>({ id: '', title: '' })

// ------------------------------------------------------------- selection

export const PAGES = ['overview', 'alerts', 'links', 'seismic', 'weather', 'fire', 'flights', 'flying', 'shipping', 'planet', 'space', 'society', 'politics', 'culture', 'life', 'food', 'industry', 'supply', 'markets', 'compare', 'power', 'networks', 'guide', 'radio', 'report', 'settings', 'system', 'log', 'about'] as const
export type Page = (typeof PAGES)[number]
/** What the user has set, kept in this browser and nowhere else. */
export interface Settings {
  start: Page; home: number // a city's number, or 0 to go by this computer's clock
  watch: number // km around home
  notify: boolean; volume: number
  follow: boolean // the globe shows what the open page is about
  text: number // size of everything around the globe, 1 is normal
  wide: number // of the page in pixels, or 0 for what suits it
  left: boolean; time: boolean; strip: boolean // panels that are shown
  lands: 'all' | 'top' | 'g20' // which countries the list on the left has
  folded: string[]; hidden: string[]; tiles: string[] // groups of the rail, pages and instruments put away
}
export const STANDARD: Readonly<Settings> = { start: 'overview', home: 0, watch: 500, notify: false, volume: 0.7, follow: true, text: 1, wide: 0, left: true, time: true, strip: true, lands: 'all', folded: [], hidden: [], tiles: [] }
const recall = <V extends object>(key: string, or: V): V => {
  try {
    return { ...or, ...(JSON.parse(localStorage.getItem(key) ?? '{}') as Partial<V>) }
  } catch {
    return { ...or }
  }
}
export const [settings, keepSettings] = createStore<Settings>(recall('gios.settings', STANDARD))
export function setSetting<K extends keyof Settings>(k: K, v: Settings[K]) {
  keepSettings(k as any, v as any)
  localStorage.setItem('gios.settings', JSON.stringify({ ...settings }))
}

const [page, movePage] = createSignal<Page>(PAGES.includes(settings.start) ? settings.start : 'overview')
export { page }
/** The country being looked at, by its three letters. Any country will do, not only the monitored ones. */
export const [theatre, setTheatre] = createSignal<string | null>(null)
export const [city, setCity] = createSignal<City | null>(null)
/** The street map replaces the globe while a city is open. */
export const [cityMap, setCityMap] = createSignal(false)
export const [selected, setSelected] = createSignal<string | null>(null)
export const [relation, setRelation] = createSignal<string | null>(null)

export const theatreInfo = createRoot(() => createMemo<Theatre | undefined>(() => boot()?.theatres.find((t) => t.iso3 === theatre())))
export const countryName = (iso?: string | null) => (iso && boot()?.countries[iso]) || ''
/** The open country's outline, centre and region. */
export const land = createRoot(() => {
  const [l] = createResource(theatre, (iso) => get<Land>(`/api/country/${iso}`).catch(() => undefined))
  return () => (l.latest?.iso3 === theatre() ? l.latest : undefined)
})
/** The name of what the pages are narrowed to, or nothing for the whole world. */
export const place = () => city()?.name ?? theatreInfo()?.name ?? countryName(theatre())
export const kindInfo = (k: Kind) => boot()?.kinds.find((x) => x.kind === k)
export const kindCode = (k: Kind) => kindInfo(k)?.code ?? 'NEW'

/** Puts a country on the list of watched ones or takes it off, in every window. The answer is empty, or says why it did not work. */
export async function watchLand(iso: string, yes: boolean): Promise<string> {
  const had = (boot()?.theatres ?? []).filter((t) => t.added).map((t) => t.iso3)
  try {
    const r = await fetch('/api/watch', { method: 'POST', headers: { 'X-GIOS': '1' }, body: JSON.stringify(yes ? [...had, iso] : had.filter((x) => x !== iso)) })
    if (!r.ok) return (await r.json().catch(() => null))?.error ?? `The server answered ${r.status}.`
    if (!yes && city()?.iso3 === iso) chooseCity(null)
    setBoot(await get<Boot>('/api/boot'))
    return ''
  } catch {
    return 'GIOS did not answer.'
  }
}

export function chooseTheatre(iso: string | null) {
  batch(() => {
    setCity(null)
    setCityMap(false)
    setTheatre(iso)
  })
}
export function chooseCity(c: City | null) {
  batch(() => {
    if (c) setTheatre(c.iso3)
    if (c?.id !== city()?.id) setCityMap(false)
    setCity(c)
  })
}
export function chooseEvent(id: string | null) {
  batch(() => {
    setSelected(id)
    if (id && city() && !near(events.get(id), city()!)) (setCity(null), setCityMap(false))
  })
}

/** Shows a link on the globe, which the city map would hide. */
export function chooseRelation(id: string | null) {
  batch(() => {
    setRelation(id)
    if (id) setCityMap(false)
  })
}

// --------------------------------------------------------------- filters

export const WINDOWS = [6, 24, 72, 168] as const
/** How many hours an event stays on the globe after it was last active. */
export const [hours, setHours] = createSignal<number>(24)
export const [kinds, setKinds] = createSignal<ReadonlySet<Kind> | null>(null)
export const [minLevel, setMinLevel] = createSignal<Level>(0)

export const kindOn = (k: Kind) => kinds()?.has(k) ?? true
export function toggleKind(k: Kind, all: Kind[]) {
  const s = new Set(kinds() ?? all)
  if (!s.delete(k)) s.add(k)
  setKinds(s.size === 0 || s.size === all.length ? null : s)
}
export function soloKind(k: Kind) {
  const only = kinds()
  setKinds(only?.size === 1 && only.has(k) ? null : new Set([k]))
}

/** Whether an event was going on in the hours before t. */
export const activeAt = (e: Ev, t: number, h = hours()) => e.t0 <= t && (e.open || Math.max(e.t0, e.t1) >= t - h * 3600)

const CITY_KM = 400
export const near = (e: Ev | undefined, c: City, km = CITY_KM) => !!e?.geo && distance(e.lat, e.lon, c.lat, c.lon) <= km
export function inScope(e: Ev): boolean {
  const c = city()
  if (c) return near(e, c)
  const t = theatre()
  return !t || e.iso3 === t
}

const slowTime = () => playhead() ?? beat()

/** What is over stays on the map for a time, but it is no longer an alert. */
const quiet = new WeakMap<Ev, Ev>()
function calmed(e: Ev): Ev {
  let c = quiet.get(e)
  if (!c) quiet.set(e, (c = { ...e, level: 0, worst: e.worst ?? { level: e.level, why: e.why ?? '' } }))
  return c
}

/** Events going on at the time shown, for the whole world, before filters. */
export const activeAll = createRoot(() =>
  createMemo(() => {
    rev()
    const t = slowTime()
    const h = hours()
    const out: Ev[] = []
    for (const e of events.values()) if (activeAt(e, t, h)) out.push(e.level && isOver(e, t) ? calmed(e) : e)
    return out
  }),
)
/** How many newsrooms are followed, and which of them had no story in the time shown. */
export const newsrooms = createRoot(() =>
  createMemo(() => {
    const heard = new Set(activeAll().filter((e) => e.kind === 'news').map((e) => e.tag))
    const all = boot()?.outlets ?? []
    return { all: all.length, quiet: all.filter((o) => !heard.has(o)) }
  }),
)
export const scoped = createRoot(() => createMemo(() => activeAll().filter((e) => inScope(e) && kindOn(e.kind) && e.level >= minLevel())))

export const serious = (a: Ev, b: Ev) => b.level - a.level || Math.max(b.t0, b.open ? 0 : b.t1) - Math.max(a.t0, a.open ? 0 : a.t1) || (a.id < b.id ? -1 : 1)
export const alerts = createRoot(() => createMemo(() => scoped().filter((e) => e.level >= 1 && e.kind !== 'news').sort(serious)))

export interface Tally { n: number; top: Level; by: [number, number, number, number] }
/** Per kind: how many are active and how serious the worst one is. */
export const tallies = createRoot(() =>
  createMemo(() => {
    const out = new Map<Kind, Tally>()
    for (const e of activeAll()) {
      if (!inScope(e)) continue
      let t = out.get(e.kind)
      if (!t) out.set(e.kind, (t = { n: 0, top: 0, by: [0, 0, 0, 0] }))
      t.n++
      t.by[e.level]++
      if (e.level > t.top) t.top = e.level
    }
    return out
  }),
)
/** Per monitored country: counts by level. */
export const byCountry = createRoot(() =>
  createMemo(() => {
    const out = new Map<string, [number, number, number, number]>()
    for (const e of activeAll()) {
      if (!e.iso3 || e.kind === 'news') continue
      let t = out.get(e.iso3)
      if (!t) out.set(e.iso3, (t = [0, 0, 0, 0]))
      t[e.level]++
    }
    return out
  }),
)

/** Relations worth drawing: the engine's findings, never its rejects, and always the one being looked at. */
export const drawn = createRoot(() =>
  createMemo<Relation[]>(() => {
    const a = analysis()
    if (!a) return []
    const t = slowTime()
    return a.relations.filter((r) => r.grade !== 'chance' && (r.id === relation() || (r.t <= t && r.t > t - Math.max(72, hours()) * 3600)))
  }),
)

// ------------------------------------------------------------ acknowledge

const [acked, setAcked] = createSignal<ReadonlySet<string>>(new Set(JSON.parse(localStorage.getItem('gios.acked') ?? '[]') as string[]))
const ackKey = (e: Ev) => `${e.id}|${e.level}`
/** Acknowledging lasts until the event becomes more serious. */
export const isAcked = (e: Ev) => acked().has(ackKey(e))
export function acknowledge(list: Ev[]) {
  const s = new Set(acked())
  for (const e of list) s.add(ackKey(e))
  const keep = [...s].slice(-3000)
  localStorage.setItem('gios.acked', JSON.stringify(keep))
  setAcked(new Set(keep))
}

// -------------------------------------------------------------- settings

export interface Layers {
  base: 'tactical' | 'satellite' | 'relief'
  field: 'none' | 'temp' | 'rain' | 'wind' | 'press'
  clouds: boolean; night: boolean; borders: boolean; wind: boolean; isobars: boolean; aurora: boolean
  fires: boolean; flights: boolean; sats: boolean; links: boolean; labels: boolean; graticule: boolean
  plates: boolean; volcanoes: boolean; airports: boolean; sigmets: boolean; sea: boolean; marks: boolean
  ships: boolean; harbours: boolean; exchanges: boolean; grids: boolean; works: boolean; heritage: boolean
  /** One set of satellite measurements laid over the map, and one fact by which countries are shaded. */
  overlay: string; shade: string
}
const defaults: Layers = {
  base: 'tactical', field: 'none', clouds: true, night: true, borders: true, wind: true, isobars: false, aurora: true,
  fires: true, flights: true, sats: false, links: true, labels: true, graticule: true,
  plates: false, volcanoes: false, airports: false, sigmets: false, sea: false, marks: true, ships: false, harbours: false, exchanges: false, grids: false, works: false, heritage: false, overlay: '', shade: '',
}
const [chosen, setChosen] = createStore<Layers>(recall('gios.layers', defaults))
/** The weather and the traffic make way where countries are what matters. */
const CLEAR: Partial<Layers> = { clouds: false, wind: false, fires: false, flights: false, marks: false, links: false }
/** What each page adds to the globe or clears away while it is open. */
export const PAGE_LAYERS: Partial<Record<Page, Partial<Layers>>> = {
  seismic: { plates: true, volcanoes: true, wind: false, fires: false, flights: false },
  weather: { sea: true, flights: false, fires: false },
  fire: { flights: false, wind: true },
  flights: { flights: true, marks: false, links: false, fires: false, wind: false, clouds: false },
  flying: { airports: true, sigmets: true, flights: true, fires: false, wind: false },
  shipping: { ships: true, harbours: true, marks: false, links: false, fires: false, flights: false, wind: false, clouds: false },
  planet: { overlay: 'sst', clouds: false, wind: false, fires: false, flights: false, aurora: false },
  space: { sats: true, aurora: true, flights: false, fires: false, wind: false },
  society: { flights: false, wind: false, fires: false },
  politics: { shade: 'regime', ...CLEAR },
  culture: { shade: 'faith', heritage: true, ...CLEAR },
  life: { shade: 'happy', ...CLEAR },
  food: { shade: 'hunger', ...CLEAR },
  industry: { shade: '', works: true, ...CLEAR },
  supply: { shade: '', harbours: true, ...CLEAR },
  compare: { shade: 'gdpPerCapita', ...CLEAR },
  markets: { exchanges: true, marks: false, links: false, fires: false, flights: false, wind: false, clouds: false },
  power: { grids: true, marks: false, links: false, fires: false, flights: false, wind: true, clouds: false },
  guide: { shade: 'advice', clouds: false, wind: false, fires: false, flights: false },
}
/** Changes made by hand while a page is open. They last until another page is opened. */
const [byPage, setByPage] = createSignal<Partial<Layers>>({})
const preset = (k: keyof Layers): unknown => {
  if (!settings.follow) return undefined
  const own = byPage()
  return k in own ? own[k] : PAGE_LAYERS[page()]?.[k]
}
/** The layers as they stand: what the user chose, changed by the open page if that is wanted. */
export const layers = new Proxy(chosen, { get: (_, k) => preset(k as keyof Layers) ?? chosen[k as keyof Layers] }) as Readonly<Layers>
export const layerList = (): Layers => Object.fromEntries((Object.keys(defaults) as (keyof Layers)[]).map((k) => [k, layers[k]])) as unknown as Layers
export function setLayer<K extends keyof Layers>(k: K, v: Layers[K]) {
  if (settings.follow && k in (PAGE_LAYERS[page()] ?? {})) return void setByPage({ ...byPage(), [k]: v })
  setChosen(k as any, v as any)
  localStorage.setItem('gios.layers', JSON.stringify({ ...chosen }))
}
export function setPage(p: Page) {
  batch(() => {
    if (p !== page()) setByPage({})
    movePage(p)
  })
}
/** Follows a reference from the journal: an event, a link, a country or a page. */
export function follow(ref?: string) {
  if (!ref) return
  const [what, id] = [ref.slice(0, ref.indexOf(':')), ref.slice(ref.indexOf(':') + 1)]
  if (what === 'page') setPage(id as Page)
  else if (what === 'guide') batch(() => (chooseTheatre(id), setPage('guide')))
  else if (what === 'rel') batch(() => (setPage('links'), chooseRelation(id)))
  else if (what === 'plane') batch(() => (setPlane(id), setAirView('air'), setPage('flights')))
  else if (what === 'strait') batch(() => (setStrait(id), setSeaView('straits'), setPage('shipping')))
  else if (what === 'price') batch(() => (setQuote(id), setMarketView('prices'), setPage('markets')))
  else if (what === 'money') batch(() => (setMoney(id), setMarketView('money'), setPage('markets')))
  else if (what === 'land') batch(() => (chooseTheatre(id), setMarketView('lands'), setPage('markets')))
  else chooseEvent(ref)
}

// ------------------------------------------------------------- connection

export async function connect() {
  const b = await get<Boot>('/api/boot')
  batch(() => {
    setBoot(b)
    setFeeds([])
  })
  const load = async () => {
    const [s, a, r, l] = await Promise.all([
      get<{ feeds: Feed[]; cut: number }>('/api/sources'),
      get<Analysis | null>('/api/analysis'),
      get<{ days: string[] | null; desk: Desk }>('/api/reports'),
      get<Entry[] | null>('/api/log'),
    ])
    batch(() => {
      setFeeds(reconcile(s.feeds, { key: 'id' }))
      setCut(s.cut)
      setAnalysis(a)
      setDesk(r.desk)
      setReportDays(r.days ?? [])
      if (l?.length && l.at(-1)!.id < (journal().at(-1)?.id ?? 0)) setJournal([]) // the program was started anew
      write(l ?? [])
    })
  }
  const es = new EventSource('/api/stream')
  let calls = 0
  const hello = async (at: number) => {
    const call = ++calls
    const back = link() === 'lost'
    try {
      if (back && (await get<Boot>('/api/boot')).build !== boot()?.build) return location.reload() // another program answers, and these pages may not fit it
      if (at !== seq) await resync()
      await load()
    } catch { // the line is open but the server did not answer, so ask again
      if (call === calls) setTimeout(() => call === calls && void hello(-2), 2000)
      return setLink('lost')
    }
    if (back) for (const name of slots.keys()) void pull(name)
    setLink('live')
  }
  es.addEventListener('hello', (m) => void hello(JSON.parse(m.data).seq))
  es.addEventListener('delta', (m) => apply(JSON.parse(m.data)))
  es.addEventListener('health', (m) => {
    const f = JSON.parse(m.data) as Feed
    const i = feeds.findIndex((x) => x.id === f.id)
    if (i >= 0) setFeeds(i, reconcile(f))
  })
  es.addEventListener('line', (m) => setCut(JSON.parse(m.data).cut))
  es.addEventListener('blob', (m) => {
    const { name } = JSON.parse(m.data)
    if (slots.has(name)) void pull(name)
  })
  es.addEventListener('boot', () => void get<Boot>('/api/boot').then(setBoot, () => {})) // the list of countries has changed
  es.addEventListener('analysis', () => void get<Analysis | null>('/api/analysis').then(setAnalysis, () => {}))
  es.addEventListener('report', () => void refreshReports())
  es.addEventListener('log', (m) => write(JSON.parse(m.data)))
  es.addEventListener('tick', (m) => { const t = JSON.parse(m.data) as Tick; for (const f of tickers) f(t) })
  es.addEventListener('playing', (m) => setPlaying(JSON.parse(m.data)))
  es.onerror = () => setLink('lost')
}
export async function refreshReports() {
  const r = await get<{ days: string[] | null; desk: Desk }>('/api/reports')
  batch(() => {
    setDesk(r.desk)
    setReportDays(r.days ?? [])
  })
}
