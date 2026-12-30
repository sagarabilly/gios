import { describe, expect, it } from 'vitest'
import type { CityNow, Ev, Metar } from '../src/lib/types'
import { airText, airTone, airWords, doubted, sureAir } from '../src/lib/air'
import { otherNames } from '../src/lib/countries'
import { fit, wordsOf } from '../src/lib/find'
import { fireAt, fromUS } from '../src/lib/facts'
import { nearestReport, odd, record } from '../src/lib/flying'
import { apart, aqi, aqiBand, clock, compass, coords, dayOf, describeAge, figure, localDay, measure, num, short, signed, span, stormScale, the, xrayClass } from '../src/lib/fmt'
import { bearing, distance, greatCircle, latlon, subsolar, sunAltitude, travel, vec, wrap } from '../src/lib/sphere'
import { lasts, levelAt } from '../src/lib/spell'
import { latOf, lonOf, pxPerKm, worldX, worldY } from '../src/city/streets'

const at = (iso: string) => Date.parse(iso) / 1000
const ev = (o: Partial<Ev>): Ev => ({ id: 'x', src: 'usgs', kind: 'quake', title: '', t0: 0, t1: 0, level: 0, lat: 0, lon: 0, geo: true, ...o }) as Ev

describe('words for time', () => {
  it('gives a local clock its own date', () => {
    const late = Date.UTC(2026, 11, 31, 17, 30) / 1000 // half past midnight in Jakarta
    expect(clock(late, 'Asia/Jakarta')).toBe('00:30')
    expect(localDay(late, 'Asia/Jakarta')).toBe('1 Jan')
    expect(localDay(late, 'Asia/Jakarta', true)).toBe('1 Jan 2027')
    expect(localDay(late, 'America/New_York')).toBe('31 Dec')
    expect(localDay(Date.UTC(2026, 8, 5) / 1000, 'UTC')).toBe('5 Sep')
  })
  it('tells how far a clock is from the reader’s', () => {
    const t = Date.UTC(2026, 11, 27, 6, 15) / 1000
    const here = Intl.DateTimeFormat().resolvedOptions().timeZone
    expect(apart(t, here)).toBe('the same as yours')
    const hours = (tz: string) => { const m = /^([\d.]+) h (ahead of|behind) you$/.exec(apart(t, tz)); return m ? +m[1] * (m[2] === 'behind' ? -1 : 1) : 0 }
    expect(hours('Asia/Kolkata') - hours('UTC')).toBe(5.5)
    expect(hours('Asia/Kathmandu') - hours('UTC')).toBe(5.75)
    expect(hours('Pacific/Kiritimati') - hours('Pacific/Pago_Pago')).toBe(25) // the date line
  })
  it('gives a day its year, unless that is this one', () => {
    const y = new Date().getUTCFullYear()
    expect(dayOf(Date.UTC(y, 0, 3) / 1000)).toBe('3 Jan')
    expect(dayOf(Date.UTC(y - 1, 11, 29) / 1000)).toBe(`29 Dec ${y - 1}`) // not two days ahead
  })
  it('uses the largest sensible unit', () => {
    expect([40, 720, 5400, 12600, 7200, 86400, 6 * 86400, 200 * 86400].map(span)).toEqual(['40 s', '12 min', '1.5 h', '3.5 h', '2 h', '24 h', '6 d', '7 mo'])
  })
  it('tells how an event stands', () => {
    const t = 1_000_000
    expect(describeAge(ev({ t0: t - 720, t1: t - 720 }), t)).toBe('12 min ago')
    expect(describeAge(ev({ kind: 'flood', t0: t - 7200, t1: t, open: true }), t)).toBe('for 2 h')
    expect(describeAge(ev({ kind: 'storm', t0: t - 90000, t1: t - 7200 }), t)).toBe('ended 2 h ago')
    expect(describeAge(ev({ kind: 'weather', t0: t + 18000, t1: t + 20000, open: true }), t)).toBe('starts in 5 h')
    expect(describeAge(ev({ t0: t - 5, t1: t - 5 }), t)).toBe('now')
    expect(describeAge(ev({ kind: 'weather', t0: t - 7200, t1: t - 3600 }), t)).toBe('ended 60 min ago')
  })
  it('does not call something over that was still going at the moment replayed', () => {
    const t = 1_000_000
    expect(describeAge(ev({ kind: 'air', t0: t - 7200, t1: t + 3 * 86400 }), t)).toBe('for 2 h')
  })
})

