import * as T from 'three'
import { RAD, vec } from '../lib/sphere'
import { WIND_FRAG, WIND_VERT } from './shaders'

/** The global forecast grid: one value per degree, north pole first, Greenwich first. */
export class Grid {
  readonly time: number
  readonly rows: number
  readonly cols: number
  private readonly raw: Int16Array
  constructor(b: ArrayBuffer) {
    const v = new DataView(b)
    this.time = v.getUint32(0, true)
    this.rows = v.getUint16(4, true)
    this.cols = v.getUint16(6, true)
    this.raw = new Int16Array(b, 8)
  }
  private at(layer: number, lat: number, lon: number): number {
    const n = this.rows * this.cols
    const y = Math.max(0, Math.min(this.rows - 1.001, 90 - lat))
    const x = ((lon % 360) + 360) % 360
    const y0 = Math.floor(y), x0 = Math.floor(x) % this.cols, x1 = (x0 + 1) % this.cols
    const fy = y - y0, fx = x - Math.floor(x)
    const o = layer * n + y0 * this.cols
    const a = this.raw[o + x0] * (1 - fx) + this.raw[o + x1] * fx
    const b = this.raw[o + this.cols + x0] * (1 - fx) + this.raw[o + this.cols + x1] * fx
    return a * (1 - fy) + b * fy
  }
  /** Metres per second toward the east and the north. */
  wind(lat: number, lon: number): [number, number] {
    return [this.at(0, lat, lon) / 100, this.at(1, lat, lon) / 100]
  }
  temp = (lat: number, lon: number) => this.at(2, lat, lon) / 100
  pressure = (lat: number, lon: number) => 1000 + this.at(3, lat, lon) / 10
  rain = (lat: number, lon: number) => this.at(4, lat, lon) / 100
}

const COUNT = 2400
const STEPS = 20

/**
 * Drifting wind trails. Every step writes one new row into a ring-buffer
 * texture, so a frame uploads a few kilobytes however long the trails are.
 */
export class Wind {
  readonly mesh: T.LineSegments
  private readonly data = new Float32Array(COUNT * STEPS * 4)
  private readonly tex: T.DataTexture
  private readonly lat = new Float32Array(COUNT)
  private readonly lon = new Float32Array(COUNT)
  private readonly life = new Int16Array(COUNT)
  private readonly uniforms: Record<string, T.IUniform>
  private head = 0
  grid: Grid | null = null

  constructor(shared: Record<string, T.IUniform>) {
    this.tex = new T.DataTexture(this.data, COUNT, STEPS, T.RGBAFormat, T.FloatType)
    this.tex.needsUpdate = true
    this.uniforms = { ...shared, uTrail: { value: this.tex }, uHead: { value: 0 }, uSteps: { value: STEPS }, uCount: { value: COUNT }, uWindDim: { value: 0.5 } }
    const ids = new Float32Array(COUNT * (STEPS - 1) * 4)
    let o = 0
    for (let i = 0; i < COUNT; i++) for (let k = 0; k < STEPS - 1; k++) (ids[o++] = i), (ids[o++] = k), (ids[o++] = i), (ids[o++] = k + 1)
    const g = new T.BufferGeometry()
    g.setAttribute('aId', new T.BufferAttribute(ids, 2))
    g.setAttribute('position', new T.BufferAttribute(new Float32Array((ids.length / 2) * 3), 3))
    this.mesh = new T.LineSegments(g, new T.ShaderMaterial({ uniforms: this.uniforms, vertexShader: WIND_VERT, fragmentShader: WIND_FRAG, transparent: true, depthTest: false, depthWrite: false }))
    this.mesh.frustumCulled = false
    for (let i = 0; i < COUNT; i++) this.life[i] = -Math.floor(Math.random() * 60)
  }

