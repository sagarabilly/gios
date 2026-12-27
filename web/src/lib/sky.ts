/**
 * Aircraft as they move: the whole world now and then, every few seconds where
 * somebody looks from near, and one aircraft in all its detail.
 */
import { batch, createEffect, createMemo, createRoot, createSignal, on, onCleanup } from 'solid-js'
import type { Airport, Fleet, FlightOf, Hubs, N, Path, Plane, Sky } from './types'
import { boot, data, get, live, now, wall } from '../state'
import { plane } from './chosen'
import { num, span } from './fmt'
import { distance, travel } from './sphere'

const KT = 0.514444, FT = 0.3048
/** The country an airport lies in, by its three letters. */
export const landOf = (a?: Airport) => (a?.iso2 ? boot()?.iso2[a.iso2] : undefined)
/** The world's aircraft with what is only known of those seen from near. */
export interface Craft extends Fleet { type: string[]; reg: string[]; mil: boolean[] }

const told = data<Fleet>('flights')
/** The last picture of the world, as long as it says something about now. After two hours most of those aircraft have landed. */
const world = createRoot(() => { const old = createMemo(() => { const f = told(); return !f || now() - f.t > 7200 }); return createMemo(() => (old() ? undefined : told())) })
interface Around { sky: Sky; lat: number; lon: number }
const [around, setAround] = createSignal<Around | null>(null)
/** The middle of what the globe shows from near, in whole degrees like "35 139", or nothing from afar. */
export const [closeUp, setCloseUp] = createSignal<string | null>(null)
/** Why the picture from near is not renewed, if it is not. */
export const [dimmed, setDimmed] = createSignal('')
export const REACH = 463 // km, 250 nautical miles, the widest circle one may ask for

/** The chosen aircraft as last heard, the way it has flown, and why nothing is heard, if so. */
export const [craft, setCraft] = createSignal<Plane | null>(null)
export const [trail, setTrail] = createSignal<Path['line']>([])
/** The way flown has a point every 15 minutes at least. A longer hole, in seconds, means that nobody heard the aircraft. */
export const HOLE = 1500
export const [lost, setLost] = createSignal('')
/** Whether the globe stays with it. */
export const [tailing, setTailing] = createSignal(false)

/** Asks again and again while the window is open, never twice at once. */
function every(ms: number, ask: () => Promise<void>) {
  let stop = false, timer = 0
  const step = async () => {
    if (!document.hidden) await ask()
    if (!stop) timer = window.setTimeout(step, ms)
  }
  void step()
  onCleanup(() => ((stop = true), clearTimeout(timer)))
  return () => stop
}

/** Where a plane of the list is at time t, if it has kept its course. */
export function reckon(f: Fleet, i: number, t = Date.now() / 1000): [number, number] {
  return travel(f.lat[i], f.lon[i], f.trk[i], (Math.max(0, Math.min(1800, t - f.t + f.age[i])) * (f.spd[i] ?? 0)) / 1000)
}

/**
 * Lays the fresh picture of one region over the older one of the world. A
 * plane that only the older picture has is dropped if others are heard near
 * it now, for then it has landed or left. Without anyone near, there may
 * just be no receiver.
 */
