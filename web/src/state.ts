/**
 * Everything the interface knows, in one place. The server sends a full
 * picture once and then only changes. Filtering, scrubbing through time and
 * ranking all happen here, so they answer at once.
 */
import { batch, createMemo, createRoot, createSignal, untrack, type Accessor } from 'solid-js'
import { createStore, reconcile } from 'solid-js/store'
import type { Analysis, Boot, City, CityNow, Desk, Ev, Feed, Kind, Level, Relation, Stats, Theatre } from './lib/types'
import { distance } from './lib/sphere'
import { isOver } from './lib/spell'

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
/** Changes whenever one of these feeds delivers, so charts refresh with their data. */
export const fed = (...ids: string[]) => feeds.filter((f) => ids.includes(f.id)).map((f) => f.last).join()

/**
 * Who speaks for each kind of event. One feed of every group is needed: with a
 * whole group silent, an empty list says nothing about the world.
 */
const SPEAKS: Record<Kind, string[][]> = {
  quake: [['usgs', 'emsc']], tsunami: [['tsu-pac'], ['tsu-us']], volcano: [['gvp', 'hans']], storm: [['gdacs', 'nhc']], flood: [['gdacs'], ['wmo']], weather: [['nws'], ['wmo']],
  fire: [['firms', 'eonet']], air: [['openmeteo-air']], drought: [['gdacs']], space: [['swpc-kp'], ['swpc-xray']], outage: [['ioda']], unrest: [['gdelt']], health: [['who']],
  object: [['cad'], ['fireball']], news: [['news']],
}
const fresh = (f: Feed, t: number) => f.last > 0 && t - f.last <= Math.max(4 * f.every, 3600)
/** Live feeds that have not delivered lately. */
export const silent = createRoot(() => createMemo(() => feeds.filter((f) => f.every > 0 && f.state !== 'idle' && !fresh(f, beat()))))
/** Still on its very first request, which is normal in the first minute. */
const early = (f: Feed) => !f.last && !f.fails && (f.state === 'waiting' || f.state === 'running')
export type Hush = 'waiting' | 'silent'
/** Kinds of event that GIOS cannot see right now, which is not the same as calm. */
export const blind = createRoot(() =>
  createMemo<ReadonlyMap<Kind, Hush>>(() => {
    const off = new Map(silent().map((f) => [f.id, f]))
    const out = new Map<Kind, Hush>()
    if (live()) for (const k of Object.keys(SPEAKS) as Kind[]) {
      const lost = SPEAKS[k].filter((g) => g.every((id) => off.has(id)))
      if (lost.length) out.set(k, lost.every((g) => g.some((id) => early(off.get(id)!))) ? 'waiting' : 'silent')
    }
    return out
  }),
)
/** Set while no feed at all has delivered lately, as without internet. */
export const hushed = createRoot(() =>
  createMemo<Hush | null>(() => {
    const quiet = silent()
    if (!quiet.length || quiet.length < feeds.filter((f) => f.every > 0 && f.state !== 'idle').length) return null
    return quiet.filter(early).length * 2 > quiet.length ? 'waiting' : 'silent'
  }),
)
/** What stands where a list is empty: the calm words only if someone would have told otherwise. */
export const none = (calm: string, ...of: Kind[]) => {
  const why = of.map((k) => blind().get(k))
  return why.includes('silent') ? 'Not known right now: a feed that would tell has not answered lately.' : why.includes('waiting') ? 'Waiting for the first answer.' : calm
}
export const [analysis, setAnalysis] = createSignal<Analysis | null>(null)
export const [desk, setDesk] = createSignal<Desk>()
export const [reportDays, setReportDays] = createSignal<string[]>([])

interface Slot { read: Accessor<unknown>; write: (v: unknown) => void; at: Accessor<number>; stamp: (t: number) => void; bin: boolean }
const slots = new Map<string, Slot>()

async function pull(name: string) {
  const s = slots.get(name)!
  const r = await fetch('/api/blob/' + name)
  if (!r.ok || r.status === 204) return // nothing received yet
  const v = s.bin ? await r.arrayBuffer() : await r.json()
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
      return { read, write: (v: unknown) => write(() => v), at, stamp, bin }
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
export const stats = createRoot(() => data<Record<string, Stats>>('stats'))

// ------------------------------------------------------------- selection

export type Page = 'alerts' | 'links' | 'seismic' | 'weather' | 'fire' | 'space' | 'society' | 'report' | 'system'
export const [page, setPage] = createSignal<Page>('alerts')
export const [theatre, setTheatre] = createSignal<string | null>(null)
export const [city, setCity] = createSignal<City | null>(null)
/** The street map replaces the globe while a city is open. */
export const [cityMap, setCityMap] = createSignal(false)
export const [selected, setSelected] = createSignal<string | null>(null)
export const [relation, setRelation] = createSignal<string | null>(null)

export const theatreInfo = createRoot(() => createMemo<Theatre | undefined>(() => boot()?.theatres.find((t) => t.iso3 === theatre())))
export const countryName = (iso?: string) => (iso && boot()?.countries[iso]) || ''
export const kindInfo = (k: Kind) => boot()?.kinds.find((x) => x.kind === k)
export const kindCode = (k: Kind) => kindInfo(k)?.code ?? 'NEW'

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
}
const defaults: Layers = {
  base: 'tactical', field: 'none', clouds: true, night: true, borders: true, wind: true, isobars: false, aurora: true,
  fires: true, flights: true, sats: false, links: true, labels: true, graticule: true,
}
const saved = (() => {
  try {
    return JSON.parse(localStorage.getItem('gios.layers') ?? '{}') as Partial<Layers>
  } catch {
    return {}
  }
})()
export const [layers, setLayerStore] = createStore<Layers>({ ...defaults, ...saved })
export function setLayer<K extends keyof Layers>(k: K, v: Layers[K]) {
  setLayerStore(k as any, v as any)
  localStorage.setItem('gios.layers', JSON.stringify({ ...layers }))
}

// ------------------------------------------------------------- connection

export async function connect() {
  const b = await get<Boot>('/api/boot')
  batch(() => {
    setBoot(b)
    setFeeds([])
  })
  const load = async () => {
    const [s, a, r] = await Promise.all([
      get<{ feeds: Feed[] }>('/api/sources'),
      get<Analysis | null>('/api/analysis'),
      get<{ days: string[] | null; desk: Desk }>('/api/reports'),
    ])
    batch(() => {
      setFeeds(reconcile(s.feeds, { key: 'id' }))
      setAnalysis(a)
      setDesk(r.desk)
      setReportDays(r.days ?? [])
    })
  }
  const es = new EventSource('/api/stream')
  let calls = 0
  const hello = async (at: number) => {
    const call = ++calls
    const back = link() === 'lost'
    try {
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
  es.addEventListener('blob', (m) => {
    const { name } = JSON.parse(m.data)
    if (slots.has(name)) void pull(name)
  })
  es.addEventListener('analysis', () => void get<Analysis | null>('/api/analysis').then(setAnalysis, () => {}))
  es.addEventListener('report', () => void refreshReports())
  es.onerror = () => setLink('lost')
}
export async function refreshReports() {
  const r = await get<{ days: string[] | null; desk: Desk }>('/api/reports')
  batch(() => {
    setDesk(r.desk)
    setReportDays(r.days ?? [])
  })
}
