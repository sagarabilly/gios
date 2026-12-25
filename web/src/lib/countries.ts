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