describe('how serious something still is', () => {
  const t = 1_000_000
  it('lets a spell keep its level only while it lasts', () => {
    const smog = ev({ kind: 'air', level: 2, t0: t - 90000, t1: t - 7200 })
    expect([levelAt(smog, t), levelAt(smog, t - 7300), levelAt({ ...smog, open: true }, t)]).toEqual([0, 2, 2])
  })
  it('leaves an earthquake as serious as it was: it was over at once', () => {
    expect(levelAt(ev({ level: 3, t0: t - 7200, t1: t - 7200 }), t)).toBe(3)
  })
  it('treats a geomagnetic storm as a spell and a solar flare as a moment', () => {
    expect([lasts(ev({ kind: 'space', sub: 'geomag' })), lasts(ev({ kind: 'space', sub: 'flare' }))]).toEqual([true, false])
  })
})

describe('numbers', () => {
  it('shortens large counts without changing their size', () => {
    expect([8_304_777_906, 289_053_739, 31_140, 999_600, 1000, 412, 6.44].map(short)).toEqual(['8.30B', '289M', '31.1K', '1.00M', '1.00K', '412', '6.4'])
    expect(short(null)).toBe('–')
    expect(num(Number.NaN)).toBe('–')
  })
  it('uses a real minus sign', () => {
    expect(signed(-3.26, 1)).toBe('−3.3')
    expect(signed(2, 0)).toBe('+2')
    expect([signed(-0.3), signed(0.04, 1), signed(0), signed(-0.06, 1)]).toEqual(['±0', '±0.0', '±0', '−0.1'])
  })
  it('names the headline measurement of each kind', () => {
    expect(measure({ kind: 'quake', mag: 5.24 })).toBe('M 5.2')
    expect(measure({ kind: 'storm', mag: 64.8, now: 55 })).toBe('55 kt')
    expect(measure({ kind: 'air', mag: 812, now: 233 })).toBe('AQI 233')
    expect(measure({ kind: 'fire', mag: 3214, unit: 'MW' })).toBe('3,214 MW')
    expect(measure({ kind: 'fire', mag: 5340, unit: 'hectare' })).toBe('5,340 ha')
    expect(measure({ kind: 'outage', mag: 38, unit: '%' })).toBe('−38%')
    expect(measure({ kind: 'space', sub: 'flare', mag: 5.3e-5, unit: 'W/m2' })).toBe('class M5.3')
    expect(measure({ kind: 'object', sub: 'bolide', mag: 0.18, unit: 'kt' })).toBe('0.18 kilotons')
    expect(measure({ kind: 'object', sub: 'approach', mag: 0.19, unit: 'LD' })).toBe('0.19 lunar distances')
  })
  it('says which figures come from a model', () => {
    expect([figure({ kind: 'air' }), figure({ kind: 'quake' }), figure({ kind: 'object', unit: 'LD' })]).toEqual([['Modelled', true], ['Magnitude', false], ['Closest', true]])
    expect(measure({ kind: 'volcano' })).toBe('')
  })
  it('never passes off a peak as the present', () => {
    expect(measure({ kind: 'storm', mag: 131 })).toBe('up to 131 kt')
    expect(measure({ kind: 'air', mag: 812 })).toBe('peak AQI 500+')
    expect(measure({ kind: 'space', sub: 'geomag', mag: 5.67 })).toBe('peak Kp 5.7')
  })
  it('grades solar flares by their X-ray flux', () => {
    expect([1.2e-5, 3.2e-6, 4.4e-7, 2.1e-4, 1.5e-3, 0].map(xrayClass)).toEqual(['M1.2', 'C3.2', 'B4.4', 'X2.1', 'X15.0', '–'])
  })
  it("follows NOAA's storm scale, thirds included", () => {
    expect([4.33, 4.67, 5, 5.33, 5.67, 6.33, 6.67, 7.67, 8.67, 9].map(stormScale)).toEqual([0, 1, 1, 1, 2, 2, 3, 4, 4, 5])
  })
  it('follows the EPA air quality bands', () => {
    expect([50, 51, 150, 151, 200, 201, 300, 301].map((v) => aqiBand(v).name)).toEqual(['Good', 'Moderate', 'Unhealthy for sensitive groups', 'Unhealthy', 'Unhealthy', 'Very unhealthy', 'Very unhealthy', 'Hazardous'])
    expect([aqi(98.4), aqi(500), aqi(501), aqi(null)]).toEqual(['98', '500', '500+', '–'])
  })
  it('writes positions and directions', () => {
    expect(coords(-6.21, 106.85, 2)).toBe('6.21°S 106.85°E')
    expect([0, 44, 46, 180, 359, -45].map(compass)).toEqual(['N', 'NE', 'NE', 'S', 'N', 'NW'])
  })
})