export function blend(f: Fleet | undefined, a: Around | null, t: number): Craft | undefined {
  if (!f && !a) return undefined
  const t0 = f?.t ?? a!.sky.t
  const out: Craft = { t: t0, hex: [], call: [], from: [], lat: [], lon: [], alt: [], spd: [], trk: [], vs: [], age: [], sq: [], org: [], dst: [], type: [], reg: [], mil: [], ports: { ...f?.ports, ...a?.sky.ports }, lines: f?.lines ?? {} }
  const near = a && t - a.sky.t < 120 ? a : null
  const seen = new Set(near?.sky.ac.map((c) => c.hex))
  const of = new Map<string, number>()
  for (let i = 0; i < (f?.lat.length ?? 0); i++) {
    if (landed(f!, i, t)) continue
    if (near && f) {
      if (seen.has(f.hex[i])) { of.set(f.hex[i], i); continue }
      if (Math.abs(f.lat[i] - near.lat) < 9) {
        const [la, lo] = reckon(f, i, t)
        if (distance(la, lo, near.lat, near.lon) < REACH && near.sky.ac.some((c) => Math.abs(c.lat - la) < 1.1 && distance(la, lo, c.lat, c.lon) < 110)) continue
      }
    }
    out.hex.push(f!.hex[i]); out.call.push(f!.call[i]); out.from.push(f!.from[i]); out.lat.push(f!.lat[i]); out.lon.push(f!.lon[i]); out.alt.push(f!.alt[i]); out.spd.push(f!.spd[i])
    out.trk.push(f!.trk[i]); out.vs.push(f!.vs[i]); out.age.push(f!.age[i]); out.sq.push(f!.sq[i]); out.org.push(f!.org[i]); out.dst.push(f!.dst[i]); out.type.push(''); out.reg.push(''); out.mil.push(false)
  }
  for (const c of near?.sky.ac ?? []) {
    const i = of.get(c.hex)
    out.hex.push(c.hex); out.call.push(c.call); out.from.push(i === undefined ? '' : f!.from[i]); out.lat.push(c.lat); out.lon.push(c.lon); out.alt.push(c.fl === null ? null : c.fl * 100 * FT); out.spd.push(c.gs === null ? null : c.gs * KT)
    out.trk.push(c.trk ?? 0); out.vs.push(((c.vs ?? 0) * FT) / 60); out.age.push(t0 - near!.sky.t + c.age); out.sq.push(c.sq ?? ''); out.org.push(c.org ?? ''); out.dst.push(c.dst ?? ''); out.type.push(c.type ?? ''); out.reg.push(c.reg ?? ''); out.mil.push(!!c.mil)
  }
  return out
}

/** Whether the picture of a region or of the world is the last to have heard an aircraft that is also asked for on its own. */
export const newer = (f: Fleet, i: number, c: Plane) => f.age[i] < f.t - c.t + c.age

/** Not every message tells everything. Speed and direction change slowly, so they may come from a picture of the world that is not much older. */
export function filled(p: Plane, f: Fleet | undefined): Plane {
  const i = p.gs !== null && p.trk !== null || p.ground ? -1 : (f?.hex.indexOf(p.hex) ?? -1)
  if (i < 0 || p.t - p.age - (f!.t - f!.age[i]) > 300) return p
  return { ...p, gs: p.gs ?? (f!.spd[i] === null ? null : f!.spd[i]! / KT), trk: p.trk ?? f!.trk[i] }
}

/** The list with one aircraft brought up to date, or added if it was missing. */
function patch(f: Craft, c: Plane): Craft {
  const i = f.hex.indexOf(c.hex), n = i < 0 ? f.hex.length : i
  if (i >= 0 && newer(f, i, c)) return f
  const put = <T>(l: T[], v: T) => { const o = l.slice(); o[n] = v; return o }
  return {
    ...f, hex: put(f.hex, c.hex), call: put(f.call, c.call || f.call[n] || ''), from: put(f.from, f.from[n] ?? ''), lat: put(f.lat, c.lat!), lon: put(f.lon, c.lon!), alt: put(f.alt, c.ft === null ? null : c.ft * FT), spd: put(f.spd, c.gs === null ? null : c.gs * KT),
    trk: put(f.trk, c.trk ?? f.trk[n] ?? 0), vs: put(f.vs, ((c.vs ?? 0) * FT) / 60), age: put(f.age, f.t - c.t + c.age), sq: put(f.sq, ALARM[c.sq ?? ''] ? c.sq! : ''), org: put(f.org, c.org ?? f.org[n] ?? ''), dst: put(f.dst, c.dst ?? f.dst[n] ?? ''),
    type: put(f.type, c.type ?? f.type[n] ?? ''), reg: put(f.reg, c.reg ?? f.reg[n] ?? ''), mil: put(f.mil, !!c.mil), ports: { ...f.ports, ...Object.fromEntries((c.route ?? []).map((a) => [a.icao, a])) },
  }
}

