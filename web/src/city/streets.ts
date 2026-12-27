/**
 * City streets from OpenStreetMap, drawn as an aircraft map display: dark
 * land, darker water, roads as thin light lines. Tiles are turned into paths
 * once and then only stretched, so panning and zooming stay smooth.
 */
import { VectorTile, type VectorTileFeature } from '@mapbox/vector-tile'
import { PbfReader } from 'pbf'
import { pen, type Tones } from '../lib/theme'

export const TILE = 512
const DEEPEST = 14
const KEEP = 80

export interface View { x: number; y: number; zoom: number } // centre in world units 0 to 1
export const worldX = (lon: number) => (lon + 180) / 360
export const worldY = (lat: number) => {
  const s = Math.sin((lat * Math.PI) / 180)
  return 0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI)
}
export const lonOf = (x: number) => x * 360 - 180
export const latOf = (y: number) => (Math.atan(Math.sinh(Math.PI * (1 - 2 * y))) * 180) / Math.PI
/** Screen pixels per kilometre at a latitude. */
export const pxPerKm = (zoom: number, lat: number) => (TILE * 2 ** zoom) / (40075.017 * Math.cos((lat * Math.PI) / 180))

type Style = 'wood' | 'works' | 'field' | 'water' | 'building' | 'stream' | 'rail' | 'street' | 'secondary' | 'primary' | 'trunk' | 'motorway' | 'taxiway' | 'runway' | 'border'
interface Name { x: number; y: number; text: string; kind: 'city' | 'town' | 'area' | 'water' | 'airport' | 'peak'; rank: number }
interface Tile { key: string; z: number; x: number; y: number; state: 'loading' | 'ready' | 'empty'; paths: Partial<Record<Style, Path2D>>; names: Name[]; used: number }

const FILL: [Style, keyof Tones][] = [['wood', 'wood'], ['works', 'works'], ['field', 'field'], ['water', 'lake'], ['building', 'house']]
/** Colour, width in pixels at zoom 11, and the zoom from which it shows. */
const LINE: [Style, keyof Tones, number, number][] = [
  ['stream', 'lake', 1.1, 10], ['border', 'shade', 0.9, 0], ['street', 'street', 0.6, 11.4], ['secondary', 'road', 0.8, 9.6], ['rail', 'rail', 0.8, 9], ['primary', 'primary', 1, 8.4], ['trunk', 'trunk', 1.3, 0], ['motorway', 'motorway', 1.7, 0], ['taxiway', 'shade', 0.8, 11], ['runway', 'runway', 2.4, 0],
]
const ROADS: Record<string, Style> = { motorway: 'motorway', trunk: 'trunk', primary: 'primary', secondary: 'secondary', tertiary: 'secondary', minor: 'street', rail: 'rail', transit: 'rail' }

export class Streets {
  private readonly tiles = new Map<string, Tile>()
  private tick = 0
  private busy = 0
  failed = false
  constructor(private readonly changed: () => void) {}

  get waiting() {
    return this.busy
  }

  private async load(t: Tile) {
    this.busy++
    try {
      const r = await fetch(`/api/map/${t.z}/${t.x}/${t.y}`)
      if (!r.ok) throw new Error(String(r.status))
      parse(new VectorTile(new PbfReader(await r.arrayBuffer())), t)
      t.state = 'ready'
      this.failed = false
    } catch {
      t.state = 'empty'
      this.failed = true
      setTimeout(() => this.tiles.delete(t.key), 15000) // try again later
    } finally {
      this.busy--
      this.changed()
    }
  }

  /** Draws the map and returns the place names in view, best first. */
  draw(c: CanvasRenderingContext2D, v: View, w: number, h: number, ratio: number): (Name & { px: number; py: number })[] {
    this.tick++
    const z = Math.max(4, Math.min(DEEPEST, Math.floor(v.zoom + 0.4)))
    const n = 2 ** z
    const size = TILE * 2 ** (v.zoom - z)
    const left = v.x * n - w / 2 / size, top = v.y * n - h / 2 / size
    c.setTransform(ratio, 0, 0, ratio, 0, 0)
    c.fillStyle = pen.ground
    c.fillRect(0, 0, w, h)
    const now: Tile[] = [], under = new Map<string, Tile>()
    for (let y = Math.floor(top); y < top + h / size; y++) for (let x = Math.floor(left); x < left + w / size; x++) {
      if (y < 0 || y >= n) continue
      const t = this.want(z, ((x % n) + n) % n, y)
      if (t.state === 'ready') now.push(t)
      else for (let up = 1; up <= 5; up++) { // a coarser tile stands in while this one loads
        const p = this.tiles.get(`${z - up}/${t.x >> up}/${t.y >> up}`)
        if (p?.state !== 'ready') continue
        p.used = this.tick
        under.set(p.key, p)
        break
      }
    }
    const names: (Name & { px: number; py: number })[] = []
    const place = (t: Tile) => {
      const s = size * 2 ** (z - t.z)
      return { s, x: Math.round((t.x * 2 ** (z - t.z) - left) * size * ratio) / ratio, y: Math.round((t.y * 2 ** (z - t.z) - top) * size * ratio) / ratio }
    }
    const all = [...under.values(), ...now]
    for (const t of all) {
      const p = place(t)
      const k = (p.s / 4096) * ratio
      c.save()
      c.setTransform(ratio, 0, 0, ratio, 0, 0)
      c.beginPath()
      c.rect(p.x, p.y, p.s + 0.5, p.s + 0.5)
      c.clip()
      c.fillStyle = pen.ground
      c.fillRect(p.x, p.y, p.s + 0.5, p.s + 0.5)
      c.setTransform(k, 0, 0, k, p.x * ratio, p.y * ratio)
      for (const [style, ink] of FILL) if (t.paths[style]) (c.fillStyle = pen[ink]), c.fill(t.paths[style]!)
      c.lineJoin = 'round'
      for (const [style, ink, width, from] of LINE) {
        const path = t.paths[style]
        if (!path || v.zoom < from) continue
        c.strokeStyle = pen[ink]
        c.lineWidth = Math.max(0.45, width * 1.32 ** (v.zoom - 11)) * (4096 / p.s)
        c.setLineDash(style === 'border' ? [90, 60] : [])
        c.stroke(path)
      }
      c.restore()
      if (t.z === z) for (const a of t.names) names.push({ ...a, px: p.x + a.x * p.s, py: p.y + a.y * p.s })
    }
    c.setTransform(ratio, 0, 0, ratio, 0, 0)
    this.trim()
    return names.sort((a, b) => a.rank - b.rank)
  }

