import * as T from 'three'
import { eciToEcf, gstime, json2satrec, propagate, type SatRec } from 'satellite.js'
import { EARTH_KM, latlon, type V3 } from '../lib/sphere'

export interface Orbit { name: string; id: string; group: string; rec: SatRec }

/** Satellites from published orbital elements, propagated on this computer. */
export class Sats {
  list: Orbit[] = []
  readonly points: T.Points
  private at = 0
  private pos = new Float32Array(0)

  constructor(private readonly mat: T.ShaderMaterial) {
    this.points = new T.Points(new T.BufferGeometry(), mat)
  }

  set(rows: Record<string, any>[]) {
    this.list = rows.map((r) => ({ name: r.OBJECT_NAME, id: r.OBJECT_ID, group: r.group, rec: json2satrec(r as any) }))
    const n = this.list.length
    this.pos = new Float32Array(n * 3)
    const g = new T.BufferGeometry()
    g.setAttribute('position', new T.BufferAttribute(this.pos, 3))
    g.setAttribute('aVel', new T.BufferAttribute(new Float32Array(n * 3), 3))
    g.setAttribute('aGroup', new T.BufferAttribute(new Float32Array(this.list.map((s) => (crewed(s.name) ? 2 : 1))), 1))
    this.points.geometry.dispose()
    this.points.geometry = g
    this.points.frustumCulled = false
    this.at = 0
  }

  where(i: number, t: number): V3 | null {
    const d = new Date(t * 1000)
    const r = propagate(this.list[i].rec, d)
    if (!r || !r.position || typeof r.position === 'boolean') return null
    const e = eciToEcf(r.position, gstime(d))
    return [e.y / EARTH_KM, e.z / EARTH_KM, e.x / EARTH_KM]
  }
  /** Seconds for one orbit. */
  lap = (i: number) => (2 * Math.PI * 60) / this.list[i].rec.no
  /** Latitude, longitude and height in km. */
  below(i: number, t: number): [number, number, number] | null {
    const p = this.where(i, t)
    return p && [...latlon(p), (Math.hypot(...p) - 1) * EARTH_KM]
  }

  update(t: number) {
    if (Math.abs(t - this.at) > 2) {
      this.at = t
      const g = this.points.geometry
      const vel = g.getAttribute('aVel') as T.BufferAttribute | undefined
      if (!vel) return
      for (let i = 0; i < this.list.length; i++) {
        const a = this.where(i, t), b = this.where(i, t + 1)
        if (!a || !b) continue
        this.pos.set(a, i * 3)
        vel.setXYZ(i, b[0] - a[0], b[1] - a[1], b[2] - a[2])
      }
      g.getAttribute('position').needsUpdate = true
      vel.needsUpdate = true
    }
    this.mat.uniforms.uSince.value = t - this.at
  }
  each(f: (p: V3, i: number) => void) {
    for (let i = 0; i < this.list.length; i++) f([this.pos[i * 3], this.pos[i * 3 + 1], this.pos[i * 3 + 2]], i)
  }
}

export const crewed = (name: string) => /^ISS \(ZARYA\)|^CSS \(TIANHE/.test(name)
