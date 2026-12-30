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
export interface Theatre { id: number; iso3: string; iso2: string; name: string; short: string; region: string; lat: number; lon: number; rank: number; pop: number; cities: City[]; /** one of the G20 */ g20?: boolean; /** by the reader */ added?: boolean }
export interface KindInfo { kind: Kind; code: string; name: string; about: string }
/** One set of satellite pictures: how fine it gets, how often it comes and how late. */
export interface Picture { max: number; step: '' | 'day' | 'half'; lag: number }
/** Any country on Earth. The watched ones also have their cities, as a Theatre. */
export interface Land extends Omit<Theatre, 'cities'> { polys: [number, number][][][]; /** how many cities could be watched */ towns?: number; /** the capital, if any city is known */ first?: City[] }
export interface Boot {
  build?: string
  now: number; theatres: Theatre[]; countries: Record<string, string>; ids: Record<number, string>; iso2: Record<string, string>
  /** Which country lives by each time zone. */
  zones: Record<string, string>
  spots: [iso3: string, lat: number, lon: number, rank: number][]
  kinds: KindInfo[]; outlets: string[]; layers: Record<string, Picture>
}

export interface Feed {
  id: string; name: string; org: string; class: string; home: string; terms: string; every: number
  /** Kept open instead of asked now and then. */
  live?: boolean
  /** The name of the free key it needs. */
  key?: string
  /** Kept inside the program, so it answers without internet too. */
  own?: boolean
  state: 'waiting' | 'running' | 'ok' | 'failing' | 'idle' | 'resting' | 'done' | 'off'
  last: number; next: number; took: number; count: number; fails: number; err?: string; note?: string
}
export interface HostUse { host: string; org: string; for: string; requests: number; cost: number; daily: number; bytes: number; errors: number; lastCode: number; lastAt: number }

export type N = number | null
export interface CityNow {
  id: number; t: number; temp: N; feels: N; rh: N; rain: N; code: N; cloud: N; press: N; wind: N; dir: N; day: N
  aqi: N; pm25: N; pm10: N; o3: N; no2: N; so2: N; co: N; dust: N; uv: N; norm: N; aqNorm: N
  /** an airport `far` km away sees `sees` km, where the air of the model would leave `most` */
  doubt?: { at: number; id: string; far: number; sees: number; most: number }
}
export interface Stats { facts: Record<string, { v: number; y: number }>; history?: [number, number][] }
/** Aircraft of the whole world, column by column. Heights and speeds are null where a plane sends none. */
export interface Fleet {
  t: number; hex: string[]; call: string[]; from: string[]; lat: number[]; lon: number[]; alt: N[]; spd: N[]; trk: number[]; vs: number[]; age: number[]; sq: string[]
  org: string[]; dst: string[]; ports: Record<string, Airport>; lines: Record<string, string>
}
export type Series = Record<string, [number, number][]>

// -------------------------------------------------------- reference data sets

/** Airport weather reports, column by column. The last six lists are row numbers of the extremes. */
export interface Metar {
  t: number; id: string[]; lat: number[]; lon: number[]; elev: N[]; at: number[]; temp: N[]; dew: N[]; dir: N[]; spd: N[]; gust: N[]
  vis: N[]; qnh: N[]; wx: string[]; ceil: N[]; cat: string[]; raw: string[]
  hot: number[]; cold: number[]; windy: number[]; murky: number[]; high: number[]; low: number[]
  /** Rows that hold no record: the airports around contradict them, or the pressure at sea level was worked out high above the sea. */
  odd?: Partial<Record<Judged, number[]>>
}
export type Judged = 'temp' | 'spd' | 'qnh'
export type Airports = Record<string, [name: string, iata: string, iso3: string]>
export interface Sigmet { id: string; fir: string; haz: string; note?: string; later?: boolean; base?: N; top?: N; from: number; to: number; raw: string; area: [number, number][] }
export interface Faa { apt: string; kind: string; why?: string; extent?: string; until?: string }
export interface Buoys { t: number; id: string[]; lat: number[]; lon: number[]; at: number[]; wind: N[]; gust: N[]; dir: N[]; wave: N[]; per: N[]; sea: N[]; air: N[]; pres: N[] }
export interface Gauge { id: string; name: string; iso3?: string; lat: number; lon: number; last: number }
export interface Ice { t: number; now: number; mid: N[]; lo: N[]; hi: N[]; this: N[]; last: N[]; rank: number; of: number; year: number }
export interface Nino { t: number; sst: number; a: number; e: number; w: number }
export interface Warming { months: [number, number][]; years?: { y: number; v: number }[] }
export interface Peak { id: number; name: string; lat: number; lon: number; type?: string; last: N; elev: N; iso3?: string }
export interface Camera { id: string; name: string; volcano: string; vnum: number; lat: number; lon: number; t: number; night?: boolean }
export interface Launch { id: string; rocket: string; load?: string; status: string; t: number; prec?: string; who?: string; pad?: string; place?: string; lat: number; lon: number; orbit?: string; about?: string }
export interface SunSpot { id: number; lat: number; lon: number; area: number; spots: number; class?: string; mag?: string; m: number; x: number }
export interface Kev { total: number; released: number; latest: { cve: string; what: string; name: string; t: number; about: string; ransom?: boolean }[]; months: { t: number; n: number }[] }
export interface Wiki {
  news: { text: string; url: string }[]; day: number
  read: { title: string; about?: string; views: number; hist?: number[]; url: string }[]; past: { year: number; text: string; url: string }[]
}
/** What two governments tell about a country. Some places, such as the United States, have only the British part. */
export interface Advice { level?: number; name?: string; why?: string; t?: number; url?: string; slug?: string; ukt?: number; ukwhat?: string }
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