  private want(z: number, x: number, y: number): Tile {
    const key = `${z}/${x}/${y}`
    let t = this.tiles.get(key)
    if (!t) {
      this.tiles.set(key, (t = { key, z, x, y, state: 'loading', paths: {}, names: [], used: this.tick }))
      void this.load(t)
    }
    t.used = this.tick
    return t
  }
  private trim() {
    if (this.tiles.size <= KEEP) return
    for (const t of [...this.tiles.values()].filter((x) => x.state === 'ready').sort((a, b) => a.used - b.used).slice(0, this.tiles.size - KEEP)) if (t.used !== this.tick) this.tiles.delete(t.key)
  }
}

function parse(v: VectorTile, t: Tile) {
  const add = (style: Style, f: VectorTileFeature, close: boolean) => {
    const path = (t.paths[style] ??= new Path2D())
    for (const ring of f.loadGeometry()) {
      ring.forEach((p, i) => (i ? path.lineTo(p.x, p.y) : path.moveTo(p.x, p.y)))
      if (close) path.closePath()
    }
  }
  const each = (layer: string, use: (f: VectorTileFeature, p: Record<string, any>, area: boolean) => void) => {
    const l = v.layers[layer]
    for (let i = 0; i < (l?.length ?? 0); i++) {
      const f = l.feature(i)
      use(f, f.properties, f.type === 3)
    }
  }
  each('landcover', (f, p, area) => area && ['wood', 'grass', 'wetland'].includes(p.class) && add('wood', f, true))
  each('park', (f, _, area) => area && add('wood', f, true))
  each('landuse', (f, p, area) => area && ['industrial', 'commercial', 'retail', 'railway', 'military'].includes(p.class) && add('works', f, true))
  each('aeroway', (f, p, area) => {
    if (area) add('field', f, true)
    else if (p.class === 'runway') add('runway', f, false)
    else if (p.class === 'taxiway') add('taxiway', f, false)
  })
  each('water', (f, p, area) => area && p.class !== 'swimming_pool' && p.brunnel !== 'tunnel' && add('water', f, true))
  each('waterway', (f, p, area) => !area && ['river', 'canal'].includes(p.class) && add('stream', f, false))
  each('building', (f, _, area) => area && add('building', f, true))
  each('boundary', (f, p, area) => !area && p.admin_level <= 4 && !p.maritime && add('border', f, false))
  each('transportation', (f, p, area) => {
    const s = ROADS[p.class]
    if (s && !area && p.brunnel !== 'tunnel') add(s, f, false)
  })
  const name = (layer: string, kind: (p: Record<string, any>) => [Name['kind'], number] | null, text?: (p: Record<string, any>) => string | undefined) =>
    each(layer, (f, p) => {
      const k = kind(p)
      const s = (text?.(p) ?? p['name:en'] ?? p.name_en ?? p['name:latin'] ?? p.name) as string | undefined
      const g = k && s && f.loadGeometry()[0]?.[0]
      if (g && g.x >= 0 && g.x < 4096 && g.y >= 0 && g.y < 4096) t.names.push({ x: g.x / 4096, y: g.y / 4096, text: s!, kind: k![0], rank: k![1] })
    })
  name('aerodrome_label', (p) => (p.iata ? ['airport', 0] : null), (p) => p.iata)
  name('place', (p) => (p.class === 'city' ? ['city', 1 + (p.rank ?? 9)] : p.class === 'town' ? ['town', 20 + (p.rank ?? 9)] : ['suburb', 'village', 'quarter', 'neighbourhood', 'island'].includes(p.class) ? ['area', 40 + (p.rank ?? 9)] : null))
  name('water_name', (p) => (['ocean', 'sea', 'bay', 'strait', 'lake'].includes(p.class) ? ['water', 30] : null))
  name('mountain_peak', (p) => (p.rank === 1 ? ['peak', 60] : null), (p) => `${p['name:en'] ?? p['name:latin'] ?? p.name}${p.ele ? ` ${p.ele} m` : ''}`)
}
