import { describe, expect, it, vi } from 'vitest'
import { json2satrec } from 'satellite.js'
import type { Airports, Entry, Metar, Numbers, Stats } from '../src/lib/types'
import { numbersOf } from '../src/lib/facts'
import { compression } from '../src/lib/fault'
import { feet, flightLevel, inCountry, nearestReport, warning, weatherWords } from '../src/lib/flying'
import { moon, moonAngle, nextMoon, nextPass, sunspots } from '../src/lib/heavens'
import { merge } from '../src/lib/journal'
import { pictureDate } from '../src/lib/overlays'
import { borders, byFact, table } from '../src/lib/shading'
import { sunAltitude, within } from '../src/lib/sphere'
import { stretches, timeTicks } from '../src/lib/ticks'

vi.hoisted(() => ((globalThis as any).matchMedia = () => ({ matches: false, addEventListener() {} })))
const at = (iso: string) => Date.parse(iso) / 1000

describe('airport reports in words', () => {
  it('says what the codes mean', () => {
    const words = { '+TSRA BR': 'thunderstorm, heavy rain, mist', '-SHSN': 'light snow showers', 'FZFG': 'freezing fog', 'VCSH': 'showers nearby', 'BCFG': 'patches of fog', '-RASN BLSN': 'light rain and snow, blowing snow', '': '', 'NSW': '', 'TS': 'thunderstorm' }
    for (const [code, said] of Object.entries(words)) expect([code, weatherWords(code)]).toEqual([code, said])
  })
  it('puts a warning to pilots into words', () => {
    const said: [string, string | undefined, string][] = [
      ['ICE', 'SEV', 'Severe icing'], ['TURB', 'SEV', 'Severe turbulence'], ['TS', 'EMBD', 'Thunderstorms, hidden in cloud'], ['TS', undefined, 'Thunderstorms'], ['DS', 'HVY', 'Heavy dust storm'], ['ICE', 'SEV (FZRA)', 'Severe icing, freezing rain'],
      ['VA', 'ERUPTION MT IBU', 'Volcanic ash, Ibu'], ['VA', 'CLD MT VOLCAN PURACE', 'Volcanic ash, Purace'], ['VA', 'FUEGO', 'Volcanic ash, Fuego'], ['VA', 'ERUPTION MT NEVADO DEL RUIZ', 'Volcanic ash, Nevado del Ruiz'], ['VA', '', 'Volcanic ash'],
      ['TC', 'FREDDY', 'Tropical cyclone, Freddy'], ['XX', 'YY', 'XX'],
    ]
    for (const [haz, note, words] of said) expect(warning({ haz, note })).toBe(words)
  })
  it('names heights as pilots do', () => {
    expect([feet(1200), flightLevel(35000), flightLevel(null)]).toEqual(['1,200 ft', 'FL350', ''])
  })
  const m = { id: ['WIII', 'WARR', 'WSSS', 'WIHH'], lat: [-6.13, -7.38, 1.36, -6.27], lon: [106.66, 112.79, 103.99, 106.89], temp: [30, 31, null, 29] } as unknown as Metar
  const ports: Airports = { WIII: ['Soekarno-Hatta International Airport', 'CGK', 'IDN'], WARR: ['Juanda International Airport', 'SUB', 'IDN'], WSSS: ['Changi', 'SIN', 'SGP'], WIHH: ['Halim', '', 'IDN'] }
  it('finds the airports of a country, the best known first', () => {
    expect(inCountry(m, ports, 'IDN').map((i) => m.id[i])).toEqual(['WARR', 'WIII', 'WIHH'])
  })
  it('finds the nearest thermometer, and none when it is far', () => {
    expect(nearestReport(m, -6.2, 106.85)?.i).toBe(3)
    expect(nearestReport(m, 1.35, 103.9)).toBeNull() // Changi sent no temperature
  })
})

describe('emergency numbers on one line', () => {
  const n = (core: Record<string, string>): Numbers => ({ core: Object.fromEntries(Object.entries(core).map(([k, v]) => [k, [{ n: v, by: ['x'] }]])) }) as Numbers
  it('joins the services that share a number', () => {
    expect(numbersOf(n({ police: '110', ambulance: '119', fire: '119' }))).toBe('Police 110, ambulance and fire 119')
    expect(numbersOf(n({ any: '112', police: '110', ambulance: '112', fire: '112' }))).toBe('Any emergency 112, police 110')
    expect(numbersOf(n({ police: '999', ambulance: '999', fire: '999' }))).toBe('Police, ambulance and fire 999')
    expect([numbersOf(n({})), numbersOf(undefined)]).toEqual(['', ''])
  })
})