describe('the round Earth', () => {
  const jakarta = [-6.2, 106.85] as const, tokyo = [35.69, 139.69] as const
  it('measures great-circle distance', () => {
    expect(distance(...jakarta, ...tokyo)).toBeGreaterThan(5760)
    expect(distance(...jakarta, ...tokyo)).toBeLessThan(5800)
    expect(distance(0, 179.5, 0, -179.5)).toBeCloseTo(111.2, 0) // across the date line
  })
  it('travels and comes back', () => {
    const there = travel(...jakarta, bearing(...jakarta, ...tokyo), distance(...jakarta, ...tokyo))
    expect(there[0]).toBeCloseTo(tokyo[0], 3)
    expect(there[1]).toBeCloseTo(tokyo[1], 3)
  })
  it('turns places into vectors and back', () => {
    for (const [a, b] of [[0, 0], [51.5, -0.1], [-33.9, 151.2], [89, 10]]) {
      const [x, y] = latlon(vec(a, b))
      expect(x).toBeCloseTo(a, 6)
      expect(y).toBeCloseTo(b, 6)
    }
    expect(wrap(190)).toBe(-170)
    const path = greatCircle(vec(...jakarta), vec(...tokyo), 8)
    expect(path).toHaveLength(9)
    for (const p of path) expect(Math.hypot(...p)).toBeCloseTo(1, 6)
  })
  it('puts the sun where almanacs do', () => {
    // December solstice 2026: 21 December, 20:50 UTC.
    expect(subsolar(at('2026-12-21T20:50:00Z'))[0]).toBeCloseTo(-23.44, 1)
    // The equation of time is about two minutes at noon that day.
    expect(Math.abs(subsolar(at('2026-12-21T12:00:00Z'))[1])).toBeLessThan(1)
    expect(subsolar(at('2026-03-20T14:46:00Z'))[0]).toBeCloseTo(0, 1) // March equinox
    // Greenwich, 21 June 2026, local noon: 90 - 51.48 + 23.44 degrees.
    expect(sunAltitude(51.48, 0, at('2026-06-21T12:02:00Z'))).toBeCloseTo(61.96, 0)
  })
})

describe('the street map projection', () => {
  it('goes to map units and back', () => {
    for (const [lat, lon] of [[-6.21, 106.85], [55.75, 37.62], [0, 0], [19.43, -99.13]]) {
      expect(latOf(worldY(lat))).toBeCloseTo(lat, 6)
      expect(lonOf(worldX(lon))).toBeCloseTo(lon, 6)
    }
  })
  it('keeps distances true at any latitude', () => {
    for (const lat of [0, -6.2, 35.7, 59.9]) {
      const zoom = 10
      const px = (worldX(1.1) - worldX(1)) * 512 * 2 ** zoom
      expect(px / pxPerKm(zoom, lat)).toBeCloseTo(distance(lat, 1, lat, 1.1), 1)
    }
  })
})

