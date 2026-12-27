import { beforeAll, describe, expect, it, vi } from 'vitest'
import type { Airport, Fleet, Plane, PowerGrid, Quote, Ships, Sky, Strait } from '../src/lib/types'

// The clock stands still, and the server knows only a few things.
const T = Date.UTC(2026, 11, 24, 18, 0, 0) / 1000
vi.useFakeTimers({ now: T * 1000 })
const port = (icao: string, iata: string, city: string, lat: number, lon: number, iso2: string) => ({ icao, iata, city, name: `${city} Airport`, lat, lon, iso2 }) as Airport
const PORTS = { RJTT: port('RJTT', 'HND', 'Tokyo', 35.55, 139.78, 'JP'), WIII: port('WIII', 'CGK', 'Jakarta', -6.13, 106.66, 'ID') }
const quote = (id: string, p: number, group: Quote['group'] = 'fx') => ({ id, name: id, what: '', group, dp: 2, p, t: T, src: 'test' }) as Quote
const SERVED: Record<string, unknown> = {
  '/api/blob/quotes': [quote('USDTIDR', 18509), quote('USDMXN', 19.85), quote('EURUSD', 1.07), quote('SPY', 738.4, 'index')],
  '/api/blob/fx': { IDN: { code: 'IDR', rate: 18426, date: '2026-12-24' }, MEX: { code: 'MXN', rate: 19.8, date: '2026-12-24' }, IND: { code: 'INR', rate: 92.8, date: '2026-12-25' }, DEU: { code: 'EUR', rate: 0.93, date: '2026-12-24' }, KEN: { code: 'KES', rate: 130, date: '2026-12-24' } },
}
SERVED['/api/blob/fxnow'] = { t: T, rates: { IDR: 18437, INR: 92.9, MXN: 19.9 } }
vi.stubGlobal('fetch', async (url: string) => (SERVED[url] ? Response.json(SERVED[url]) : new Response(null, { status: 204 })))

let market: typeof import('../src/lib/market'), air: typeof import('../src/lib/sky'), sea: typeof import('../src/lib/sea'), power: typeof import('../src/lib/power'), state: typeof import('../src/state')
beforeAll(async () => {
  state = await import('../src/state')
  market = await import('../src/lib/market')
  air = await import('../src/lib/sky')
  sea = await import('../src/lib/sea')
  power = await import('../src/lib/power')
  state.setBoot({ iso2: { JP: 'JPN', ID: 'IDN' }, theatres: [], countries: { NLD: 'Netherlands' }, cities: [] } as never)
})

describe('exchanges', () => {
  const h = 3600
  // Jakarta: a morning, a pause at noon, an afternoon, and the next morning.
  const x = { open: [[T, T + 3 * h], [T + 4.5 * h, T + 7 * h], [T + 24 * h, T + 27 * h]] as [number, number][] }
  it('tells whether they trade, and until when', () => {
    expect(market.trading(x, T - 1)).toEqual({ open: false, until: T })
    expect(market.trading(x, T)).toEqual({ open: true, until: T + 3 * h })
    expect(market.trading(x, T + 3 * h)).toEqual({ open: false, until: T + 4.5 * h })
    expect(market.trading(x, T + 99 * h)).toEqual({ open: false, until: null })
  })
  it('does not take a pause at noon for the end of the day', () => {
    expect(market.bell(x, T + h)).toBe('pauses in 2 h')
    expect(market.bell(x, T + 6 * h)).toBe('closes in 60 min')
    expect(market.bell(x, T + 8 * h)).toBe('opens in 16 h')
    expect(market.bell(x, T + 99 * h)).toBe('closed')
  })
})

describe('prices', () => {
  it('writes changes with a real sign, and a dash for what nobody measured', () => {
    expect(market.change(1.234)).toBe('+1.23%')
    expect(market.change(-0.5, 1)).toBe('−0.5%')
    expect(market.change(-0.001)).toBe('0.00%')
    expect(market.change(null)).toBe('–')
    expect(market.change(Infinity)).toBe('–')
  })
  it('counts a currency as gaining when fewer of it buy a dollar', () => {
    expect(market.gained({ rate: 100 }, 110)).toBeCloseTo(10)
    expect(market.gained({ rate: 110 }, 100)).toBeCloseTo(-9.09, 2)
    expect(market.gained(undefined, 100)).toBeNull()
    expect(market.gained({ rate: 100 }, undefined)).toBeNull()
  })
  it('finds the live pair of a country, whichever way round it is quoted', async () => {
    market.purse()
    await vi.waitFor(() => expect(market.pairOf('MEX')).toBe('USDMXN'))
    expect(market.pairOf('IDN')).toBeUndefined() // a digital dollar is no dollar
    expect(market.pairOf('DEU')).toBe('EURUSD')
    expect(market.pairOf('KEN')).toBeUndefined()
    expect(market.pairOf(null)).toBeUndefined()
  })
  it('knows what a dollar buys, by the newest source there is', async () => {
    market.dollar('IDN')
    await vi.waitFor(() => expect(market.dollar('IDN')).toBe(18437))
    expect(market.dollar('MEX')).toBe(19.85) // a pair that is traded live
    expect(market.dollar('DEU')).toBeCloseTo(1 / 1.07)
    expect(market.dollar('KEN')).toBe(130) // only the rate of the day knows it
    expect(market.dollar('IND')).toBe(92.8) // the other list is older than this rate
    expect(market.dollar('XXX')).toBeUndefined()
  })
  it('gives amounts as many digits as they need', () => {
    expect([1843690.4, 104.567, 1.23456, 0.0123456].map(market.amount)).toEqual(['1,843,690', '104.57', '1.235', '0.01235'])
  })
})

