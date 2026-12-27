import type { Ev } from './types'

const pad = (n: number) => String(n).padStart(2, '0')
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

/** 14:05 or 14:05:09 in UTC. */
export function utc(t: number, seconds = false): string {
  const d = new Date(t * 1000)
  return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}${seconds ? ':' + pad(d.getUTCSeconds()) : ''}`
}
export function utcDay(t: number, year = false): string {
  const d = new Date(t * 1000)
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}${year ? ' ' + d.getUTCFullYear() : ''}`
}
/** "In the United States": the name of a country or city as it stands inside a sentence. */
export const the = (name: string) => (/^(United |British |French Southern|Netherlands|Philippines|Bahamas|Maldives|Central African|Dominican Rep|Democratic Rep|Republic of|Comoros|Seychelles|Gambia|Isle of|Vatican)|^(?!South Georgia).* Islands\b/.test(name) ? `the ${name}` : name)
/** The day, and its year unless that is the present one: advice that is a year old would else seem to come from tomorrow. */
export const dayOf = (t: number) => utcDay(t, new Date(t * 1000).getUTCFullYear() !== new Date().getUTCFullYear())
export const stamp = (t: number, year = false) => `${utcDay(t, year)}, ${utc(t)} UTC`
export const isoDay = (t: number) => new Date(t * 1000).toISOString().slice(0, 10)

const zones = new Map<string, Intl.DateTimeFormat>()
/** Clock time in a named time zone. */
export function clock(t: number, tz?: string): string {
  const k = tz ?? ''
  let f = zones.get(k)
  if (!f) zones.set(k, (f = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', timeZone: tz })))
  return f.format(t * 1000)
}

const date = (t: number, tz?: string) => {
  const k = `day ${tz ?? ''}`
  let f = zones.get(k)
  if (!f) zones.set(k, (f = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'numeric', year: 'numeric', timeZone: tz })))
  return f.format(t * 1000).split('/').map(Number)
}
/** The date that goes with that clock: after midnight in Jakarta it is still yesterday in UTC. */
export function localDay(t: number, tz?: string, year = false): string {
  const [d, m, y] = date(t, tz)
  return `${d} ${MONTHS[m - 1]}${year ? ` ${y}` : ''}`
}
const reading = (t: number, tz?: string) => {
  const [d, m, y] = date(t, tz), [h, min] = clock(t, tz).split(':').map(Number)
  return Date.UTC(y, m - 1, d, h, min) / 60000
}
/** Hours that a place's clock is ahead of the reader's. */
export const lead = (t: number, tz: string) => +((reading(t, tz) - reading(t)) / 60).toFixed(2)
/** The same in words: 5.5 h behind you. */
export function apart(t: number, tz: string): string {
  const h = lead(t, tz)
  return h ? `${Math.abs(h)} h ${h > 0 ? 'ahead of' : 'behind'} you` : 'the same as yours'
}

/** A length of time in its largest sensible unit: 40 s, 12 min, 3.5 h, 6 d. */
export function span(sec: number): string {
  const s = Math.abs(sec)
  if (s < 90) return `${Math.round(s)} s`
  if (s < 5400) return `${Math.round(s / 60)} min`
  if (s < 36000) return `${(s / 3600).toFixed(1).replace('.0', '')} h`
  if (s < 172800) return `${Math.round(s / 3600)} h`
  if (s < 86400 * 90) return `${Math.round(s / 86400)} d`
  return `${(s / 86400 / 30.44).toFixed(0)} mo`
}
/** How an event stands in time: for 3 h, ended 2 h ago, 12 min ago, starts in 5 h. */
export function describeAge(e: Pick<Ev, 't0' | 't1' | 'open' | 'kind'>, t: number): string {
  if (e.t0 > t) return `starts in ${span(e.t0 - t)}`
  if ((e.open || e.t1 > t) && e.kind !== 'quake') return `for ${span(t - e.t0)}` // t may lie in the past
  if (e.t1 - e.t0 > (e.kind === 'weather' ? 0 : 5400)) return `ended ${span(t - e.t1)} ago`
  return t - e.t0 < 45 ? 'now' : `${span(t - e.t0)} ago`
}
export const ago = (t: number, now: number) => (now - t < 45 ? 'now' : span(now - t))

/** A real minus sign, and none before a zero. */
const sign = (s: string) => (s[0] !== '-' ? s : /[1-9]/.test(s) ? '−' + s.slice(1) : s.slice(1))
/** 1,234.5: by hand, because the browser's own formatter takes a tenth of a second to load. */
export function num(v: number | null | undefined, digits = 0): string {
  if (v == null || !Number.isFinite(v)) return '–'
  const [whole, part] = sign(v.toFixed(digits)).split('.')
  return whole.replace(/\B(?=(\d{3})+$)/g, ',') + (part ? '.' + part : '')
}
/** 1.42B, 284M, 12.3K: three significant figures. */
export function short(v: number | null | undefined): string {
  if (v == null || !Number.isFinite(v)) return '–'
  const a = Math.abs(v)
  for (const [size, unit] of [[1e12, 'T'], [1e9, 'B'], [1e6, 'M'], [1e3, 'K']] as const) {
    if (a >= size * 0.9995) {
      const x = v / size
      return sign(x.toFixed(Math.abs(x) >= 99.95 ? 0 : Math.abs(x) >= 9.995 ? 1 : 2)) + unit
    }
  }
  return sign(a >= 100 || Number.isInteger(v) ? v.toFixed(0) : v.toFixed(1))
}
/** With its sign. What rounds to nothing is neither more nor less: "±0", never "−0". */
export const signed = (v: number, digits = 0) => { const s = Math.abs(v).toFixed(digits); return (+s === 0 ? '±' : v > 0 ? '+' : '−') + s }
export const plural = (n: number, one: string, many = one + 's') => `${num(n)} ${n === 1 ? one : many}`