describe('what is told about a place', () => {
  it('has American advice only where America gives any', () => {
    expect(fromUS({ slug: 'usa', ukt: 1795204632, ukwhat: 'Updated entry rules' })).toBeUndefined()
    expect(fromUS(undefined)).toBeUndefined()
    expect(fromUS({ level: 3, name: 'Reconsider travel', t: 1767052800, url: 'https://travel.state.gov/' })).toMatchObject({ level: 3, t: 1767052800 })
  })
  it('says where a fire burns, without the country where that is known already', () => {
    expect(fireAt('Fire cluster, 25 km N of Tamale, Ghana')).toBe('25 km N of Tamale, Ghana')
    expect(fireAt('Wildfire, near Bor, South Sudan', 'South Sudan')).toBe('near Bor')
    expect(fireAt('Wildfire in Togo', 'Togo')).toBe('Togo')
    expect(fireAt('Fire cluster, open water')).toBe('open water')
    expect(fireAt('Hutchinson Wildfire, Hutchinson, Texas', 'United States')).toBe('Hutchinson Wildfire, Hutchinson, Texas')
  })
  it('puts the article where a country has one', () => {
    expect(['United States', 'Netherlands', 'Marshall Islands', 'Falkland Islands / Malvinas', 'Republic of the Congo'].map(the)).toEqual(['the United States', 'the Netherlands', 'the Marshall Islands', 'the Falkland Islands / Malvinas', 'the Republic of the Congo'])
    expect(['Japan', 'South Korea', 'South Georgia and the South Sandwich Islands', 'Iceland', 'The Hague', 'Unite'].map(the)).toEqual(['Japan', 'South Korea', 'South Georgia and the South Sandwich Islands', 'Iceland', 'The Hague', 'Unite'])
  })
  it('knows a country by the names that people type', () => {
    expect(otherNames('GBR', 'GB')).toMatch(/^GBR uk .*england/)
    expect(otherNames('CIV', 'CI')).toContain('ivory coast')
    expect(otherNames('DEU', 'DE')).toContain('Germany')
    expect(otherNames('XKX', '')).toBe('XKX')
    const at = (typed: string, name: string, extra = '') => fit(name, extra, wordsOf(typed))
    expect(at('uk', 'United Kingdom', otherNames('GBR', 'GB'))).toBeGreaterThan(at('uk', 'Ukraine'))
    expect(at('London', 'London, Heathrow', 'EGLL LHR')).toBe(at('London', 'London', 'CYXU YXU'))
    expect(at('london', 'London, Heathrow')).toBeGreaterThan(at('london', 'London City Airport'))
    expect(at('sao paulo', 'São Paulo')).toBeGreaterThan(at('sao paulo', 'Santos', 'São Paulo'))
    expect(at('gas', 'Natural gas, US')).toBeGreaterThan(at('gas', 'Chevron', 'oil and gas'))
    expect([at('oslo', 'Bergen'), at('', 'Bergen')]).toEqual([-1, 0])
    expect(otherNames('CYN', '-99')).toBe('CYN')
  })
  it('does not believe the air of a model that an airport contradicts', () => {
    const city = (aqi: number | null, doubt?: object) => ({ aqi, doubt }) as unknown as CityNow
    const dust = city(2397, { at: 0, id: 'OERK', far: 29, sees: 9.7, most: 2.4 })
    expect([doubted(dust), sureAir(dust), airText(dust), airTone(dust)]).toEqual([true, null, '?', 'dim'])
    expect(airWords(dust)).toBe('The Copernicus model says 500+, but an airport 29 km away sees 10 km or more. Air that bad would leave 2.4 km at best, so GIOS does not count it')
    expect(airWords(city(900, { at: 0, id: 'X', far: 3, sees: 6.4, most: 3.1 }))).toContain('sees 6 km.')
    expect([sureAir(city(974)), airText(city(974)), airTone(city(974)), airWords(city(974))]).toEqual([974, '500+', 'l3', 'Hazardous'])
    expect([doubted(city(42, dust.doubt)), airText(city(42, dust.doubt)), airWords(city(42, dust.doubt))]).toEqual([false, '42', 'Good'])
    expect([doubted(undefined), sureAir(undefined), airText(undefined)]).toEqual([false, null, '–'])
  })
  it('gives no record to a thermometer that its neighbours contradict', () => {
    const m = { id: ['KLWV', 'KIND', 'KEVV'], lat: [38.7, 39.7, 38], lon: [-87.6, -86.3, -87.5], temp: [-39, 7, 9], spd: [null, 12, 4], qnh: [1013, 1012, 1015], odd: { temp: [0] } } as unknown as Metar
    expect(record(m, 'temp', [0, 1, 2], -1)).toBe(1)
    expect(record(m, 'temp', [0, 1, 2], 1)).toBe(2)
    expect(record(m, 'spd', [0], 1)).toBeUndefined()
    expect([odd(m, 'temp', 0), odd(m, 'temp', 1), odd(m, 'qnh', 0)]).toEqual([true, false, false])
    expect(nearestReport(m, 38.71, -87.6, 200)?.i).toBe(2)
  })
})
