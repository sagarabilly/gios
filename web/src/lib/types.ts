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
/** One set of satellite pictures: how fine it gets, how often it comes and how late. */
export interface Picture { max: number; step: '' | 'day' | 'half'; lag: number }
/** Any country on Earth. The twelve monitored ones also have their cities, as a Theatre. */
export interface Land extends Omit<Theatre, 'cities'> { polys: [number, number][][][] }
export interface Boot {
  now: number; theatres: Theatre[]; countries: Record<string, string>; ids: Record<number, string>
  spots: [iso3: string, lat: number, lon: number, rank: number][]
  kinds: KindInfo[]; outlets: string[]; layers: Record<string, Picture>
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

// -------------------------------------------------------- reference data sets

/** Airport weather reports, column by column. The last six lists are row numbers of the extremes. */
export interface Metar {
  t: number; id: string[]; lat: number[]; lon: number[]; elev: N[]; at: number[]; temp: N[]; dew: N[]; dir: N[]; spd: N[]; gust: N[]
  vis: N[]; qnh: N[]; wx: string[]; ceil: N[]; cat: string[]; raw: string[]
  hot: number[]; cold: number[]; windy: number[]; murky: number[]; high: number[]; low: number[]
}
export type Airports = Record<string, [name: string, iata: string, iso3: string]>
export interface Sigmet { id: string; fir: string; haz: string; note?: string; later?: boolean; base?: N; top?: N; from: number; to: number; raw: string; area: [number, number][] }
export interface Faa { apt: string; kind: string; why?: string; extent?: string; until?: string }
export interface Buoys { t: number; id: string[]; lat: number[]; lon: number[]; at: number[]; wind: N[]; gust: N[]; dir: N[]; wave: N[]; per: N[]; sea: N[]; air: N[]; pres: N[] }
export interface Gauge { id: string; name: string; iso3?: string; lat: number; lon: number; last: number }
export interface Ice { t: number; now: number; mid: N[]; lo: N[]; hi: N[]; this: N[]; last: N[]; rank: number; of: number; year: number }
export interface Nino { t: number; sst: number; a: number; e: number; w: number }
export interface Warming { months: [number, number][]; years: { y: number; v: number }[] }
export interface Peak { id: number; name: string; lat: number; lon: number; type?: string; last: N; elev: N; iso3?: string }
export interface Camera { id: string; name: string; volcano: string; vnum: number; lat: number; lon: number; t: number; night?: boolean }
export interface Launch { id: string; rocket: string; load?: string; status: string; t: number; prec?: string; who?: string; pad?: string; place?: string; lat: number; lon: number; orbit?: string; about?: string }
export interface SunSpot { id: number; lat: number; lon: number; area: number; spots: number; class?: string; mag?: string; m: number; x: number }
export interface Kev { total: number; released: number; latest: { cve: string; what: string; name: string; t: number; about: string; ransom?: boolean }[]; months: { t: number; n: number }[] }
export interface Wiki {
  news: { text: string; url: string }[]; day: number
  read: { title: string; about?: string; views: number; hist?: number[]; url: string }[]; past: { year: number; text: string; url: string }[]
}
export interface Advice { level: number; name: string; why?: string; t: number; url: string; slug?: string; ukt?: number; ukwhat?: string }
export interface Uprooted { year: number; ref: number; asy: number; idp: number; fled: number; fledAsk: number; oip?: number }

export interface Phone { n: string; by: string[] }
export interface Numbers {
  slug?: string; core: Partial<Record<'any' | 'police' | 'ambulance' | 'fire', Phone[]>>
  more?: { n: string; for: string; src: string; year?: number }[]; differ?: { n: string; for: string; src: string; year?: number }[]; notes?: string[]; itu?: number
}
export interface Safety { checked: string; sources: Record<string, { name: string; url: string; terms?: string }>; countries: Record<string, Numbers> }
export interface Guide {
  at: number; missing: string[]; holidays: { date: string; name: string; local: string; parts?: boolean }[]
  uk?: { slug: string; t: number; changed: string; alerts: string[] | null; lines: string[] | null }
}
export interface Station { id: string; name: string; iso3?: string; place?: string; lang?: string; about?: string; home?: string; kind: 'own' | 'list'; codec?: string; rate?: number; hls?: boolean; host: string }
export type LogCat = 'system' | 'feed' | 'event' | 'engine' | 'notice' | 'report' | 'radio'
export interface Entry { id: number; t: number; lv: Level; cat: LogCat; src?: string; text: string; ref?: string }

export interface Line { text: string; cites: string[]; ai?: boolean }
export interface Report {
  day: string; at: number; from: number; final: boolean; writer: 'rules' | 'local-ai'; model?: string; seconds: number; level: Level
  summary: Line[]; sections: { id: string; title: string; writer: string; lines: Line[] }[]
  facts: { id: string; topic: string; text: string; level: Level; event?: string; srcs: string[] }[]
  kept: number; dropped: { text: string; why: string }[]
}
export interface Desk { busy: boolean; phase: string; ai: boolean; model?: string; err?: string }
