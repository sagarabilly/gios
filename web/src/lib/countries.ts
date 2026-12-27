/** Which country each spot on Earth belongs to: one number per spot, from the south pole up. */
export const WIDE = 4096, HIGH = 2048
let map: Uint8Array<ArrayBuffer> | null = null
let job: Promise<Uint8Array<ArrayBuffer>> | undefined

/** Loads the map once, whoever asks first. */
export const loadCountries = () =>
  (job ??= (async () => {
    const r = await fetch('/geo/country-id.bin')
    return (map = new Uint8Array(await new Response(r.body!.pipeThrough(new DecompressionStream('gzip'))).arrayBuffer()))
  })())

/** The country's number, or 0 at sea and before the map has arrived. */
export function countryAt(lat: number, lon: number): number {
  if (!map) return 0
  const x = Math.floor(((lon + 180) / 360) * WIDE) & (WIDE - 1)
  const y = Math.max(0, Math.min(HIGH - 1, Math.floor(((lat + 90) / 180) * HIGH)))
  return map[y * WIDE + x]
}

/** Other names that people type for a country: short ones, former ones, parts that are better known. */
const CALLED: Record<string, string> = {
  USA: 'us america', GBR: 'uk great britain england scotland wales northern ireland', ARE: 'uae emirates dubai abu dhabi', KOR: 'republic of korea rok', PRK: 'dprk', CHN: 'prc', PSE: 'palestinian territories gaza west bank',
  COD: 'drc dr congo kinshasa zaire', COG: 'congo brazzaville', CIV: 'ivory coast', NLD: 'holland dutch', MMR: 'burma', SWZ: 'swaziland', CPV: 'cape verde', CZE: 'czech republic', TLS: 'east timor', MKD: 'macedonia', TUR: 'turkiye', VAT: 'holy see', MAC: 'macau', FSM: 'federated states', LAO: 'lao',
}
let tongues: Intl.DisplayNames[] | undefined
/** What the search knows a country by besides its name. The browser adds the name in the reader's own language. */
export function otherNames(iso3: string, iso2 = ''): string {
  tongues ??= [...new Set(['en', ...(globalThis.navigator?.languages ?? [])])].slice(0, 4).map((l) => new Intl.DisplayNames([l], { type: 'region' }))
  return [iso3, CALLED[iso3], ...(/^[A-Z]{2}$/.test(iso2) ? tongues.map((t) => t.of(iso2)) : [])].filter(Boolean).join(' ')
}
