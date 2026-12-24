export type Level = 0 | 1 | 2 | 3
export type Kind =
  | 'quake' | 'tsunami' | 'volcano' | 'storm' | 'flood' | 'weather' | 'fire'
  | 'air' | 'drought' | 'space' | 'outage' | 'unrest' | 'health' | 'object' | 'news'

export interface TrackPoint { t: number; lat: number; lon: number; w?: number }

/** One event as the live stream carries it. */
export interface Ev {
  id: string; src: string; n?: number; kind: Kind; sub?: string; title: string
  t0: number; t1: number; open?: boolean
  geo?: boolean; lat: number; lon: number; r?: number; iso3?: string
  /** For spells such as storms and smog: the strongest reading, and the latest one while it lasts. */
  mag?: number; now?: number; unit?: string; depth?: number
  level: Level; why?: string; tag?: string; track?: TrackPoint[]
  /** How it was graded at its strongest, if that differs from today. */
  worst?: { level: Level; why: string }
}

/** The same event with everything the server knows about it. */
export interface FullEvent extends Omit<Ev, 'n' | 'sub' | 'tag'> {
  note?: string; upd?: number; place?: string; url?: string
  props?: Record<string, any>; reports?: string[]
}

export type Grade = 'stated' | 'consistent' | 'sequence' | 'coverage' | 'chance'
export interface Relation {
  id: string; a: string; b: string; grade: Grade; rule?: string; lag: number; km: number
  statement: string; for: string[]; against: string[]
  seen?: number; expected?: number; p?: number; q?: number; drivers?: string[]; t: number
}
export interface Verdict {
  id: string; a: Kind; b: Kind; name: string; mechanism: string; ref: { title: string; url: string }
  hours: [number, number]; km: number; control?: boolean
  status: 'supported' | 'two-way' | 'not-seen' | 'too-little-data' | 'clean' | 'false-alarm'
  anchors: number; hits: number; expected: number; low: number; high: number
  p: number; q: number; backHits: number; backP: number; days: number
  placebo: number; placebos: number; statement: string
}
export interface Cell { a: Kind; b: Kind; lift: number; hits: number; anchors: number; p: number; q: number; known?: boolean }
export interface Situation { id: string; title: string; level: Level; events: string[]; kinds: Kind[]; t0: number; t1: number; iso3?: string }
export interface Audit {
  trust: 'nominal' | 'degraded'; note: string; tests: number; shown: number; rejected: number
  controls: number; controlsFired: number; placeboTests: number; placeboRate: number
  curve: number[]; limit: number; millis: number
}
export interface Analysis { at: number; relations: Relation[]; verdicts: Verdict[]; matrix: Cell[]; situations: Situation[]; audit: Audit }

export interface City { id: number; name: string; iso3: string; admin: string; lat: number; lon: number; pop: number; elev: number; tz: string; capital?: boolean }
export interface Theatre { id: number; iso3: string; iso2: string; name: string; short: string; region: string; lat: number; lon: number; rank: number; pop: number; cities: City[] }
export interface KindInfo { kind: Kind; code: string; name: string; about: string }
export interface Boot {
  now: number; theatres: Theatre[]; countries: Record<string, string>; ids: Record<number, string>
  kinds: KindInfo[]; outlets: string[]; layers: Record<string, number>
}

export interface Feed {
  id: string; name: string; org: string; class: string; home: string; terms: string; every: number
  state: 'waiting' | 'running' | 'ok' | 'failing' | 'idle' | 'resting' | 'done'
  last: number; next: number; took: number; count: number; fails: number; err?: string; note?: string
}
export interface HostUse { host: string; org: string; for: string; requests: number; cost: number; daily: number; bytes: number; errors: number; lastCode: number; lastAt: number }

type N = number | null
export interface CityNow {
  id: number; t: number; temp: N; feels: N; rh: N; rain: N; code: N; cloud: N; press: N; wind: N; dir: N; day: N
  aqi: N; pm25: N; pm10: N; o3: N; no2: N; so2: N; co: N; dust: N; uv: N; norm: N; aqNorm: N
}
export interface Stats { facts: Record<string, { v: number; y: number }>; history?: [number, number][] }
export interface Fleet { t: number; call: string[]; from: string[]; lat: number[]; lon: number[]; alt: number[]; spd: number[]; trk: number[]; vs: number[]; age: number[] }
export type Series = Record<string, [number, number][]>

export interface Line { text: string; cites: string[]; ai?: boolean }
export interface Report {
  day: string; at: number; from: number; final: boolean; writer: 'rules' | 'local-ai'; model?: string; seconds: number; level: Level
  summary: Line[]; sections: { id: string; title: string; writer: string; lines: Line[] }[]
  facts: { id: string; topic: string; text: string; level: Level; event?: string; srcs: string[] }[]
  kept: number; dropped: { text: string; why: string }[]
}
export interface Desk { busy: boolean; phase: string; ai: boolean; model?: string; err?: string }
