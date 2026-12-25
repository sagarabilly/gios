import * as T from 'three'
import { dot, vec, type V3 } from '../lib/sphere'
import { TILE_FRAG, TILE_VERT } from './shaders'

const FIRST = 3 // the coarsest level whose tiles divide evenly: 10 × 5 of 36°
const KEEP = 90 // textures held in memory
const AT_ONCE = 6

interface Tile {
  key: string; z: number; row: number; col: number
  mesh?: T.Mesh; tex?: T.Texture; state: 'queued' | 'loading' | 'ready' | 'empty'
  used: number; near: number; since: number; stop?: AbortController
  again?: number // when to ask once more, if it could not be fetched
}

/** NASA imagery as a quadtree of tiles, refined where the camera is looking. */
export class Tiles {
  readonly group = new T.Group()
  private readonly tiles = new Map<string, Tile>()
  private readonly shape: T.BufferGeometry
  private source = ''
  private busy = 0
  private tick = 0
  max = 8
  onChange = () => {}

  constructor(private readonly shared: Record<string, T.IUniform>) {
    this.shape = new T.PlaneGeometry(1, 1, 18, 18)
    const uv = this.shape.getAttribute('uv') as T.BufferAttribute
    for (let i = 0; i < uv.count; i++) uv.setY(i, 1 - uv.getY(i)) // 0 at the north edge
    // One that is never seen keeps the shader ready. It would be compiled anew
    // at every change to satellite view, and the page would stop for that long.
    const spare = this.sheet(null, 0, 0, 1)
    spare.visible = false
    this.group.add(spare)
  }

  private sheet(map: T.Texture | null, west: number, north: number, size: number) {
    const mesh = new T.Mesh(
      this.shape,
      new T.ShaderMaterial({
        uniforms: { ...this.shared, uMap: { value: map }, uTile: { value: new T.Vector4(west, north, size, size) }, uFade: { value: 0 } },
        vertexShader: TILE_VERT, fragmentShader: TILE_FRAG, transparent: true, depthTest: false, depthWrite: false, side: T.DoubleSide,
      }),
    )
    mesh.frustumCulled = false
    return mesh
  }

  /** Choose the layer and day, or an empty string for none. */
  use(source: string, max: number) {
    if (source === this.source) return
    this.source = source
    this.max = max
    for (const t of this.tiles.values()) this.drop(t)
    this.tiles.clear()
    this.onChange()
  }
  /** Whether what is in view is really this imagery: some of it is here, it is on its way, or it could not be had. */
  get pictures(): 'here' | 'coming' | 'missing' {
    let coming = !this.tiles.size
    for (const t of this.tiles.values()) {
      if (t.used !== this.tick) continue
      if (t.state === 'ready') return 'here'
      if (t.state !== 'empty') coming = true
    }
    return coming ? 'coming' : 'missing'
  }

  private drop(t: Tile) {
    t.stop?.abort()
    if (t.mesh) {
      this.group.remove(t.mesh)
      ;(t.mesh.material as T.Material).dispose()
    }
    t.tex?.dispose()
    ;(t.tex?.image as ImageBitmap | undefined)?.close?.()
  }