describe('the moon', () => {
  it('is new and full when almanacs say so, within an hour', () => {
    expect(Math.abs(nextMoon(0, at('2024-04-01T00:00Z')) - at('2024-04-08T18:21Z'))).toBeLessThan(3600)
    expect(Math.abs(nextMoon(0, at('2026-08-01T00:00Z')) - at('2026-08-12T17:37Z'))).toBeLessThan(3600)
    expect(Math.abs(nextMoon(180, at('2026-12-20T00:00Z')) - at('2026-12-24T01:28Z'))).toBeLessThan(3600)
  })
  it('goes through its phases on the dates of August 2026', () => {
    const phases = { '2026-08-12T17:37Z': 'New moon', '2026-08-16T12:00Z': 'Waxing crescent', '2026-08-20T02:46Z': 'First quarter', '2026-08-24T12:00Z': 'Waxing gibbous', '2026-08-28T04:18Z': 'Full moon', '2026-09-01T00:00Z': 'Waning gibbous', '2026-09-04T07:51Z': 'Last quarter', '2026-09-08T00:00Z': 'Waning crescent' }
    for (const [t, name] of Object.entries(phases)) expect([t, moon(at(t)).name]).toEqual([t, name])
    expect(moon(at('2026-08-28T04:18Z')).lit).toBeGreaterThan(0.995)
    expect(Math.abs(moonAngle(at('2026-08-20T02:46Z')) - 90)).toBeLessThan(1)
  })
})

describe('the picture of the sun', () => {
  const group = (region: number, latitude: number | null, longitude: number | null) => ({ region, latitude, longitude })
  it('writes no number over another one or over another group', () => {
    // The sun of 30 December 2026, where four numbers covered each other.
    const l = sunspots([group(4602, 20, 38), group(4598, 18, -39), group(4600, 9, 19), group(4597, -9, -17), group(4604, -12, 4), group(4603, -3, 62), group(4601, 7, 33), group(4599, -4, -3)], 73, 92)
    expect(l.map((g) => g.n)).toEqual([4602, 4598, 4600, 4597, 4604, 4603, 4601, 4599])
    for (const a of l) {
      expect(Math.hypot(a.tx - a.x, a.ty - a.y)).toBeLessThan(24)
      for (const b of l) if (a !== b) expect([a.n, b.n, Math.abs(a.tx - b.tx) >= 25 || Math.abs(a.ty - b.ty) >= 9, Math.abs(a.tx - b.x) >= 20 || Math.abs(a.ty - b.y) >= 12]).toEqual([a.n, b.n, true, true])
    }
  })
  it('puts north up and west to the right, and leaves out what is on the rim', () => {
    const [g, ...more] = sunspots([group(1, 30, 60), group(2, 0, 85), group(3, null, null)], 100, 120)
    expect([more.length, Math.round(g.x), Math.round(g.y), Math.round(g.tx), Math.round(g.ty)]).toEqual([0, 75, -50, 75, -66])
    expect(sunspots([], 100, 120)).toEqual([])
  })
})

describe('satellites overhead', () => {
  // The station's orbit as CelesTrak gave it, moved to a whole hour.
  const iss = json2satrec({ OBJECT_NAME: 'ISS (ZARYA)', OBJECT_ID: '1998-067A', EPOCH: '2026-12-20T00:00:00.000', MEAN_MOTION: 15.49, ECCENTRICITY: 0.0005, INCLINATION: 51.63, RA_OF_ASC_NODE: 120, ARG_OF_PERICENTER: 80, MEAN_ANOMALY: 280, EPHEMERIS_TYPE: 0, CLASSIFICATION_TYPE: 'U', NORAD_CAT_ID: 25544, ELEMENT_SET_NO: 999, REV_AT_EPOCH: 1, BSTAR: 0.0002, MEAN_MOTION_DOT: 0.0001, MEAN_MOTION_DDOT: 0 } as any)
  it('is only promised in the dark, well above the horizon and not for long', () => {
    let found = 0
    for (const [la, lo] of [[51.5, -0.1], [-6.2, 106.85], [35.7, 139.7], [-33.9, 151.2]]) {
      const p = nextPass(iss, la, lo, at('2026-12-20T00:00Z'), 120)
      if (!p) continue
      found++
      expect(sunAltitude(la, lo, p.from)).toBeLessThan(-6 + 1e-9)
      expect(p.high).toBeGreaterThanOrEqual(10)
      expect(p.high).toBeLessThanOrEqual(90)
      expect(p.to - p.from).toBeLessThan(500)
    }
    expect(found).toBeGreaterThan(1)
  })
  it('is never promised from a place it does not cross', () => {
    expect(nextPass(iss, 85, 0, at('2026-12-20T00:00Z'), 24)).toBeNull()
  })
})

describe('how a fault moved', () => {
  it('fills the middle of the ball for a thrust and leaves it open for a normal fault', () => {
    expect(compression(0, 45, 90)(0, 0)).toBe(true)
    expect(compression(0, 45, -90)(0, 0)).toBe(false)
  })
  it('gives a strike-slip fault four quarters', () => {
    const push = compression(0, 90, 0) // left-lateral, running north
    expect([push(0.5, 0.5), push(-0.5, 0.5), push(-0.5, -0.5), push(0.5, -0.5)]).toEqual([false, true, false, true].map((x) => (push(0.5, 0.5) ? !x : x)))
  })
})