  /** Move every particle one step. reach is the visible radius in degrees. */
  step(lat0: number, lon0: number, reach: number, alt: number) {
    const g = this.grid
    if (!g) return
    this.head = (this.head + 1) % STEPS
    const row = this.head * COUNT * 4
    const pace = 0.0135 * Math.min(1.3, Math.max(0.05, alt * 0.55)) // degrees per step for 1 m/s
    for (let i = 0; i < COUNT; i++) {
      let a = 0
      if (--this.life[i] <= 0) {
        // Reborn somewhere in view. A dying and a newborn point are both
        // transparent, so no line ever joins the old place to the new one.
        if (this.life[i] < 0 || this.life[i] === 0) {
          const d = Math.acos(1 - Math.random() * (1 - Math.cos(reach * RAD))) / RAD
          const t = Math.random() * 360
          const la = Math.asin(Math.sin(lat0 * RAD) * Math.cos(d * RAD) + Math.cos(lat0 * RAD) * Math.sin(d * RAD) * Math.cos(t * RAD)) / RAD
          this.lon[i] = lon0 + Math.atan2(Math.sin(t * RAD) * Math.sin(d * RAD) * Math.cos(lat0 * RAD), Math.cos(d * RAD) - Math.sin(lat0 * RAD) * Math.sin(la * RAD)) / RAD
          this.lat[i] = la
          this.life[i] = 34 + Math.floor(Math.random() * 60)
        }
      } else {
        const [u, v] = g.wind(this.lat[i], this.lon[i])
        this.lat[i] += v * pace
        this.lon[i] += (u * pace) / Math.max(0.15, Math.cos(this.lat[i] * RAD))
        if (Math.abs(this.lat[i]) > 88) this.life[i] = 1
        a = this.life[i] <= 1 ? 0 : Math.min(1, 0.16 + Math.hypot(u, v) / 17)
      }
      const p = vec(this.lat[i], this.lon[i])
      const o = row + i * 4
      this.data[o] = p[0]
      this.data[o + 1] = p[1]
      this.data[o + 2] = p[2]
      this.data[o + 3] = a
    }
    this.tex.addUpdateRange(row, COUNT * 4)
    this.tex.needsUpdate = true
    this.uniforms.uHead.value = this.head
    this.uniforms.uWindDim.value = 0.30 + 0.13 * Math.min(1, 1.2 / Math.max(alt, 0.2))
  }
  /** Forget all trails, for a jump to another place. */
  clear() {
    this.data.fill(0)
    this.tex.clearUpdateRanges()
    this.tex.needsUpdate = true
    for (let i = 0; i < COUNT; i++) this.life[i] = -Math.floor(Math.random() * 30)
  }
}

/** Lines of equal pressure by marching squares, plus the highs and lows. */
export function isobars(g: Grid, gap = 4): { lines: Float32Array; peaks: { lat: number; lon: number; p: number; high: boolean }[] } {
  const R = 91, C = 180 // every second degree is plenty and far smoother
  const at = (r: number, c: number) => {
    let s = 0, w = 0
    for (let y = -2; y <= 2; y++) for (let x = -2; x <= 2; x++) {
      const k = 1 / (1 + x * x + y * y)
      s += g.pressure(Math.max(-90, Math.min(90, 90 - r * 2 + y * 2)), c * 2 + x * 2) * k
      w += k
    }
    return s / w
  }
  const f = new Float32Array(R * C)
  for (let r = 0; r < R; r++) for (let c = 0; c < C; c++) f[r * C + c] = at(r, c)
  const out: number[] = []
  for (let r = 4; r < R - 5; r++) for (let c = 0; c < C; c++) {
    const n = (c + 1) % C
    const v = [f[r * C + c], f[r * C + n], f[(r + 1) * C + n], f[(r + 1) * C + c]]
    const lo = Math.ceil(Math.min(...v) / gap) * gap
    for (let level = lo; level <= Math.max(...v); level += gap) {
      const hits: [number, number][] = []
      for (let k = 0; k < 4; k++) {
        const a = v[k], b = v[(k + 1) % 4]
        if (a < level === b < level) continue
        const t = (level - a) / (b - a)
        const [x0, y0] = [[0, 0], [1, 0], [1, 1], [0, 1]][k]
        const [x1, y1] = [[1, 0], [1, 1], [0, 1], [0, 0]][k]
        hits.push([(c + x0 + (x1 - x0) * t) * 2, 90 - (r + y0 + (y1 - y0) * t) * 2])
      }
      for (let k = 0; k + 1 < hits.length; k += 2) out.push(...hits[k], ...hits[k + 1])
    }
  }
  const peaks: { lat: number; lon: number; p: number; high: boolean }[] = []
  for (let r = 6; r < R - 6; r++) for (let c = 0; c < C; c++) {
    const p = f[r * C + c]
    let high = p > 1016, low = p < 1008
    for (let y = -5; y <= 5 && (high || low); y++) for (let x = -5; x <= 5; x++) {
      if (!x && !y) continue
      const q = f[(r + y) * C + ((c + x + C) % C)]
      if (q >= p) high = false
      if (q <= p) low = false
    }
    if (high || low) peaks.push({ lat: 90 - r * 2, lon: ((c * 2 + 180) % 360) - 180, p, high })
  }
  return { lines: new Float32Array(out), peaks }
}