/** A list with these planes, seen at T. */
function fleet(...l: Partial<Record<'hex' | 'call' | 'org' | 'dst', string> & Record<'lat' | 'lon' | 'trk' | 'vs' | 'age', number> & Record<'alt' | 'spd', number | null>>[]): Fleet {
  const col = <V,>(k: string, or: V) => l.map((p) => (k in p ? (p as Record<string, V>)[k] : or))
  return {
    t: T, hex: col('hex', 'aaaaaa'), call: col('call', ''), from: l.map(() => ''), lat: col('lat', 0), lon: col('lon', 0), alt: col('alt', 11000), spd: col('spd', 230), trk: col('trk', 0), vs: col('vs', 0),
    age: col('age', 0), sq: l.map(() => ''), org: col('org', ''), dst: col('dst', ''), ports: PORTS, lines: { ANA: 'All Nippon Airways' },
  }
}

describe('aircraft', () => {
  it('estimates the time to landing from distance and speed', () => {
    expect(air.untilLanding(5000, 250)).toBeCloseTo(344, 0) // 4,880 km at 250 m/s, 120 km slower, 3 minutes for the approach
    expect(air.untilLanding(40, 80)).toBeCloseTo(11.3, 1)
    expect(air.untilLanding(1000, 120, 2000)).toBeLessThan(air.untilLanding(1000, 120)!) // still climbing, so it will get faster
    expect(air.untilLanding(100, 5)).toBeNull() // hovering, or on the ground
    expect(air.untilLanding(17, 75, 900)).toBeCloseTo(4.4, 1) // on the glide path
    expect([[2.5, 62, 60], [2.5, 62, 0], [60, 125, 3000], [600, 230, 11000]].map(([km, v, h]) => air.soon(air.untilLanding(km, v, h)!))).toEqual(['1 min', '1 min', '11 min', '54 min'])
  })
  it('drops a plane that must have landed, and no other', () => {
    const f = fleet(
      { lat: 35.4, lon: 139.8, alt: 600, spd: 75, vs: -3, dst: 'RJTT' }, // 17 km out
      { lat: 35.4, lon: 139.8, alt: 600, spd: 75, vs: 8, dst: 'RJTT' }, // climbing
      { lat: 30, lon: 139.8, alt: 11000, spd: 230, dst: 'RJTT' },
      { lat: 35.4, lon: 139.8, alt: 600, spd: 75, vs: -3 }, // nobody knows where it goes
      { lat: 35.53, lon: 139.8, alt: 60, spd: 62, vs: -3, dst: 'RJTT' }, // over the fence
    )
    expect([20, 60].map((s) => air.landed(f, 4, T + s))).toEqual([false, true])
    expect([0, 1, 2, 3].map((i) => air.landed(f, i, T + 60))).toEqual([false, false, false, false])
    expect([0, 1, 2, 3].map((i) => air.landed(f, i, T + 900))).toEqual([true, false, false, false])
  })
  it('leaves unknown what a plane does not tell', () => {
    const f = fleet({ alt: null, spd: 200, vs: -8, lat: 35.4, lon: 139.8, dst: 'RJTT' }, { alt: 3000, spd: null, trk: 90 }, { alt: 0, spd: 70 })
    expect([0, 1, 2].map((i) => air.pace(f, i, ' ↓'))).toEqual([['389 kt'], ['9,800 ft ↓'], ['0 ft ↓', '136 kt']])
    expect([air.feetOf(null), air.knots(null)]).toEqual(['–', '–'])
    expect(air.untilLanding(100, null)).toBeNull()
    expect(air.untilLanding(100, 200, null)).toBe(air.untilLanding(100, 200))
    expect(air.landed(f, 0, T + 900)).toBe(false) // it may just as well be passing over at 11 km
    expect(air.reckon(f, 1, T + 600)).toEqual([0, 0]) // nobody knows how far it has come
    const near: Sky = { t: T, ac: [{ hex: 'x', call: 'GBSLK', fl: null, gs: null, trk: null, vs: null, lat: 51, lon: 0, age: 1 }], ports: {} }
    const all = air.blend(undefined, { sky: near, lat: 51, lon: 0 }, T)!
    expect([all.alt[0], all.spd[0]]).toEqual([null, null])
  })
  it('lays exact heights over the rounded ones of the way flown', () => {
    const at = (t: number, m: number): [number, number, number, number, number] => [T + t, 45, 9, m, 0]
    const base = [at(-600, 1219), at(-300, 609), at(-40, 304), at(-4, 0)]
    expect(air.laid(base, [])).toEqual(base)
    expect(air.laid([], [at(0, 107)])).toEqual([at(0, 107)])
    expect(air.laid(base, [at(-9, 180), at(-3, 107)]).map((p) => p[3])).toEqual([1219, 609, 304, 180, 107])
    // While the window was hidden nothing was heard here. OpenSky fills the hole.
    expect(air.laid([...base, at(400, 914), at(900, 1828)], [at(-3, 107), at(890, 1790)]).map((p) => p[3])).toEqual([1219, 609, 304, 107, 914, 1790])
  })
  it('lets a plane fly on for half an hour at most', () => {
    const f = fleet({ lat: 0, lon: 0, trk: 90, spd: 250 })
    expect(air.reckon(f, 0, T + 400)[1]).toBeCloseTo(0.9, 1) // 100 km along the equator
    expect(air.reckon(f, 0, T + 1800)).toEqual(air.reckon(f, 0, T + 7200))
  })
  it('lays the fresh picture of a region over the older one of the world', () => {
    const world = fleet({ hex: 'far', lat: -30, lon: 20, trk: 90 }, { hex: 'known', call: 'ANA1', lat: 35, lon: 139, trk: 90, spd: 0 }, { hex: 'gone', lat: 35.1, lon: 139.1, spd: 0 }, { hex: 'alone', lat: 38.4, lon: 141, spd: 0 })
    const near: Sky = { t: T + 60, ac: [{ hex: 'known', call: 'ANA1', type: 'B738', reg: 'JA1', fl: 100, lat: 35.2, lon: 139.2, age: 2 }, { hex: 'new', call: 'JAL2', type: 'A359', reg: 'JA2', fl: 300, lat: 35.3, lon: 139.4, age: 1 }] as Sky['ac'], ports: {} }
    const all = air.blend(world, { sky: near, lat: 35, lon: 139 }, T + 60)!
    // The one that nobody hears among others that are heard has landed; the one without any near it may just be out of reach.
    expect([...all.hex].sort()).toEqual(['alone', 'far', 'known', 'new'])
    expect(all.lat[all.hex.indexOf('known')]).toBe(35.2)
    expect(all.type[all.hex.indexOf('new')]).toBe('A359')
    // Two minutes later that picture is too old to overrule anything.
    expect(air.blend(world, { sky: near, lat: 35, lon: 139 }, T + 300)!.hex).toEqual(['far', 'known', 'gone', 'alone'])
    expect(air.blend(undefined, null, T)).toBeUndefined()
    // One that is followed is heard by one network, and all others by another. The last to hear it counts.
    const one = (age: number, more = {}): Plane => ({ t: T + 60, hex: world.hex[0], heard: true, call: '', ft: 30000, gs: null, trk: null, vs: null, lat: 0, lon: 0, age, ...more })
    const heard = T - world.age[0]
    expect([air.newer(world, 0, one(T + 60 - heard - 5)), air.newer(world, 0, one(T + 60 - heard + 5))]).toEqual([false, true])
    // A message without speed and direction borrows them from a picture that is not much older, but never its climb.
    const full = air.filled(one(10), world)
    expect([Math.round(full.gs! * 0.514444), full.trk, full.vs, full.ft]).toEqual([Math.round(world.spd[0]!), world.trk[0], null, 30000])
    expect(air.filled(one(10, { t: T + 400 + world.age[0] }), world).gs).toBeNull()
    expect(air.filled(one(10, { gs: 5, trk: 7 }), world)).toMatchObject({ gs: 5, trk: 7 })
    expect(air.filled(one(10, { hex: 'other' }), world).gs).toBeNull()
    expect(air.filled(one(10, { ground: true }), world).gs).toBeNull()
    // A flight number leads to whoever has heard it.
    const flight = { call: 'NOB1', route: [] }
    expect(air.inTheAir({ ...flight, plane: one(10) })).toMatchObject({ hex: 'far', at: [0, 0], ft: 30000, kt: null, heard: T + 50 })
    expect(air.inTheAir(flight)).toBeNull()
  })
  it('works out the number on the ticket only where the call sign tells it', () => {
    expect(air.ticket('KAL286', { iata: 'KE' })).toBe('KE286')
    expect(air.ticket('KAL0286', { iata: 'KE' })).toBe('KE286')
    expect(air.ticket('KLM45T', { iata: 'KL' })).toBe('') // letters at the end: no number on any ticket
    expect(air.ticket('KAL286')).toBe('')
    expect(air.ticket('N123AB', { iata: 'XX' })).toBe('')
  })
  it('knows the country of an airport', () => {
    expect(air.landOf(PORTS.RJTT)).toBe('JPN')
    expect(air.landOf(undefined)).toBeUndefined()
  })
})

