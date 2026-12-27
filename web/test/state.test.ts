import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import type { City, Ev } from '../src/lib/types'
import { gutenberg } from '../src/lib/law'

const kept = new Map<string, string>()
vi.stubGlobal('localStorage', { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) })
// No server here: only the two made-up countries the population test needs.
const fact = (v: number, y: number) => ({ v, y })
const COUNTRIES = { AAA: { facts: { pop: fact(1_000_000, 2025), growth: fact(2, 2025) } }, BBB: { facts: { pop: fact(2_000_000, 2025) } } }
vi.stubGlobal('fetch', async (url: string) => (url === '/api/blob/stats' ? Response.json(COUNTRIES) : new Response(null, { status: 204 })))
vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {} }))
vi.useFakeTimers({ now: Date.UTC(2026, 11, 24, 18, 0, 0) })

let s: typeof import('../src/state')
let people: typeof import('../src/lib/people')
beforeAll(async () => {
  s = await import('../src/state')
  people = await import('../src/lib/people')
})

const T = Date.UTC(2026, 11, 24, 18, 0, 0) / 1000
let n = 0
const ev = (o: Partial<Ev>): Ev => ({ id: `e${++n}`, src: 'usgs', kind: 'quake', title: '', t0: T - 600, t1: T - 600, level: 0, lat: 0, lon: 0, geo: true, ...o }) as Ev
const load = (...l: Ev[]) => {
  s.events.clear()
  for (const e of l) s.events.set(e.id, e)
  s.setRev(s.rev() + 1)
}
const jakarta = { id: 1, name: 'Jakarta', iso3: 'IDN', lat: -6.2, lon: 106.85 } as City

beforeEach(() => {
  s.chooseEvent(null)
  s.chooseTheatre(null)
  s.setPlayhead(null)
  s.setKinds(null)
  s.setMinLevel(0)
  s.setHours(24)
})