export function coords(lat: number, lon: number, digits = 1): string {
  return `${Math.abs(lat).toFixed(digits)}°${lat >= 0 ? 'N' : 'S'} ${Math.abs(lon).toFixed(digits)}°${lon >= 0 ? 'E' : 'W'}`
}
export function km(v: number): string {
  return v < 10 ? `${v.toFixed(1)} km` : `${num(v)} km`
}
const POINTS = ['N', 'NE', 'E', 'SE', 'S', 'SW', 'W', 'NW']
export const compass = (deg: number) => POINTS[Math.round((((deg % 360) + 360) % 360) / 45) % 8]

/** The headline measurement of an event, such as M 6.1 or 95 kt. A peak is always called one. */
export function measure(e: Pick<Ev, 'kind' | 'mag' | 'now' | 'unit' | 'sub'>): string {
  const m = e.mag
  if (!m) return ''
  switch (e.kind) {
    case 'quake': return `M ${m.toFixed(1)}`
    case 'storm': return e.now ? `${Math.round(e.now)} kt` : `up to ${Math.round(m)} kt`
    case 'air': return e.now ? `AQI ${aqi(e.now)}` : `peak AQI ${aqi(m)}`
    case 'fire': return `${num(m)} ${e.unit === 'MW' ? 'MW' : 'ha'}`
    case 'outage': return e.unit === '%' ? `−${Math.round(m)}%` : ''
    case 'space': return e.sub === 'geomag' ? `peak Kp ${m.toFixed(1)}` : e.sub === 'flare' ? `class ${xrayClass(m)}` : `${short(m)}${e.unit ? ' ' + e.unit : ''}`
    case 'object': return `${num(m, 2)} ${e.unit === 'LD' ? 'lunar distances' : 'kilotons'}`
    default: return `${short(m)}${e.unit ? ' ' + e.unit : ''}`
  }
}
/** What that headline figure is, and whether a model worked it out. */
export function figure(e: Pick<Ev, 'kind' | 'unit' | 'sub'>): [name: string, modelled: boolean] {
  switch (e.kind) {
    case 'quake': return ['Magnitude', false]
    case 'storm': return ['Winds', false]
    case 'air': return ['Modelled', true]
    case 'fire': return [e.unit === 'MW' ? 'Radiates' : 'Area', false]
    case 'outage': return ['Traffic', false]
    case 'unrest': return ['Coverage', false]
    case 'object': return e.unit === 'LD' ? ['Closest', true] : ['Energy', false]
    default: return ['Measured', false]
  }
}
/** Solar X-ray flux as a flare class: 1.2e-5 W/m² is M1.2. */
export function xrayClass(flux: number): string {
  if (!(flux > 0)) return '–'
  const exp = Math.max(-8, Math.min(-4, Math.floor(Math.log10(flux))))
  return `${'ABCMX'[exp + 8]}${(flux / 10 ** exp).toFixed(1)}`
}
/**
 * NOAA's geomagnetic storm scale. Kp comes in thirds, and 5.67 is written
 * "6 minus", which counts as a 6. Only a 9 minus stays below the top step.
 */
export const stormScale = (kp: number) => (kp >= 8.9 ? 5 : kp >= 7.6 ? 4 : kp >= 6.6 ? 3 : kp >= 5.6 ? 2 : kp >= 4.6 ? 1 : 0)

export const LEVELS = ['Information', 'Advisory', 'Caution', 'Warning'] as const

/** WMO weather code in a few words. */
export function sky(code: number | null | undefined): string {
  if (code == null) return '–'
  if (code === 0) return 'Clear'
  if (code <= 2) return 'Fair'
  if (code === 3) return 'Overcast'
  if (code <= 48) return 'Fog'
  if (code <= 57) return 'Drizzle'
  if (code <= 65) return code === 65 ? 'Heavy rain' : 'Rain'
  if (code <= 67) return 'Icy rain'
  if (code <= 77) return 'Snow'
  if (code <= 82) return 'Showers'
  if (code <= 86) return 'Snow showers'
  return code >= 96 ? 'Hail storm' : 'Thunder'
}
/** The index officially ends at 500. The model can go past it. */
export const aqi = (v: number | null | undefined) => (v == null ? '–' : v > 500 ? '500+' : String(Math.round(v)))

/** The US EPA's names for its air quality index bands. */
export function aqiBand(v: number | null | undefined): { name: string; level: 0 | 1 | 2 | 3 } {
  if (v == null) return { name: '–', level: 0 }
  if (v <= 50) return { name: 'Good', level: 0 }
  if (v <= 100) return { name: 'Moderate', level: 0 }
  if (v <= 150) return { name: 'Unhealthy for sensitive groups', level: 1 }
  if (v <= 200) return { name: 'Unhealthy', level: 2 }
  if (v <= 300) return { name: 'Very unhealthy', level: 2 }
  return { name: 'Hazardous', level: 3 }
}
/** Air quality is modelled, so it is magenta, unless it is bad enough to need a status colour. */
export const airInk = (v: number | null | undefined) => { const l = aqiBand(v).level; return l >= 2 ? `l${l}` : 'calc' }

/** When a volcano last erupted, by its year. */
export const eruption = (y: number | null) => (y === null ? 'no dated eruption' : y < 0 ? `last erupted about ${num(-y)} BC` : `last erupted ${y}`)