describe('ships', () => {
  const strait = (usual: number, ...n: number[]) => ({ usual, n }) as unknown as Strait
  it('compares a strait with its usual traffic', () => {
    expect(sea.lately([100, 1, 2, 3, 4, 5, 6, 7])).toBe(4) // the last seven days only
    expect(sea.against(strait(8, 4, 4, 4, 4, 4, 4, 4))).toBe(0.5)
    expect(sea.empty(strait(9, 4, 4, 4, 4, 4, 4, 4))).toBe(true)
    expect(sea.empty(strait(8, 4, 4, 4, 4, 4, 4, 4))).toBe(false)
    expect(sea.empty(strait(1, 0, 0, 0, 0, 0, 0, 0))).toBe(false) // too few ships to tell
    expect(sea.against(strait(0, 0))).toBe(1)
  })
  it('sorts ships into six kinds', () => {
    expect([70, 79, 80, 60, 40, 30, 52, 35, 0, 99].map(sea.classOf)).toEqual([0, 0, 1, 2, 2, 3, 4, 4, 5, 5])
    expect(sea.kindOf(82)).toBe('Tanker, dangerous goods')
    expect(sea.kindOf(52)).toBe('Tug')
  })
  it('measures the way to a goal that was understood, and claims none otherwise', () => {
    const s = { lat: [59.5, 59.5], lon: [24.8, 24.8], to: [0, -1], goals: [{ name: 'Rotterdam', iso3: 'NLD', at: [51.95, 4.05] }] } as unknown as Ships
    expect(sea.goalOf(s, 0)!.km).toBeCloseTo(1540, -2)
    expect(sea.goalOf(s, 0)!.name).toBe('Rotterdam, Netherlands')
    expect(sea.goalOf(s, 1)).toBeNull()
  })
})

