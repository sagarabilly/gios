export const RAD = Math.PI / 180
export const EARTH_KM = 6371
export type V3 = [number, number, number]

/** Unit vector for a place: north pole up, Greenwich toward +z, 90°E toward +x. */
export function vec(lat: number, lon: number, r = 1): V3 {
  const c = Math.cos(lat * RAD) * r
  return [c * Math.sin(lon * RAD), Math.sin(lat * RAD) * r, c * Math.cos(lon * RAD)]
}
export function latlon(v: V3): [number, number] {
  const n = Math.hypot(...v)
  return [Math.asin(v[1] / n) / RAD, Math.atan2(v[0], v[2]) / RAD]
}
export const dot = (a: V3, b: V3) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2]
export const wrap = (lon: number) => ((((lon + 180) % 360) + 360) % 360) - 180

export function distance(la: number, lo: number, lb: number, lp: number): number {
  const h = Math.sin(((lb - la) * RAD) / 2) ** 2 + Math.cos(la * RAD) * Math.cos(lb * RAD) * Math.sin(((lp - lo) * RAD) / 2) ** 2
  return 2 * EARTH_KM * Math.asin(Math.min(1, Math.sqrt(h)))
}
export function bearing(la: number, lo: number, lb: number, lp: number): number {
  const y = Math.sin((lp - lo) * RAD) * Math.cos(lb * RAD)
  const x = Math.cos(la * RAD) * Math.sin(lb * RAD) - Math.sin(la * RAD) * Math.cos(lb * RAD) * Math.cos((lp - lo) * RAD)
  return (Math.atan2(y, x) / RAD + 360) % 360
}
/** The point a distance along a bearing. */
export function travel(lat: number, lon: number, deg: number, dist: number): [number, number] {
  const d = dist / EARTH_KM
  const a = Math.asin(Math.sin(lat * RAD) * Math.cos(d) + Math.cos(lat * RAD) * Math.sin(d) * Math.cos(deg * RAD))
  const b = lon * RAD + Math.atan2(Math.sin(deg * RAD) * Math.sin(d) * Math.cos(lat * RAD), Math.cos(d) - Math.sin(lat * RAD) * Math.sin(a))
  return [a / RAD, wrap(b / RAD)]
}
/** Points along the great circle between two unit vectors. */
export function greatCircle(a: V3, b: V3, n: number): V3[] {
  const w = Math.acos(Math.max(-1, Math.min(1, dot(a, b))))
  if (w < 1e-6) return [a, b]
  return Array.from({ length: n + 1 }, (_, i) => {
    const p = Math.sin((1 - i / n) * w) / Math.sin(w)
    const q = Math.sin((i / n) * w) / Math.sin(w)
    return [a[0] * p + b[0] * q, a[1] * p + b[1] * q, a[2] * p + b[2] * q]
  })
}
/** Where the sun stands overhead, good to about a hundredth of a degree. */
export function subsolar(t: number): [number, number] {
  const d = t / 86400 - 10957.5 // days since J2000
  const g = (357.529 + 0.98560028 * d) * RAD
  const q = 280.459 + 0.98564736 * d
  const l = (q + 1.915 * Math.sin(g) + 0.02 * Math.sin(2 * g)) * RAD
  const e = (23.439 - 0.00000036 * d) * RAD
  const ra = Math.atan2(Math.cos(e) * Math.sin(l), Math.cos(l)) / RAD
  const gmst = (18.697374558 + 24.06570982441908 * d) * 15
  return [Math.asin(Math.sin(e) * Math.sin(l)) / RAD, wrap(ra - gmst)]
}
export function sunAltitude(lat: number, lon: number, t: number): number {
  const [a, b] = subsolar(t)
  return 90 - distance(lat, lon, a, b) / EARTH_KM / RAD
}

/** Whether a place lies inside a ring of longitudes and latitudes, the date line allowed for. */
export function within(ring: [number, number][], lat: number, lon: number): boolean {
  // Longitudes measured from the place, each one next to the one before it.
  const x: number[] = []
  for (const [lo] of ring) x.push(x.length ? x.at(-1)! + wrap(lo - lon - x.at(-1)!) : wrap(lo - lon))
  const inside = (at: number) => {
    let odd = false
    for (let i = 0, j = ring.length - 1; i < ring.length; j = i++) {
      const a = ring[i][1], b = ring[j][1]
      if (a > lat !== b > lat && at < ((x[j] - x[i]) * (lat - a)) / (b - a) + x[i]) odd = !odd
    }
    return odd
  }
  return inside(0) || inside(360) || inside(-360)
}