  update(eye: V3, view: T.Matrix4, perDegree: number, ms: number): boolean {
    this.group.visible = !!this.source
    if (!this.source) return false
    this.tick++
    const dist = Math.hypot(...eye)
    let want = FIRST
    while (want < this.max && 512 / (288 / 2 ** want) < perDegree * 0.72) want++
    const v = new T.Vector4()
    const seen = (z: number, row: number, col: number): number => {
      const size = 288 / 2 ** z
      let best = -1, inX0 = false, inX1 = false, inY0 = false, inY1 = false
      for (let y = 0; y <= 2; y++) for (let x = 0; x <= 2; x++) {
        const p = vec(90 - (row + y / 2) * size, -180 + (col + x / 2) * size)
        const f = dot(p, eye) / dist - 1 / dist
        if (f < -0.12) continue
        best = Math.max(best, f)
        v.set(p[0], p[1], p[2], 1).applyMatrix4(view)
        if (v.w <= 0) continue
        if (v.x > -v.w * 1.05) inX0 = true
        if (v.x < v.w * 1.05) inX1 = true
        if (v.y > -v.w * 1.05) inY0 = true
        if (v.y < v.w * 1.05) inY1 = true
      }
      return inX0 && inX1 && inY0 && inY1 ? best : -1
    }
    const visit = (z: number, row: number, col: number) => {
      const near = seen(z, row, col)
      if (near < 0) return
      const t = this.touch(z, row, col, near + (want - z))
      if (z < want && t.state !== 'empty') for (let i = 0; i < 4; i++) visit(z + 1, row * 2 + (i >> 1), col * 2 + (i & 1))
    }
    for (let row = 0; row < 5; row++) for (let col = 0; col < 10; col++) visit(FIRST, row, col)

    let fading = false
    for (const t of this.tiles.values()) {
      if (!t.mesh) continue
      t.mesh.visible = t.used === this.tick
      const u = (t.mesh.material as T.ShaderMaterial).uniforms.uFade
      u.value = Math.min(1, (ms - t.since) / 260)
      if (u.value < 1) fading = true
    }
    this.trim()
    this.pump(ms)
    return fading
  }

  private touch(z: number, row: number, col: number, near: number): Tile {
    const key = `${z}/${row}/${col}`
    let t = this.tiles.get(key)
    if (!t) this.tiles.set(key, (t = { key, z, row, col, state: 'queued', used: 0, near, since: 0 }))
    t.used = this.tick
    t.near = near
    if (t.again && t.again < performance.now()) (t.state = 'queued'), (t.again = undefined)
    return t
  }

  private trim() {
    for (const [k, t] of this.tiles) if (t.state === 'queued' && t.used < this.tick) this.tiles.delete(k)
    const held = [...this.tiles.values()].filter((t) => t.state === 'ready')
    if (held.length <= KEEP) return
    held.sort((a, b) => a.used - b.used)
    for (const t of held.slice(0, held.length - KEEP)) {
      if (t.used === this.tick) break
      this.drop(t)
      this.tiles.delete(t.key)
    }
  }

  private pump(ms: number) {
    if (this.busy >= AT_ONCE) return
    const next = [...this.tiles.values()].filter((t) => t.state === 'queued').sort((a, b) => b.near - a.near)
    for (const t of next.slice(0, AT_ONCE - this.busy)) void this.load(t, ms)
  }

  private async load(t: Tile, _ms: number) {
    const source = this.source
    t.state = 'loading'
    t.stop = new AbortController()
    this.busy++
    let none = false // NASA has no such picture, so asking again is useless
    try {
      const r = await fetch(`/api/tile/${source}/${t.key}`, { signal: t.stop.signal })
      none = r.status === 404
      if (!r.ok) throw new Error(String(r.status))
      const img = await createImageBitmap(await r.blob())
      if (source !== this.source) return img.close()
      const tex = new T.Texture(img as unknown as HTMLImageElement)
      tex.flipY = false
      tex.generateMipmaps = true
      tex.minFilter = T.LinearMipmapLinearFilter
      tex.anisotropy = 4
      tex.needsUpdate = true
      const size = 288 / 2 ** t.z
      const mesh = this.sheet(tex, -180 + t.col * size, 90 - t.row * size, size)
      mesh.renderOrder = t.z / 10 // finer tiles over coarser ones, all below the symbols
      t.tex = tex
      t.mesh = mesh
      t.since = performance.now()
      t.state = 'ready'
      this.group.add(mesh)
    } catch {
      t.state = 'empty'
      if (!none) t.again = performance.now() + 60000
    } finally {
      this.busy--
      this.onChange()
    }
  }
}