// ------------------------------------------------------ markets and economies

export interface Quote {
  id: string; name: string; what: string; group: 'index' | 'share' | 'material' | 'coin' | 'fx'; iso3?: string; unit?: string; dp: number
  p: number; d?: number; w?: number; m?: number; lo?: number; hi?: number; t: number; live?: boolean; thin?: boolean; shut?: boolean; src: string; s?: number[]
  /** From when to when a token had left the price it follows. */
  away?: [number, number]
}
export interface Course { id: string; span: string; src: string; line: [number, number][] }
export interface Exchange { code: string; name: string; city: string; iso3: string; lat: number; lon: number; offset: number; open: [number, number][] | null; shut?: string[]; sure?: boolean; note?: string }
/** Units of a country's money for one US dollar, now and earlier. */
export interface Money { code: string; name: string; rate: number; date: string; day?: number; week?: number; month?: number; year?: number }
/** What one US dollar buys, by the code of the currency. */
export interface Rates { t: number; rates: Record<string, number> }
export interface Yields { terms: number[]; now: N[]; week: N[]; month: N[]; start: N[]; t: number[]; days: number[]; two: N[]; ten: N[] }
export interface Policy { rate: number; was?: number; since: number; at: number; line: [number, number][] }
export type Forecast = Partial<Record<'growth' | 'prices' | 'jobless' | 'debt' | 'gdp' | 'each', [year: number, v: number][]>>
export interface Outlook { issued: number; of: Record<string, Forecast> }
export type Monthly = Partial<Record<'prices' | 'stocks' | 'exports' | 'imports' | 'industry' | 'reserves' | 'jobless', [number, number][]>>
export interface Months { of: Record<string, Monthly>; oecd: Record<string, string> }
export interface Food { t: number[]; v: Record<'all' | 'meat' | 'dairy' | 'cereals' | 'oils' | 'sugar', number[]> }
/** Who leads a country, by Wikipedia's list and Wikidata. */
export interface Leader { id?: string; name: string; role?: string; page?: string; since?: string; party?: string }
export interface Heads { state?: Leader[]; gov?: Leader[]; /** whom Wikidata names instead */ other?: string[] }
export interface Election { iso3: string; chamber: string; upper?: boolean; day: string; next?: string; seats?: number; turnout?: number; women?: number; part?: boolean; early?: boolean; /** nobody voted: all its members are appointed */ named?: boolean; by?: { p: string; n: number }[]; more?: number; about?: string }
/** Figures from Our World in Data, and two facts in words. */
export interface Living { facts: Record<string, { v: number; y: number }>; words?: Record<string, { v: string; y: number }> }
export interface Site { id: number; name: string; lat: number; lon: number; iso3: string[]; kind: 'c' | 'n' | 'm'; year: number; danger?: boolean; about?: string }
export interface Custom { id: string; name: string; iso3: string[]; year: number; list: string; about?: string }
export interface Heritage { sites: Site[]; customs: Custom[] }
export interface Harvest { key: string; name: string; year: number; world: number; iso3: string[]; t: number[] }
export interface Flow { total: number; iso3: string[]; v: number[]; n: number; /** sellers that are counted by what their buyers told */ heard?: string[] }
export interface Good { code: string; name: string; group: string; about: string; out: Flow; in: Flow }
export interface Goods { year: number; of: Good[] }
export interface Commerce { iso3: string; year: number; out: number; in: number; sell: { k: string; v: number }[]; buy: { k: string; v: number }[]; to: { k: string; v: number }[]; from: { k: string; v: number }[] }
/** Large works and mines, column by column. */
export interface Plants { year: number; kinds: string[]; name: string[]; iso3: string[]; kind: number[]; lat: number[]; lon: number[]; co2: number[]; cap: number[]; owner: string[]; how: string[] }
export interface Shares { text?: string; of?: [name: string, percent: number][]; year?: number; note?: string }
/** A country as the last World Factbook described it. */
export interface Nation {
  formal?: string; own?: string; form?: string; capital?: string; law?: string; votes?: string; since?: string; constitution?: string; chosen?: string; nextHead?: string; parties?: string
  peoples?: Shares; tongues?: Shares; faiths?: Shares; demonym?: string; holiday?: string; symbols?: string; colours?: string; anthem?: string; story?: string
  crops?: string; industry?: string; resources?: string; sells?: string; sellsTo?: string; buys?: string; buysFrom?: string
}
export interface Story { t: number; text: string; url: string; from: string; bank?: boolean }

