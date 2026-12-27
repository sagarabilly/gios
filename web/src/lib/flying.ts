/** Airport weather reports and warnings to pilots, put into plain words. */
import type { Airports, Judged, Metar, Sigmet } from './types'
import { distance } from './sphere'
import { pen } from './theme'

/** How far a pilot can see and how low the clouds hang decide the category. */
export const CATEGORY: Record<string, { name: string; about: string; level: 0 | 1 | 2 | 3; ink: string }> = {
  VFR: { name: 'Visual', about: 'Clear enough to fly by sight', level: 0, get ink() { return pen.green } },
  MVFR: { name: 'Marginal', about: 'Cloud under 3,000 ft or less than 8 km to see', level: 1, get ink() { return pen.title } },
  IFR: { name: 'Instrument', about: 'Cloud under 1,000 ft or less than 5 km to see', level: 2, get ink() { return pen.amber } },
  LIFR: { name: 'Low instrument', about: 'Cloud under 500 ft or less than 1.6 km to see', level: 3, get ink() { return pen.red } },
}
export const CATEGORIES = ['VFR', 'MVFR', 'IFR', 'LIFR'] as const

export const HAZARD: Record<string, string> = {
  TS: 'Thunderstorms', TSGR: 'Thunderstorms with hail', TURB: 'Turbulence', ICE: 'Icing', VA: 'Volcanic ash', MTW: 'Mountain waves', DS: 'Dust storm', SS: 'Sandstorm', TC: 'Tropical cyclone', GR: 'Hail', RDOACT_CLD: 'Radioactive cloud',
}
export const hazard = (h: string) => HAZARD[h] ?? (h || 'Hazard')
/** Warnings that name a volcano, a cyclone or a radioactive cloud stand out. */
export const grave = (s: Pick<Sigmet, 'haz'>) => s.haz === 'VA' || s.haz === 'TC' || s.haz === 'RDOACT_CLD'

const MANNER: Record<string, string> = { EMBD: 'hidden in cloud', OBSC: 'hard to see', FRQ: 'close together', SQL: 'in a line', OCNL: 'occasional', ISOL: 'single', GR: 'with hail', FZRA: 'freezing rain' }
const FILLER = new Set(['ERUPTION', 'CLD', 'CLOUD', 'ASH', 'MT', 'MOUNT', 'VOLCAN', 'VOLCANO', 'VA', 'TC', 'FROM', 'NN', 'UNNAMED'])
const LINKS = new Set(['DE', 'DEL', 'LA', 'LAS', 'LOS', 'OF', 'THE'])