describe('what is shown', () => {
  it('keeps a country view to that country and a city view to its surroundings', () => {
    load(
      ev({ id: 'bandung', iso3: 'IDN', lat: -6.9, lon: 107.6, level: 1 }),
      ev({ id: 'papua', iso3: 'IDN', lat: -2.5, lon: 140.7, level: 1 }),
      ev({ id: 'tokyo', iso3: 'JPN', lat: 35.7, lon: 139.7, level: 2 }),
    )
    expect(s.alerts().map((e) => e.id)).toEqual(['tokyo', 'bandung', 'papua'])
    s.chooseTheatre('IDN')
    expect(s.alerts().map((e) => e.id)).toEqual(['bandung', 'papua'])
    s.chooseCity(jakarta)
    expect(s.theatre()).toBe('IDN')
    expect(s.alerts().map((e) => e.id)).toEqual(['bandung'])
  })
  it('ranks by seriousness first, then by how recent', () => {
    load(ev({ id: 'old', level: 3, t0: T - 9000, t1: T - 9000 }), ev({ id: 'new', level: 2, t0: T - 60, t1: T - 60 }), ev({ id: 'newer', level: 3, t0: T - 30, t1: T - 30 }), ev({ id: 'quiet', level: 0 }))
    expect(s.alerts().map((e) => e.id)).toEqual(['newer', 'old', 'new'])
  })
  it('stops counting a spell as an alert once it is over, except in a replay of that time', () => {
    const smog = ev({ id: 'smog', kind: 'air', level: 2, why: 'Very unhealthy', t0: T - 30 * 3600, t1: T - 10 * 3600 })
    const quake = ev({ id: 'quake', level: 2, t0: T - 10 * 3600, t1: T - 10 * 3600 })
    load(smog, quake)
    expect(s.alerts().map((e) => e.id)).toEqual(['quake']) // over at once, and still news today
    expect(s.activeAll().find((e) => e.id === 'smog')).toMatchObject({ level: 0, worst: { level: 2 } }) // still on the map
    expect(s.tallies().get('air')!.by).toEqual([1, 0, 0, 0])
    s.setPlayhead(T - 20 * 3600)
    expect(s.alerts().map((e) => e.id)).toEqual(['smog'])
  })
  it('replays an event at its strongest and returns to how it stands now', () => {
    load(ev({ id: 'storm', kind: 'storm', level: 1, why: 'Winds of 45 kt', mag: 131, now: 45, open: true, t0: T - 5 * 86400, t1: T, worst: { level: 3, why: 'Winds up to 131 kt' } }), ev({ id: 'quake', level: 2 }))
    expect(s.alerts().map((e) => [e.id, e.level])).toEqual([['quake', 2], ['storm', 1]])
    s.setPlayhead(T - 2 * 86400)
    expect(s.alerts().map((e) => [e.id, e.level, e.why, e.now])).toEqual([['storm', 3, 'Winds up to 131 kt', undefined]])
    s.setPlayhead((p) => p! + 3600)
    expect(s.alerts()[0].level).toBe(3)
    s.setPlayhead(null)
    expect(s.event('storm')).toMatchObject({ level: 1, now: 45, why: 'Winds of 45 kt' })
  })
  it('never lists headlines as alerts', () => {
    load(ev({ kind: 'news', level: 3 }))
    expect(s.alerts()).toHaveLength(0)
  })
  it('replays any moment: later events vanish and older ones return', () => {
    load(ev({ id: 'now', level: 1 }), ev({ id: 'week', level: 1, t0: T - 7 * 86400, t1: T - 7 * 86400 }), ev({ id: 'long', kind: 'volcano', level: 1, t0: T - 20 * 86400, t1: T, open: true }))
    expect(s.alerts().map((e) => e.id).sort()).toEqual(['long', 'now'])
    s.setPlayhead(T - 7 * 86400 + 3600)
    expect(s.alerts().map((e) => e.id).sort()).toEqual(['long', 'week'])
  })
  it('filters by kind and level, and clears itself when everything is on', () => {
    load(ev({ id: 'q', level: 1 }), ev({ id: 'f', kind: 'fire', open: true, level: 2 }))
    s.toggleKind('quake', ['quake', 'fire'])
    expect(s.alerts().map((e) => e.id)).toEqual(['f'])
    s.toggleKind('quake', ['quake', 'fire'])
    expect(s.kinds()).toBeNull()
    s.setMinLevel(2)
    expect(s.alerts().map((e) => e.id)).toEqual(['f'])
  })
  it('counts per country and per kind', () => {
    load(ev({ iso3: 'IDN', level: 1 }), ev({ iso3: 'IDN', level: 3, kind: 'air', open: true }), ev({ iso3: 'JPN', level: 0 }))
    expect(s.byCountry().get('IDN')).toEqual([0, 1, 0, 1])
    expect(s.tallies().get('air')).toEqual({ n: 1, top: 3, by: [0, 0, 0, 1] })
  })
  it('draws recent links, and an old one only while it is being looked at', () => {
    const r = { id: 'old', a: 'a', b: 'b', grade: 'stated', rule: 'tsunami', lag: 60, km: 5, statement: '', for: [], against: [], t: T - 9 * 86400 }
    s.setAnalysis({ at: T, relations: [r, { ...r, id: 'new', t: T - 3600 }, { ...r, id: 'luck', grade: 'chance', t: T - 3600 }] } as never)
    const ids = () => s.drawn().map((x) => x.id)
    expect(ids()).toEqual(['new'])
    s.setCityMap(true)
    s.chooseRelation('old')
    expect([ids(), s.cityMap()]).toEqual([['old', 'new'], false])
    s.chooseRelation(null)
    expect(ids()).toEqual(['new'])
  })
  it('leaves a city when an event far away is opened', () => {
    load(ev({ id: 'far', iso3: 'JPN', lat: 35.7, lon: 139.7 }), ev({ id: 'close', iso3: 'IDN', lat: -6.9, lon: 107.6 }))
    s.chooseCity(jakarta)
    s.chooseEvent('close')
    expect(s.city()?.name).toBe('Jakarta')
    s.chooseEvent('far')
    expect(s.city()).toBeNull()
  })
})