/** Every aircraft that is known now, column by column. */
export const sky = createRoot(() => {
  createEffect(on([closeUp, live], ([at, isLive]) => {
    if (!at || !isLive) return void setDimmed('')
    const [lat, lon] = at.split(' ').map(Number)
    const over = every(10_000, async () => {
      try {
        const s = await get<Sky>(`/api/planes/${lat}/${lon}`)
        if (!over()) batch(() => (setAround({ sky: s, lat, lon }), setDimmed('')))
      } catch (e) {
        if (!over()) setDimmed((e as Error).message)
      }
    })
  }))
  // The picture from near grows old by itself once nobody asks for it any more.
  const stale = createMemo(() => { const a = around(); return !!a && now() - a.sky.t > 120 })
  const all = createMemo<Craft | undefined>(() => blend(world(), stale() ? null : around(), wall()))
  // Whoever is chosen is asked for more often than all the others.
  return createMemo<Craft | undefined>(() => { const f = all(), c = craft(); return f && c && c.lat !== null && c.lon !== null && !c.ground ? patch(f, c) : f })
})
export const isFresh = () => { const a = around(); return a && now() - a.sky.t < 60 ? a : null }

// ---------------------------------------------------------------- airports

/** Every airport that a known flight serves, busiest first. Asked for once, by whoever needs it first. */
export const hubs = createRoot(() => {
  const [all, setAll] = createSignal<Hubs>()
  let asked = false
  return () => {
    if (!asked) {
      asked = true
      get<Hubs>('/api/hubs').then(setAll, () => (asked = false))
    }
    return all()
  }
})
let rows: Map<string, number> | undefined
/** The row of an airport in that list, by its four letters. */
export function hubRow(icao: string): number | undefined {
  const h = hubs()
  if (h) rows ??= new Map(h.icao.map((x, i) => [x, i]))
  return rows?.get(icao)
}

// ------------------------------------------------------------ one aircraft

/**
 * The way flown, with what was heard here laid over what OpenSky has. Its
 * heights are cut to whole 1,000 feet, so one that has 400 left to go would be
 * on the ground already.
 */
export function laid(base: Path['line'], since: Path['line']): Path['line'] {
  let k = 0
  const only = base.filter(([t]) => {
    while (k < since.length && since[k][0] < t - 30) k++
    return !(since[k]?.[0] <= t + 30)
  })
  return [...only, ...since].sort((a, b) => a[0] - b[0])
}

createRoot(() => createEffect(on([plane, live], ([hex, isLive]) => {
  batch(() => (setCraft(null), setTrail([]), setLost('')))
  if (!hex) return void setTailing(false)
  if (!isLive) return
  let base: Path['line'] = []
  const since: Path['line'] = []
  const join = () => setTrail(laid(base, since))
  const over = every(6000, async () => {
    try {
      const p = filled(await get<Plane>(`/api/plane/${hex}`), world())
      if (over()) return
      batch(() => {
        setLost(p.heard || p.lat !== null && p.age < 90 ? '' : 'No receiver hears it right now.')
        const was = craft()
        if (!p.heard && (p.lat === null || was && p.t - p.age < was.t - was.age + 1)) return // or it is what the program knows from elsewhere
        setCraft(p)
        // On the ground it no longer tells its height, and is as high as its airport.
        const t = Math.round(p.t - p.age), m = p.ft !== null ? Math.round(p.ft * FT) : p.ground ? trail().at(-1)?.[3] : undefined
        if (p.lat !== null && p.lon !== null && m !== undefined && t > (since.at(-1)?.[0] ?? 0)) since.push([t, p.lat, p.lon, m, p.ground ? 1 : 0])
        join()
      })
    } catch (e) {
      if (!over()) setLost((e as Error).message)
    }
  })
  every(300_000, async () => {
    try {
      const p = await get<Path>(`/api/plane/${hex}/path`)
      if (!over()) (base = p.line ?? []), join()
    } catch { /* the path is an extra, and the plane itself says what is wrong */ }
  })
})))

/** The row of the chosen aircraft in the list, or -1. */
export const rowOf = (hex: string | null) => (hex ? (sky()?.hex.indexOf(hex) ?? -1) : -1)