// ------------------------------------------------------------- ships and trade

/** Ships by their own radio reports, column by column. */
export interface Ships {
  t: number; src: string[]; id: number[]; name: string[]; call: string[]; imo: number[]; flag: string[]; kind: number[]; lat: number[]; lon: number[]; spd: number[]; trk: number[]; hdg: number[]
  nav: number[]; dest: string[]; eta: string[]; len: number[]; wid: number[]; dr: number[]; age: number[]; from: number[]
  /** The row of `goals` that each ship is bound for, or -1. */
  to?: number[]; goals?: { name: string; iso3?: string; at?: [lat: number, lon: number] }[]
}
export interface WxShips { t: number; lat: number[]; lon: number[]; wind: N[]; dir: N[]; wave: N[]; hpa: N[]; air: N[]; sea: N[] }
export interface Strait { id: string; name: string; lat: number; lon: number; n: number[]; tank: number[]; box: number[]; cap: number[]; then: number; thencap: number; usual: number; goods: string[] | null }
export interface Straits { t0: number; t1: number; of: Strait[] }
export interface PortList {
  t0: number; t1: number; id: string[]; name: string[]; iso3: string[]; code: string[]; lat: number[]; lon: number[]; year: number[]; mix: number[][]; goods: (string[] | null)[]
  in: number[]; out: number[]; week: number[]; usual: number[]; tin: number[]; tout: number[]
}
export interface SeaTrade { calls: number; in: number; out: number; then: { calls: number; in: number; out: number }; days?: number[]; tin?: number[]; tout?: number[] }
export interface Trade { t0: number; t1: number; of: Record<string, SeaTrade> }
export interface Disruption { id: number; kind: string; name: string; text: string; level: string; from: number; to: number; lat: number; lon: number; ports: string[] | null }
export interface PortCall { port: string; iso3: string; ship: string; mmsi?: number; call?: string; kind?: string; from?: string; to?: string; berth?: string; state: 'due' | 'in' | 'left'; t: number; until?: number }
export interface Crossing { name: string; bridge?: string; iso3: string; open: boolean; truck: N; lanes: N; car: N; cars: N; foot: N }
export interface Waterway { id: string; name: string; iso3: string; lat: number; lon: number; unit: string; org: string; about: string; mean?: number; low?: number; line: [number, number][] }

// -------------------------------------------------------------------- flights

export interface Airport { icao: string; iata?: string; name: string; city?: string; iso2?: string; lat: number; lon: number; ft?: number }
export interface Airline { icao: string; iata?: string; name: string }
export interface Seen { hex: string; call: string; type?: string; reg?: string; fl: N; gs: N; trk: N; vs: N; lat: number; lon: number; age: number; emerg?: boolean; mil?: boolean; sq?: string; org?: string; dst?: string }
export interface Sky { t: number; ac: Seen[]; ports: Record<string, Airport> }
export interface Plane {
  t: number; hex: string; heard: boolean; call: string; type?: string; about?: string; reg?: string; year?: string; ground?: boolean; ft: N; set?: N; gs: N; mach?: N; trk: N; vs: N; wind?: N; dir?: N; out?: N
  lat: N; lon: N; age: number; sq?: string; alarm?: string; mil?: boolean; airline?: Airline; route?: Airport[]; org?: string; dst?: string
  /** Speed and direction are worked out from the way flown. */
  rough?: boolean
}
export interface Path { hex: string; call: string; line: [t: number, lat: number, lon: number, m: number, ground: number][] }
export interface FlightOf { call: string; airline?: Airline; route: Airport[]; plane?: Plane }
export interface Slot { t: number; e?: number; no: string[]; call?: string; line?: string; place: string[]; city?: string; state: 'due' | 'expected' | 'late' | 'boarding' | 'left' | 'landed' | 'arrived' | 'cancelled'; gate?: string; hall?: string; belt?: string; type?: string }
export interface Board { code: string; org: string; home: string; t: number; in: Slot[]; out: Slot[] }
export interface Hubs { icao: string[]; iata: string[]; name: string[]; city: string[]; iso3: string[]; lat: number[]; lon: number[]; n: number[]; boards: string[] }

// --------------------------------------------------------- power and services

export type Fuel = 'coal' | 'gas' | 'oil' | 'fuel' | 'nuclear' | 'hydro' | 'wind' | 'solar' | 'bio' | 'geo' | 'other' | 'storage'
export interface PowerGrid { id: string; name: string; iso3: string; org: string; home: string; t: number; mw: Partial<Record<Fuel, number>>; make: number; load: number; net?: number; co2?: number; note?: string; lack?: Fuel[] }
export interface Service { id: string; name: string; about: string; home: string; state: 'ok' | 'minor' | 'major' | 'critical' | 'silent'; text: string; open: string[] | null; since?: number }
export interface Craft { name: string; up?: boolean; down?: boolean; rate?: number; band?: string; km?: number; rtlt?: number }
export interface Dsn { t: number; dishes: { name: string; site: string; lat: number; lon: number; az: number; el: number; wind?: number; doing?: string; with: Craft[] | null }[] }