describe('silence is not calm', () => {
  const feed = (id: string, age: number, o = {}) => ({ id, name: id, org: '', class: '', home: '', terms: '', every: 600, state: 'ok', last: age < 0 ? 0 : T - age, next: 0, took: 0, count: 0, fails: 0, ...o })
  const all = ['usgs', 'emsc', 'tsu-pac', 'tsu-us', 'gvp', 'hans', 'gdacs', 'nhc', 'nws', 'wmo', 'firms', 'eonet', 'openmeteo-air', 'swpc-kp', 'swpc-xray', 'ioda', 'gdelt', 'who', 'cad', 'fireball', 'news']
  const set = (age: Record<string, number>) => s.setFeeds(all.map((id) => feed(id, age[id] ?? 60)) as never)
  it('flags a kind only when nobody is left who would tell', () => {
    set({})
    expect([...s.blind().keys()]).toEqual([])
    set({ emsc: -1 }) // the other earthquake feed still answers
    expect([...s.blind().keys()]).toEqual([])
    set({ emsc: -1, usgs: 86400 })
    expect([...s.blind().keys()]).toEqual(['quake'])
    set({ 'tsu-us': 7200 }) // each centre covers its own ocean
    expect([[...s.blind()], s.hushed()]).toEqual([[['tsunami', 'silent']], null])
    expect([s.none('None issued.', 'tsunami'), s.none('None listed.', 'volcano')]).toEqual([expect.stringMatching(/^Not known/), 'None listed.'])
  })
  it('tells a first launch from a lost connection', () => {
    s.setFeeds([feed('usgs', -1, { state: 'running' }), feed('emsc', -1, { state: 'waiting' }), feed('gdelt', -1, { state: 'running' })] as never)
    expect([s.hushed(), s.blind().get('quake'), s.none('None.', 'quake')]).toEqual(['waiting', 'waiting', 'Waiting for the first answer.'])
    expect(s.asleep('usgs', 'gdelt')).toBe(false) // nothing is late yet
    s.setFeeds([feed('usgs', -1, { state: 'failing', fails: 1 }), feed('emsc', -1, { state: 'running', fails: 1 }), feed('gdelt', -1)] as never)
    expect([s.hushed(), s.blind().get('quake'), s.none('None.', 'quake')]).toEqual(['silent', 'silent', expect.stringMatching(/^Not known/)])
    expect(s.asleep('usgs')).toBe(true)
    s.setFeeds([feed('usgs', 30), feed('gdelt', -1, { state: 'failing', fails: 9 })] as never)
    expect([s.hushed(), s.blind().get('unrest'), s.blind().has('quake')]).toEqual([null, 'silent', false])
    // The morning after: what is known is old, but nobody has failed to answer yet.
    s.setFeeds([feed('usgs', 30_000, { state: 'waiting' }), feed('emsc', 30_000, { state: 'running' })] as never)
    expect([s.hushed(), s.blind().get('quake')]).toEqual(['waiting', 'silent'])
    s.setFeeds([feed('usgs', 30_000, { state: 'failing', fails: 1 }), feed('emsc', 30_000, { state: 'running', fails: 1 })] as never)
    expect(s.hushed()).toBe('silent')
  })
  it('does not call the woods quiet before it can tell a wildfire from a gas flare', () => {
    const week = (o: object) => { s.setFeeds([feed('firms', 60), feed('firms-week', -1, { every: 0, ...o })] as never); return s.blind().get('fire') }
    expect([week({ state: 'running' }), week({ state: 'failing', fails: 2 }), week({ state: 'done', last: T })]).toEqual(['waiting', 'silent', undefined])
    set({ firms: 86400 }) // the other list of fires holds only the largest
    expect(s.blind().get('fire')).toBe('silent')
  })
  it('does not take a list of one region for the world', () => {
    set({ gvp: -1, gdacs: -1 }) // the US volcano and hurricane centres still answer
    expect([...s.blind().keys()].sort()).toEqual(['drought', 'flood', 'storm', 'volcano'])
  })
  it('counts a feed as down only after a second failure', () => {
    const f = (o: object) => s.inTrouble(feed('usgs', 60, o) as never)
    expect([f({}), f({ state: 'failing', fails: 1 }), f({ state: 'failing', fails: 2 }), f({ state: 'running', fails: 2 }), f({ state: 'resting', next: T + 8 * 3600 }), f({ state: 'idle', fails: 3 })]).toEqual([false, false, true, true, true, false])
    // Told to wait a minute: only bad if there is nothing yet, or if it goes on and on.
    expect([f({ state: 'resting', last: T - 660, next: T + 60 }), f({ state: 'resting', last: 0, next: T + 60 }), f({ state: 'resting', last: T - 2400, next: T + 60 })]).toEqual([false, true, true])
  })
  it('counts the feeds that keep coming, not the one-off readings', () => {
    s.setFeeds([feed('usgs', 60), feed('usgs-year', 60, { every: 0, state: 'done' }), feed('emsc-live', 60, { every: 0, live: true }), feed('metar', -1, { state: 'idle' })] as never)
    expect(s.liveFeeds().map((f) => f.id)).toEqual(['usgs', 'emsc-live', 'metar'])
  })
  it('does not complain about a feed that waits for a key', () => {
    s.setFeeds([feed('usgs', 60), feed('ships-world', -1, { every: 60, state: 'off', fails: 3 })] as never)
    expect([s.silent().length, s.hushed(), s.feeds.filter(s.inTrouble).length, s.feeds.filter(s.awake).length, s.liveFeeds().length]).toEqual([0, null, 0, 1, 1])
  })
  it('tells a dead line from a few broken feeds, and never calls a silent feed a working one', () => {
    const state = () => [s.cutOff(), s.feeds.filter(s.works).length]
    s.setFeeds([feed('a', 60), feed('b', 60), feed('c', 60), feed('routes', 60, { own: true })] as never)
    expect(state()).toEqual([0, 4])
    // One broken answer with fresh data at hand is no loss. A feed that has never answered does not work yet.
    s.setFeeds([feed('a', 60, { state: 'failing', fails: 1 }), feed('b', -1), feed('c', 60)] as never)
    expect(state()).toEqual([0, 2])
    // The morning after, without internet: one try has failed so far, and what there is dates from yesterday.
    s.setFeeds([feed('a', 30_000, { state: 'failing', fails: 1 }), feed('b', 30_000, { state: 'failing', fails: 1 }), feed('slow', 30_000, { every: 86_400 }), feed('routes', 60, { own: true })] as never)
    expect(state()).toEqual([2, 2])
    expect([s.stale('a'), s.stale('slow'), s.stale('b'), s.newest()]).toEqual(['8.3 h', '', '8.3 h', T - 30_000])
    s.setFeeds([feed('a', 60), feed('b', -1, { state: 'failing', fails: 3 })] as never)
    expect([s.stale('a'), s.stale('b')]).toEqual(['', '']) // what never came has no age
  })
  it('leaves out feeds that rest on purpose, and says nothing about replays', () => {
    s.setFeeds([feed('opensky', -1, { state: 'idle' }), feed('usgs-year', -1, { every: 0 }), feed('usgs', -1)] as never)
    expect(s.silent().map((f) => f.id)).toEqual(['usgs'])
    s.setPlayhead(T - 5 * 86400)
    expect(s.blind().size).toBe(0)
  })
})