/** "SEV ICE" becomes "Severe icing", "VA ERUPTION MT IBU" becomes "Volcanic ash, Ibu". */
export function warning(s: Pick<Sigmet, 'haz' | 'note'>): string {
  const words = (s.note ?? '').toUpperCase().split(/[^\p{L}\p{N}'-]+/u).filter(Boolean)
  const name = hazard(s.haz)
  if (s.haz === 'VA' || s.haz === 'TC') {
    const who = words.filter((w) => !FILLER.has(w)).map((w, i) => (i && LINKS.has(w) ? w.toLowerCase() : w[0] + w.slice(1).toLowerCase()))
    return who.length ? `${name}, ${who.join(' ')}` : name
  }
  const grade = words.includes('SEV') ? 'Severe ' : words.includes('HVY') ? 'Heavy ' : ''
  return [grade ? grade + name.toLowerCase() : name, ...words.map((w) => MANNER[w]).filter(Boolean)].join(', ')
}

const WHAT: Record<string, string> = {
  DZ: 'drizzle', RA: 'rain', SN: 'snow', SG: 'snow grains', IC: 'ice crystals', PL: 'ice pellets', GR: 'hail', GS: 'small hail', UP: 'precipitation', BR: 'mist', FG: 'fog', FU: 'smoke',
  VA: 'volcanic ash', DU: 'dust', SA: 'sand', HZ: 'haze', PY: 'spray', PO: 'dust whirls', SQ: 'squalls', FC: 'funnel cloud', SS: 'sandstorm', DS: 'dust storm',
}
const pairs = (s: string): string[] => s.match(/../g) ?? []

/** "+TSRA BR" becomes "thunderstorm, heavy rain, mist". Codes nobody knows are left out. */
export function weatherWords(code: string): string {
  const out: string[] = []
  for (const raw of code.trim().split(/\s+/)) {
    const m = /^([+-]|VC|RE)?((?:MI|PR|BC|DR|BL|SH|TS|FZ)*)((?:[A-Z]{2})*)$/.exec(raw)
    if (!m || !raw) continue
    const how = pairs(m[2])
    const what = pairs(m[3]).map((x) => WHAT[x]).filter(Boolean)
    if (!what.length && !how.length) continue
    const strength = m[1] === '+' ? 'heavy ' : m[1] === '-' ? 'light ' : ''
    const ice = how.includes('FZ') ? 'freezing ' : how.includes('BL') ? 'blowing ' : how.includes('DR') ? 'drifting ' : how.includes('MI') ? 'shallow ' : how.includes('BC') ? 'patches of ' : how.includes('PR') ? 'partial ' : ''
    if (how.includes('TS')) out.push('thunderstorm')
    if (what.length) out.push(strength + ice + what.join(' and ') + (how.includes('SH') ? ' showers' : ''))
    else if (how.includes('SH')) out.push('showers')
    if (m[1] === 'VC' && out.length) out[out.length - 1] += ' nearby'
  }
  return [...new Set(out)].join(', ')
}

/** Rows of the report that belong to one country, best-known airports first. */
export function inCountry(m: Metar, ports: Airports, iso: string): number[] {
  const rows: [number, number][] = []
  for (let i = 0; i < m.id.length; i++) {
    const p = ports[m.id[i]]
    if (p?.[2] === iso) rows.push([i, (p[1] ? 2 : 0) + (/\bintl\b|international/i.test(p[0]) ? 2 : 0)])
  }
  return rows.sort((a, b) => b[1] - a[1] || (m.id[a[0]] < m.id[b[0]] ? -1 : 1)).map((r) => r[0])
}
/** The nearest airport that reports, and how far away it is. */
const judged = new WeakMap<Metar, Map<Judged, Set<number>>>()
/** Whether this reading holds no record. A broken thermometer would win every time. */
export function odd(m: Metar, col: Judged, i: number): boolean {
  let all = judged.get(m)
  if (!all) judged.set(m, (all = new Map()))
  let rows = all.get(col)
  if (!rows) all.set(col, (rows = new Set(m.odd?.[col])))
  return rows.has(i)
}
/** The row with the highest reading, or with the lowest one. */
export function record(m: Metar, col: Judged, rows: readonly number[], way: 1 | -1): number | undefined {
  const v = m[col]
  return rows.reduce<number | undefined>((b, i) => (v[i] !== null && !odd(m, col, i) && (b === undefined || v[i]! * way > v[b]! * way) ? i : b), undefined)
}
export function nearestReport(m: Metar | undefined, lat: number, lon: number, most = 80): { i: number; km: number } | null {
  let best: { i: number; km: number } | null = null
  for (let i = 0; i < (m?.id.length ?? 0); i++) {
    if (Math.abs(m!.lat[i] - lat) > 2 || m!.temp[i] === null || odd(m!, 'temp', i)) continue
    const km = distance(lat, lon, m!.lat[i], m!.lon[i])
    if (km <= most && km < (best?.km ?? 1e9)) best = { i, km }
  }
  return best
}
/** "Jakarta/Soekarno-Hatta Intl" reads better as "Jakarta, Soekarno-Hatta". */
export const airportName = (ports: Airports | undefined, id: string) =>
  (ports?.[id]?.[0] || id).replace(/\s+(Intl|International)(\s+(Airport|Arpt))?$/i, '').replace(/\s*\/\s*/g, ', ')
/** Every report is in feet; the cloud base stands with its height in metres for everyone else. */
export const feet = (v: number) => `${Math.round(v / 100) * 100}`.replace(/\B(?=(\d{3})+$)/g, ',') + ' ft'
export const flightLevel = (v: number | null | undefined) => (v == null ? '' : v <= 0 ? 'the ground' : v >= 10000 ? `FL${Math.round(v / 100)}` : feet(v))