/** Where a flight is, if anybody has heard it: asked for just now, or else in the pictures of a region or the world. */
export function inTheAir(x: FlightOf): { hex: string; at: [number, number] | null; ground: boolean; ft: N; kt: N; heard: number } | null {
  const p = x.plane, f = sky(), i = p ? -1 : (f?.call.indexOf(x.call) ?? -1)
  if (p) return { hex: p.hex, at: p.lat !== null && p.lon !== null ? [p.lat, p.lon] : null, ground: !!p.ground, ft: p.ft, kt: p.gs, heard: p.t - p.age }
  return i < 0 ? null : { hex: f!.hex[i], at: reckon(f!, i), ground: false, ft: f!.alt[i] === null ? null : Math.round(f!.alt[i]! / FT / 100) * 100, kt: f!.spd[i] === null ? null : f!.spd[i]! / KT, heard: f!.t - f!.age[i] }
}

/** Where the chosen aircraft is, where it comes from and where it goes, from whichever source knows. */
export function course(): { at: [number, number] | null; from: Airport | null; to: Airport | null } {
  const c = craft(), f = sky(), i = rowOf(plane())
  const old = c && i >= 0 && newer(f!, i, c)
  const port = (code?: string) => (code ? (c?.route?.find((a) => a.icao === code) ?? f?.ports[code] ?? null) : null)
  return {
    at: !old && c && c.lat !== null && c.lon !== null && (c.ground || now() - c.t + c.age < 30 || i < 0) ? [c.lat, c.lon] : i >= 0 ? reckon(f!, i) : null,
    from: port(c?.org ?? (i >= 0 ? f!.org[i] : '')), to: port(c?.dst ?? (i >= 0 ? f!.dst[i] : '')),
  }
}

/**
 * Minutes until a plane at this distance lands. The last part is flown slower,
 * an approach is never straight before the plane is low and near, and one that
 * has just left will still get faster: a jet cruises at about 230 metres a second.
 */
export function untilLanding(km: number, metresPerSecond: N, height: N = null): number | null {
  if (metresPerSecond === null || metresPerSecond < 40) return null
  const metres = height ?? 11000, slow = Math.min(km, 120), detour = km < 40 ? 3 * Math.min(1, metres / 2000) ** 2 : 3
  const cruise = km > 250 && metres < 8000 && metresPerSecond > 95 ? Math.max(metresPerSecond, 225) : metresPerSecond
  return ((km - slow) * 1000) / cruise / 60 + (slow * 1000) / Math.min(metresPerSecond, 125) / 60 + detour
}
/** Those minutes in words. Nobody knows them to the second. */
export const soon = (minutes: number) => (minutes < 1.5 ? '1 min' : span(minutes * 60))
/** Whether a plane of the list must have landed since it was heard, so that it does not fly on past its goal. */
export function landed(f: Fleet, i: number, t: number): boolean {
  const p = f.ports[f.dst[i]]
  if (!p || (f.alt[i] ?? 11000) > 4500 || f.vs[i] > 1) return false
  const left = untilLanding(distance(f.lat[i], f.lon[i], p.lat, p.lon), f.spd[i], f.alt[i])
  return left !== null && left < 25 && t - f.t + f.age[i] > left * 60
}

/** An airport as it is said: "Seoul, ICN". */
export const airport = (a: Airport | null | undefined) => (a ? `${a.city || a.name}${a.iata ? `, ${a.iata}` : ''}` : '–')
export const code = (a: Airport | undefined, icao = '') => a?.iata || a?.icao || icao
/** What stands on the ticket, worked out from the call sign: KAL286 is KE286. Letters at the end make it a call sign only. */
export function ticket(call: string, line?: { iata?: string } | null): string {
  const n = /^[A-Z]{3}0*(\d{1,4})$/.exec(call)
  return n && line?.iata ? `${line.iata}${n[1]}` : ''
}
export const ALARM: Record<string, string> = { '7500': 'Transponder set to 7500, the code for unlawful interference', '7600': 'Transponder set to 7600, the code for radio failure', '7700': 'Transponder set to 7700, the code for an emergency' }
export const knots = (ms: N) => num(ms === null ? null : ms / KT)
export const feetOf = (m: N) => num(m === null ? null : Math.round(m / FT / 100) * 100)
/** Height and speed, as far as the plane tells them. */
export const pace = (f: Fleet, i: number, arrow = '') => [f.alt[i] === null ? '' : `${feetOf(f.alt[i])} ft${arrow}`, f.spd[i] === null ? '' : `${knots(f.spd[i])} kt`].filter(Boolean)