describe('the journal', () => {
  const e = (id: number) => ({ id, t: id, lv: 0, cat: 'system', text: String(id) }) as Entry
  it('keeps the past when the live stream is quicker than the full list', () => {
    const early = merge([], [e(7), e(8)], 100)
    expect(merge(early, [e(5), e(6), e(7)], 100).map((x) => x.id)).toEqual([5, 6, 7, 8])
  })
  it('adds only what is new, and forgets the oldest', () => {
    const old = [e(1), e(2)]
    expect(merge(old, [], 100)).toBe(old)
    expect(merge(old, [e(2), e(3)], 100).map((x) => x.id)).toEqual([1, 2, 3])
    expect(merge(old, [e(3), e(4)], 3).map((x) => x.id)).toEqual([2, 3, 4])
  })
})

describe('satellite pictures', () => {
  it('asks for the newest one that should exist', () => {
    const t = at('2026-12-25T08:14:57Z')
    expect(pictureDate({ lag: 8, max: 5, step: 'half' }, t)).toBe('20261225T0000')
    expect(pictureDate({ lag: 30, max: 5, step: 'day' }, t)).toBe('2026-12-24')
    expect(pictureDate({ lag: 0, max: 6, step: '' }, t)).toBe('default')
  })
})

describe('a time axis', () => {
  it('counts in years when there are many', () => {
    expect(timeTicks(at('1974-01-01T00:00Z'), at('2026-12-25T00:00Z'), 5).map((x) => x.label)).toEqual(['1980', '2000', '2020'])
    expect(timeTicks(at('2015-01-01T00:00Z'), at('2026-12-25T00:00Z'), 8).map((x) => x.label)).toEqual(['2016', '2018', '2020', '2022', '2024', '2026'])
  })
  it('still counts in months and hours when there are few', () => {
    expect(timeTicks(at('2026-01-01T00:00Z'), at('2026-12-25T00:00Z'), 6).map((x) => x.label)).toEqual(['Feb', 'Apr', 'Jun', 'Aug', 'Oct', 'Dec'])
    expect(timeTicks(at('2026-12-25T01:00Z'), at('2026-12-25T07:00Z'), 6).map((x) => x.label)).toEqual(['01:00', '02:00', '03:00', '04:00', '05:00', '06:00', '07:00'].slice(0, 7))
  })
})

describe('a line with holes in its record', () => {
  it('is cut where nobody measured', () => {
    expect(stretches([[0, 1], [10, 2], [20, 3], [90, 4], [100, 5], [500, 6]], 30)).toEqual([[[0, 1], [10, 2], [20, 3]], [[90, 4], [100, 5]], [[500, 6]]])
  })
  it('stays whole while the measurements come often enough', () => {
    expect(stretches([[0, 1], [30, 2], [60, 3]], 30)).toHaveLength(1)
    expect(stretches([], 30)).toEqual([])
  })
})

describe('countries shaded by a figure', () => {
  const fact = { key: 'k', name: 'K', show: String, about: '' }
  const stats = (v: Record<string, number>) => Object.fromEntries(Object.entries(v).map(([iso, x], i) => [iso, { facts: { k: { v: x, y: 2020 + (i % 3) } } }])) as Record<string, Stats>
  it('puts equally many into every class', () => {
    expect(borders(Array.from({ length: 60 }, (_, i) => i))).toEqual([10, 20, 30, 40, 50])
  })
  it('uses fewer classes when many share a value, and never an empty first one', () => {
    expect(borders([1, 50, 100, 100, 100, 100, 100, 100])).toEqual([50, 100])
    expect(borders([7, 7, 7])).toEqual([])
  })
  it('gives gains and losses colours of their own', () => {
    const s = byFact(fact, stats({ A: -9, B: -2, C: -0.1, D: 0.1, E: 2, F: 9 }))
    expect(new Set(s.ink.values()).size).toBe(6)
    expect([s.steps.map((x) => x.name), s.from, s.to]).toEqual([['', '-9', '-2', '0', '2', '9'], 2020, 2022])
  })
  it('keeps a country without a figure clear', () => {
    const s = byFact(fact, stats({ A: 1, B: 2 }))
    const t = table(s, { 3: 'A', 4: 'C', 5: 'B' })
    expect([t[3 * 4 + 3], t[4 * 4 + 3], t[5 * 4 + 3]]).toEqual([255, 0, 255])
  })
})

describe('a place inside an area', () => {
  const box: [number, number][] = [[170, -10], [-170, -10], [-170, 10], [170, 10]]
  it('works across the date line', () => {
    expect([within(box, 0, 179), within(box, 0, -179), within(box, 0, 165), within(box, 0, 0), within(box, 12, 180)]).toEqual([true, true, false, false, false])
  })
})