describe('power', () => {
  const grid = (mw: PowerGrid['mw'], more: Partial<PowerGrid> = {}) => ({ id: 'x', name: 'X', iso3: 'XXX', org: '', home: '', t: T, mw, make: Object.entries(mw).reduce((n, [k, v]) => n + (k === 'storage' ? 0 : v), 0), load: 0, ...more }) as PowerGrid
  it('counts what burns no coal, oil or gas', () => {
    expect(power.lowCarbon(grid({ wind: 30, nuclear: 30, gas: 40 }))).toBe(60)
    expect(power.lowCarbon(grid({ wind: 30, gas: 30, storage: -500 }))).toBe(50) // filling a lake makes no power
    expect(power.lowCarbon(grid({ wind: 60, other: 40 }))).toBe(60) // what is not told is not called clean
  })
  it('does not judge a grid that tells only a part', () => {
    expect(power.lowCarbon(grid({ solar: 8000 }))).toBeNull()
    expect(power.lowCarbon(grid({ wind: 30, gas: 30 }, { lack: ['solar'] }))).toBeNull()
    expect(power.lacks(grid({ wind: 30, gas: 30 }, { lack: ['solar', 'bio'] }))).toBe('biomass, geothermal and sun')
  })
  it('adds up only what is complete and of now', () => {
    expect(power.counts(grid({ wind: 1, gas: 1 }))).toBe(true)
    expect(power.counts(grid({ wind: 1, gas: 1 }, { t: T - 3 * 3600 }))).toBe(true)
    expect(power.counts(grid({ wind: 1, gas: 1 }, { t: T - 31 * 3600 }))).toBe(false)
    expect(power.counts(grid({ wind: 1, gas: 1 }, { lack: ['solar'] }))).toBe(false)
  })
  it('gives every source a place in the drawing', () => {
    const all = power.SOURCES.flatMap((s) => s.of)
    expect(new Set(all).size).toBe(all.length)
    expect([...all].sort()).toEqual(['bio', 'coal', 'fuel', 'gas', 'geo', 'hydro', 'nuclear', 'oil', 'other', 'solar', 'wind'])
  })
})