describe('acknowledging', () => {
  it('holds until the event becomes more serious, and across restarts', () => {
    const e = ev({ id: 'storm', kind: 'storm', level: 2 })
    expect(s.isAcked(e)).toBe(false)
    s.acknowledge([e])
    expect(s.isAcked(e)).toBe(true)
    expect(s.isAcked({ ...e, level: 3 })).toBe(false)
    expect(JSON.parse(kept.get('gios.acked')!)).toContain('storm|2')
  })
})

describe('people', () => {
  it('carries official counts forward at the latest growth rate', async () => {
    await vi.waitFor(() => expect(s.stats()).toBeTruthy())
    const mid = (y: number) => Date.UTC(y, 6, 1) / 1000 // official counts are mid-year
    expect(people.population('AAA', mid(2025))).toBeCloseTo(1_000_000, 0)
    expect(people.population('AAA', mid(2026))! / 1000).toBeCloseTo(1020, 1)
    expect(people.population('BBB', mid(2030))).toBe(2_000_000) // no growth rate, no change
    expect(people.worldPopulation(mid(2026))! / 1000).toBeCloseTo(3020, 1)
    expect(people.daily('AAA', mid(2026))).toBeCloseTo(55.3, 0)
    expect([people.rank('AAA', mid(2026)), people.rank('BBB', mid(2026))]).toEqual([2, 1])
    expect(people.population('CCC', mid(2026))).toBeNull() // no figures means no guess
  })
})

describe('earthquake statistics', () => {
  it('recovers the slope a catalogue was made with', () => {
    // Magnitudes from a perfect Gutenberg-Richter law, rounded to one decimal.
    for (const b of [0.8, 1, 1.2]) {
      const list = Array.from({ length: 4000 }, (_, i) => ev({ mag: Math.round((4.45 - Math.log10((i + 0.5) / 4000) / b) * 10) / 10 }))
      const law = gutenberg(list)!
      expect(law.b).toBeGreaterThan(b * 0.95)
      expect(law.b).toBeLessThan(b * 1.05)
      expect(law.steps[0]).toEqual({ m: 4.5, n: 4000 })
    }
    expect(gutenberg([ev({ mag: 5 })])).toBeNull()
  })
})
