/** The moon's phase and when a satellite can be seen, worked out on this computer. */
import { ecfToLookAngles, eciToEcf, geodeticToEcf, gstime, propagate, type SatRec } from 'satellite.js'
import { span, utcDay } from './fmt'
import { dot, RAD, subsolar, sunAltitude, vec } from './sphere'
import type { Launch } from './types'

const turn = (x: number) => ((x % 360) + 360) % 360

/** Angle between moon and sun as seen from here: 0 new, 90 first quarter, 180 full. Good to about a degree. */
export function moonAngle(t: number): number {
  const c = (t / 86400 - 10957.5) / 36525 // centuries since J2000
  const d = 297.8501921 + 445267.1114034 * c
  const m = (357.5291092 + 35999.0502909 * c) * RAD
  const n = (134.9633964 + 477198.8675055 * c) * RAD
  const D = d * RAD
  return turn(d + 6.289 * Math.sin(n) - 2.1 * Math.sin(m) + 1.274 * Math.sin(2 * D - n) + 0.658 * Math.sin(2 * D) + 0.214 * Math.sin(2 * n) + 0.11 * Math.sin(D))
}
/** The next moment the moon stands at an angle, such as 180 for full. */
export function nextMoon(angle: number, t: number): number {
  let at = t + (turn(angle - moonAngle(t)) / 12.19075) * 86400
  for (let i = 0; i < 6; i++) {
    const off = ((angle - moonAngle(at) + 540) % 360) - 180
    at += (off / 12.19075) * 86400
  }
  return at < t ? nextMoon(angle, t + 86400) : at
}
export function moon(t: number) {
  const a = moonAngle(t)
  const lit = (1 - Math.cos(a * RAD)) / 2
  const name = a < 6 || a > 354 ? 'New moon' : a < 84 ? 'Waxing crescent' : a < 96 ? 'First quarter' : a < 174 ? 'Waxing gibbous' : a < 186 ? 'Full moon' : a < 264 ? 'Waning gibbous' : a < 276 ? 'Last quarter' : 'Waning crescent'
  return { angle: a, lit, name }
}
/** Outline of the lit part inside a circle of radius r around 0,0, as seen from the northern half. */
export function moonPath(angle: number, r: number): string {
  const right = angle < 180 // the lit side
  const k = Math.cos(angle * RAD) * r // half-width of the shadow's edge
  const bulge = angle < 90 || angle > 270 ? (right ? 0 : 1) : right ? 1 : 0
  return `M0 ${-r}A${r} ${r} 0 0 ${right ? 1 : 0} 0 ${r}A${Math.abs(k).toFixed(2)} ${r} 0 0 ${bulge} 0 ${-r}Z`
}

interface Group { region: number; latitude: number | null; longitude: number | null }
/**
 * Where groups of sunspots stand on a sun of radius r around 0,0, and where to
 * write their numbers: there where a number covers neither another one nor
 * another group, if a few tries find such places within the edge.
 */
export function sunspots(groups: Group[], r: number, edge: number) {
  const at = groups.filter((g) => g.latitude != null && g.longitude != null && Math.abs(g.longitude) < 80)
    .map((g) => ({ n: g.region, x: r * Math.cos(g.latitude! * RAD) * Math.sin(g.longitude! * RAD), y: -r * Math.sin(g.latitude! * RAD) }))
  const hit = (dx: number, dy: number, w: number, h: number) => Math.abs(dx) < w && Math.abs(dy) < h
  let best: number[][] = []
  for (let first = 0, least = Infinity; first < at.length && least > 0; first++) {
    const put = at.map(() => [NaN, NaN])
    let sum = 0
    for (let k = 0; k < 2 * at.length; k++) { // twice around, each time from another group
      if (k === at.length) sum = 0
      const i = (first + k) % at.length
      let low = Infinity
      for (const [dx, dy] of [[0, -16], [0, 17], [23, 0], [-23, 0], [17, -13], [-17, -13], [17, 13], [-17, 13]]) {
        const x = at[i].x + dx, y = at[i].y + dy
        let cost = hit(x, y, edge - 13, edge - 5) ? 0 : 3
        at.forEach((o, j) => { if (j !== i) cost += (hit(put[j][0] - x, put[j][1] - y, 26, 10) ? 2 : 0) + (hit(o.x - x, o.y - y, 21, 13) ? 1 : 0) })
        if (cost < low) [low, put[i]] = [cost, [x, y]]
      }
      sum += low
    }
    if (sum < least) [least, best] = [sum, put]
  }
  return at.map((g, i) => ({ ...g, tx: best[i][0], ty: best[i][1] }))
}

export interface Pass { from: number; to: number; high: number; rise: number; set: number }
/**
 * The next time a satellite can be seen with the naked eye: it stands at least
 * 10° up, it is lit by the sun, and the sky below is dark.
 */
export function nextPass(rec: SatRec, lat: number, lon: number, t: number, hours = 72): Pass | null {
  const me = { latitude: lat * RAD, longitude: lon * RAD, height: 0 }
  const ground = geodeticToEcf(me)
  let run: Pass | null = null
  for (let s = t; s < t + hours * 3600; s += 20) {
    const when = new Date(s * 1000)
    const p = propagate(rec, when)?.position
    if (!p || typeof p === 'boolean') return null
    const e = eciToEcf(p, gstime(when))
    // Quick refusal: below the horizon for certain, so most of an orbit costs little.
    if (e.x * ground.x + e.y * ground.y + e.z * ground.z < ground.x ** 2 + ground.y ** 2 + ground.z ** 2) {
      if (run) return run
      s += 40
      continue
    }
    const look = ecfToLookAngles(me, e)
    const up = look.elevation / RAD
    if (up < 10 || !sunlit([e.y, e.z, e.x], s) || sunAltitude(lat, lon, s) > -6) {
      if (run) return run
      continue
    }
    const az = turn(look.azimuth / RAD)
    if (!run) run = { from: s, to: s, high: up, rise: az, set: az }
    run.to = s
    run.set = az
    run.high = Math.max(run.high, up)
  }
  return run
}
/** Outside the Earth's shadow, taken as a plain cylinder. The position is in km, in the axes of sphere.ts. */
function sunlit(p: [number, number, number], t: number): boolean {
  const sun = vec(...subsolar(t))
  const along = dot(p, sun)
  return along > 0 || dot(p, p) - along * along > 6371 ** 2
}

/** Whether a launch has a time of day yet, and not just a month. */
export const timed = (l: Launch) => ['', 'SEC', 'MIN', 'HR'].includes(l.prec ?? '')
/** The time left as "T−5 h", or the day while no more is known. */
export const countdown = (l: Launch, t: number) => (timed(l) ? `T${l.t > t ? '−' : '+'}${span(Math.abs(l.t - t))}` : utcDay(l.t))
