import * as T from 'three'
import { countryAt, HIGH, loadCountries, WIDE } from '../lib/countries'
import type { Plants, Site, Airports, Buoys, City, Ev, Exchange, Gauge, Kind, Launch, Metar, Peak, PortList, PowerGrid, Relation, Ships, Sigmet, Strait, WxShips } from '../lib/types'
import { tradeOf } from '../lib/nations'
import { CATEGORY, grave } from '../lib/flying'
import { trading } from '../lib/market'
import { classOf, empty, lies } from '../lib/sea'
import type { Craft } from '../lib/sky'
import { distance, dot, EARTH_KM, greatCircle, latlon, RAD, subsolar, travel, vec, within, wrap, type V3 } from '../lib/sphere'
import { GLYPHS, KIND_ORDER } from '../lib/glyph'
import { lasts, levelAt } from '../lib/spell'
import { calm, mix, palette, pen, penOf, rgb, THEMES } from '../lib/theme'
import { Hud } from './hud'
import { Sats } from './sats'
import { Tiles } from './tiles'
import { Grid, isobars, Wind } from './wind'
import * as S from './shaders'

export type Target =
  | { type: 'event'; ev: Ev }
  | { type: 'plane'; hex: string }
  | { type: 'ship'; id: number }
  | { type: 'wxship'; i: number }
  | { type: 'harbour'; i: number }
  | { type: 'strait'; strait: Strait }
  | { type: 'exchange'; exchange: Exchange } | { type: 'works'; i: number } | { type: 'site'; site: Site }
  | { type: 'grid'; grid: PowerGrid }
  | { type: 'sat'; i: number }
  | { type: 'city'; city: City }
  | { type: 'country'; id: number }
  | { type: 'port'; i: number }
  | { type: 'buoy'; i: number }
  | { type: 'gauge'; gauge: Gauge }
  | { type: 'peak'; peak: Peak }
  | { type: 'pad'; launch: Launch }
  | { type: 'sigmet'; sigmet: Sigmet }

export interface Show {
  base: 'tactical' | 'satellite' | 'relief'
  field: 'none' | 'temp' | 'rain' | 'wind' | 'press'
  clouds: boolean; night: boolean; borders: boolean; wind: boolean; isobars: boolean; aurora: boolean
  fires: boolean; flights: boolean; sats: boolean; links: boolean; labels: boolean; graticule: boolean
  plates: boolean; volcanoes: boolean; airports: boolean; sigmets: boolean; sea: boolean; marks: boolean; overlay: string; shade: string
  ships: boolean; wxships: boolean; harbours: boolean; exchanges: boolean; grids: boolean; works: boolean; heritage: boolean
}
/** Places that are always there, such as airports. Each can be pointed at. */
interface Spots { at: T.Points; units: V3[]; target: (i: number) => Target }
type SpotSet = 'peaks' | 'gauges' | 'buoys' | 'ports' | 'pads' | 'wxships' | 'harbours' | 'straits' | 'exchanges' | 'works' | 'sites'
interface Spot { lat: number; lon: number; ink: string; a: number; form: 0 | 1 | 2 | 3; size: number }
interface Flight { from: [number, number, number]; to: [number, number, number]; start: number; time: number; hop: number }
interface Stroke { pts: V3[]; color: [number, number, number]; a: number; width: number; dash?: number }
/** The way of the chosen aircraft: what it has flown, and between which places. */
/** The way of an aircraft: the stretches on which it was heard, where it is, and the airports at both ends. */
export interface Route { heard: [lat: number, lon: number][][]; at: [number, number] | null; from: { lat: number; lon: number; name: string } | null; to: { lat: number; lon: number; name: string } | null }

const FOV = 30
const TAN = Math.tan((FOV / 2) * RAD)
const NEAREST = 0.018
const SHADE = 0.58 // how strongly countries are shaded; the legend mixes its colours alike
const FARTHEST = 7
const clamp = (v: number, a: number, b: number) => Math.max(a, Math.min(b, v))

export class Globe {
  readonly view = { lat: 8, lon: 112, alt: 3.4 }
  readonly shared: Record<string, T.IUniform>
  events: Ev[] = []
  cities: City[] = []
  fleet: Craft | null = null
  readonly sats: Sats
  peaks: { lat: number; lon: number; p: number; high: boolean }[] = []
  chosen: string | null = null
  /** Both ends of the chosen link. */
  ends: string[] = []
  hovered: Target | null = null
  pickedPlane: string | null = null
  pickedShip: number | null = null
  hulls: Ships | null = null
  wxships: WxShips | null = null
  harbours: PortList | null = null
  straits: Strait[] = []
  exchanges: Exchange[] = []
  power: PowerGrid[] = []
  route: Route | null = null
  /** What the open page shows in detail. */
  ringed: { lat: number; lon: number; r: number } | null = null
  /** Where the chosen ship is bound for. */
  goal: { lat: number; lon: number; name: string } | null = null
  /** What the view stays with, if anything. */
  tail: (() => [number, number] | null) | null = null
  show: Show
  time = Date.now() / 1000
  live = true
  width = 1
  height = 1
  fps = 0

  onPick: (t: Target | null) => void = () => {}
  onHover: (t: Target | null, x: number, y: number) => void = () => {}
  onView: () => void = () => {}
  /** The globe was turned by hand. */
  onDrag: () => void = () => {}
  /** The globe can be drawn from now on. */
  onReady: () => void = () => {}

  private readonly gl: T.WebGLRenderer
  private readonly scene = new T.Scene()
  private readonly cam = new T.PerspectiveCamera(FOV, 1, 0.01, 20)
  private readonly matrix = new T.Matrix4()
  private readonly hud: Hud
  private readonly tiles: Tiles
  private readonly over: Tiles
  private readonly wind: Wind
  private readonly epoch = Math.floor(Date.now() / 3.6e6) // hours
  private readonly earth: T.ShaderMaterial
  private readonly marks: T.Mesh
  private readonly rings: T.Mesh
  private readonly planes: T.Mesh
  private readonly fleetAtSea: T.Mesh
  private readonly embers: T.Points
  private readonly lines: Record<'coast' | 'border' | 'province' | 'isobar' | 'ridge' | 'trench', T.LineSegments>
  private readonly ribbons: Record<'links' | 'tracks' | 'focus' | 'outline' | 'sigmets' | 'orbit' | 'route', T.Mesh>
  private readonly spots: Record<SpotSet, Spots>
  metar: Metar | null = null
  ports: Airports = {}
  buoys: Buoys | null = null
  launches: Launch[] = []
  sigmets: Sigmet[] = []
  private units: V3[] = []
  private filter = { hours: 24, minLevel: 0, kinds: 0xffff }
  private inScope: (e: Ev) => boolean = () => true
  private flight: Flight | null = null
  private spin: [number, number] = [0, 0]
  private drag: { x: number; y: number; px: number; py: number; t: number; moved: boolean } | null = null
  private raf = 0
  private last = 0
  private windAt = 0
  private ratio: number
  private slow = 0
  private dirty = true
  private ready = false
  private awake = 0
  private readonly off = new AbortController()
  private readonly blank = new T.DataTexture(new Uint8Array(4), 1, 1)

  constructor(private readonly canvas: HTMLCanvasElement, private readonly glass: HTMLCanvasElement, show: Show) {
    this.show = { ...show }
    this.ratio = Math.min(devicePixelRatio || 1, 1.5)
    this.gl = new T.WebGLRenderer({ canvas, antialias: true, alpha: false, powerPreference: 'high-performance' })
    this.gl.outputColorSpace = T.LinearSRGBColorSpace // the shaders work in display values throughout
    this.gl.autoClear = false
    const blank = this.blank
    blank.needsUpdate = true
    const u = (value: unknown): T.IUniform => ({ value })
    this.shared = {
      uEye: u(new T.Vector3(0, 0, 4)), uSun: u(new T.Vector3(1, 0, 0)), uRes: u(new T.Vector2(1, 1)), uRatio: u(this.ratio), uAnim: u(0), uAlt: u(3),
      uNight: u(blank), uCloud: u(blank), uField: u(blank), uAurora: u(blank), uIds: u(blank), uShade: u(blank), uShadeOn: u(0),
      uNightOn: u(0), uCloudOn: u(0), uFieldOn: u(0), uAuroraOn: u(0), uGridOn: u(1), uGrid: u(15), uPick: u(0), uHover: u(0), uPicked: u(0),
      uLevels: u([0, 1, 2, 3].map(() => new T.Vector3())),
      uPaper: u(0), uShine: u(new T.Vector2()), uDusk: u(0), uStars: u(0), uSweep: u(0),
      ...Object.fromEntries(['uSky', 'uSea0', 'uSea1', 'uLand0', 'uLand1', 'uLamp', 'uCloudInk', 'uGridInk', 'uAir', 'uGlow', 'uVoid', 'uAuroraInk', 'uHalo', 'uPlane', 'uCyan', 'uInk', 'uSat', 'uWindInk'].map((k) => [k, u(new T.Vector3())])),
    }
    const glass3 = (vertexShader: string, fragmentShader: string, uniforms: Record<string, T.IUniform> = {}, extra: Partial<T.ShaderMaterialParameters> = {}) =>
      new T.ShaderMaterial({ uniforms: { ...this.shared, ...uniforms }, vertexShader, fragmentShader, transparent: true, depthTest: false, depthWrite: false, side: T.DoubleSide, ...extra })
    const add = <O extends T.Object3D>(o: O, order: number) => {
      o.renderOrder = order
      o.frustumCulled = false
      this.scene.add(o)
      return o
    }

    this.earth = glass3(S.QUAD_VERT, S.EARTH_FRAG, { uDay: u(blank), uTone: u(1), uRight: u(new T.Vector3()), uUp: u(new T.Vector3()), uFwd: u(new T.Vector3()) }, { transparent: false })
    add(new T.Mesh(new T.PlaneGeometry(2, 2), this.earth), 0)
    this.tiles = new Tiles(this.shared)
    this.tiles.onChange = () => this.poke()
    this.scene.add(this.tiles.group)
    this.over = new Tiles(this.shared, true, 60)
    this.over.onChange = () => this.poke()
    this.scene.add(this.over.group)

    const line = (a: number, order: number) => add(new T.LineSegments(new T.BufferGeometry(), glass3(S.LINE_VERT, S.LINE_FRAG, { uColor: u(new T.Vector3()), uAlpha: u(a), uFull: u(180) })), order)
    this.lines = { province: line(0.18, 2), border: line(0.46, 2.1), coast: line(0.62, 2.2), isobar: line(0.34, 2.4), ridge: line(0.6, 2.3), trench: line(0.95, 2.31) }

    this.embers = add(new T.Points(new T.BufferGeometry(), glass3(S.EMBER_VERT, S.EMBER_FRAG, { uZoom: u(1) }, { blending: T.CustomBlending, blendSrc: T.OneFactor, blendDst: T.OneMinusSrcAlphaFactor })), 3)
    this.wind = new Wind(this.shared)
    add(this.wind.mesh, 3.5)

    const quad = new T.PlaneGeometry(1, 1)
    const swarm = (mat: T.ShaderMaterial, order: number) => {
      const g = new T.InstancedBufferGeometry()
      g.index = quad.index
      g.setAttribute('position', quad.getAttribute('position'))
      g.instanceCount = 0
      return add(new T.Mesh(g, mat), order)
    }
    const ribbon = (order: number) => add(new T.Mesh(new T.BufferGeometry(), glass3(S.RIBBON_VERT, S.RIBBON_FRAG)), order)
    this.ribbons = { outline: ribbon(4), sigmets: ribbon(4.5), tracks: ribbon(5), route: ribbon(5.42), orbit: ribbon(5.9), links: ribbon(6.5), focus: ribbon(8) }
    const spots = (order: number, target: Spots['target']): Spots => ({ at: add(new T.Points(new T.BufferGeometry(), glass3(S.SPOT_VERT, S.SPOT_FRAG, { uZoom: u(1), uAlpha: u(1) })), order), units: [], target })
    this.spots = {
      peaks: spots(5.1, (i) => ({ type: 'peak', peak: this.peakList[i] })), gauges: spots(5.2, (i) => ({ type: 'gauge', gauge: this.gaugeList[i] })), buoys: spots(5.3, (i) => ({ type: 'buoy', i: this.buoyRows[i] })),
      ports: spots(5.4, (i) => ({ type: 'port', i: this.portRows[i] })), pads: spots(6.1, (i) => ({ type: 'pad', launch: this.launches[i] })),
      harbours: spots(5.05, (i) => ({ type: 'harbour', i: this.harbourRows[i] })), wxships: spots(5.25, (i) => ({ type: 'wxship', i })),
      straits: spots(5.6, (i) => ({ type: 'strait', strait: this.straits[i] })), exchanges: spots(5.7, (i) => ({ type: 'exchange', exchange: this.exchanges[i] })),
      works: spots(5.02, (i) => ({ type: 'works', i: this.workRows[i] })), sites: spots(5.65, (i) => ({ type: 'site', site: this.sites[i] })),
    }
    this.fleetAtSea = swarm(glass3(S.SHIP_VERT, S.SHIP_FRAG, { uSince: u(0), uScale: u(1) }), 5.45)
    this.planes = swarm(glass3(S.PLANE_VERT, S.PLANE_FRAG, { uSince: u(0), uScale: u(1), uDim: u(0.5), uForm: u(0) }), 5.5)
    this.sats = new Sats(glass3(S.SAT_VERT, S.SAT_FRAG, { uSince: u(0) }))
    add(this.sats.points, 6)
    this.rings = swarm(glass3(S.RING_VERT, S.RING_FRAG), 6.2)
    this.marks = swarm(glass3(S.MARK_VERT, S.MARK_FRAG, { uAtlas: u(atlas()), uNow: u(0), uHours: u(24), uMinLevel: u(0), uScale: u(1), uKinds: u(0xffff), uEmbers: u(0) }), 7)

    this.hud = new Hud(this, glass)
    this.dye()
    this.listen()
    this.apply(show)
    void this.warm()
    this.raf = requestAnimationFrame(this.frame)
  }

  /** Paints everything in the colours of the theme. What the rest of the program hands over is painted when it arrives. */
  dye() {
    const u = this.shared, g = pen.globe
    const set = (k: string, hex: string) => (u[k].value as T.Vector3).set(...rgb(hex))
    for (const [k, hex] of Object.entries({
      uSky: g.space, uSea0: g.sea[0], uSea1: g.sea[1], uLand0: g.land[0], uLand1: g.land[1], uLamp: g.lamp, uCloudInk: g.cloud, uGridInk: g.grid, uAir: g.air, uWindInk: g.wind,
      uGlow: pen.glow, uVoid: pen.void, uAuroraInk: pen.aurora, uHalo: pen.halo, uCyan: pen.cyan, uInk: pen.ink,
    })) set(k, hex)
    ;(u.uLevels.value as T.Vector3[]).forEach((v, i) => v.set(...rgb(pen.level[i])))
    ;(u.uShine.value as T.Vector2).set(...g.shine)
    u.uPaper.value = pen.dark ? 0 : 1
    u.uDusk.value = g.dusk
    u.uStars.value = g.stars
    u.uSweep.value = g.extra === 'sweep' && !calm.matches ? 1 : 0
    this.painted = ''
    this.apply(this.show)
    this.outline(...this.lined)
    this.choose(this.focus)
    this.chooseSat(this.pickedSat)
  }
  private lined: [id: number, polys: [number, number][][][] | null] = [0, null]
  private focus: Ev | null = null

  dispose() {
    cancelAnimationFrame(this.raf)
    this.off.abort()
    this.tiles.use('', 0)
    this.over.use('', 0)
    this.gl.dispose()
  }

  /**
   * Gets everything onto the graphics chip: at the start, and again if the
   * system resets the chip, as it may after sleep. The shaders are compiled in
   * the background, because drawing with an unfinished one stops the whole page
   * for seconds.
   */
  private async warm() {
    this.ready = false
    this.earth.uniforms.uDay.value = this.shared.uNight.value = this.blank
    void this.fetchMaps()
    await this.gl.compileAsync(this.scene, this.cam)
    this.ready = true
    this.onReady()
    this.poke(900)
  }

  // ------------------------------------------------------------ map data

  private async fetchMaps() {
    // Decoded away from the page's own thread, and freed once the chip has its copy.
    const photo = async (url: string) => {
      const img = await createImageBitmap(await (await fetch(url)).blob(), { imageOrientation: 'flipY', premultiplyAlpha: 'none', colorSpaceConversion: 'none' })
      const t = new T.Texture(img as unknown as HTMLImageElement)
      t.flipY = false
      t.wrapS = T.RepeatWrapping
      t.anisotropy = 8
      t.needsUpdate = true
      t.onUpdate = () => img.close()
      return t
    }
    void photo('/tex/day.jpg').then((t) => ((this.earth.uniforms.uDay.value = t), this.poke()))
    void photo('/tex/night.jpg').then((t) => ((this.shared.uNight.value = t), this.apply(this.show)))
    void fetch('/geo/lines.bin').then(async (r) => {
      const b = await r.arrayBuffer()
      const [coast, border, province] = new Uint32Array(b, 0, 3)
      const all = new Int16Array(b, 12)
      const set = (o: T.LineSegments, from: number, n: number) => o.geometry.setAttribute('aLL', new T.BufferAttribute(all.slice(from * 4, (from + n) * 4), 2, true)).setAttribute('position', new T.BufferAttribute(new Float32Array(n * 6), 3))
      set(this.lines.coast, 0, coast)
      set(this.lines.border, coast, border)
      set(this.lines.province, coast + border, province)
      this.poke()
    })
    const t = new T.DataTexture(await loadCountries(), WIDE, HIGH, T.RedFormat)
    t.wrapS = T.RepeatWrapping
    t.needsUpdate = true
    this.shared.uIds.value = t
    this.poke()
  }

  private day = ''
  private picture: { source: string; max: number } | null = null
  apply(s: Show, day = this.day, picture = this.picture) {
    this.show = { ...s }
    this.day = day
    this.picture = picture
    const u = this.shared
    u.uNightOn.value = s.night && s.base === 'tactical' ? 1 : 0
    ;(this.marks.material as T.ShaderMaterial).uniforms.uEmbers.value = s.fires && this.live ? 1 : 0
    u.uCloudOn.value = s.clouds && this.live && s.base !== 'satellite' && filled(u.uCloud) ? 1 : 0
    u.uFieldOn.value = s.field !== 'none' && this.live && this.wind.grid ? 0.78 : 0
    u.uAuroraOn.value = s.aurora && this.live && filled(u.uAurora) ? 1 : 0
    u.uGridOn.value = s.graticule ? pen.globe.mesh : 0
    this.earth.uniforms.uTone.value = s.base === 'tactical' ? 1 : 0
    this.lines.coast.visible = this.lines.border.visible = this.lines.province.visible = s.borders
    // Photographs are dark in every theme, and so need pale lines.
    const q = s.base === 'tactical' ? palette() : penOf(pen.dark ? pen.theme : THEMES[0])
    for (const [k, hex] of Object.entries({ coast: q.globe.coast, border: q.globe.border, province: q.globe.border, isobar: q.isobar, ridge: q.ridge, trench: q.trench })) ((this.lines[k as 'coast'].material as T.ShaderMaterial).uniforms.uColor.value as T.Vector3).set(...rgb(hex))
    ;(u.uPlane.value as T.Vector3).set(...rgb(q.globe.plane))
    ;(u.uSat.value as T.Vector3).set(...rgb(mix(q.globe.plane, q.cyan, 0.3)))
    if (s.isobars) this.contour()
    this.lines.isobar.visible = s.isobars && this.live
    this.wind.mesh.visible = s.wind && this.live && !!this.wind.grid && !calm.matches
    this.embers.visible = s.fires && this.live
    this.planes.visible = this.ribbons.route.visible = s.flights && this.live
    this.fleetAtSea.visible = s.ships && this.live
    this.spots.wxships.at.visible = s.wxships && this.live
    this.spots.harbours.at.visible = this.spots.straits.at.visible = s.harbours
    this.spots.exchanges.at.visible = s.exchanges && this.live
    this.spots.works.at.visible = s.works
    this.spots.sites.at.visible = s.heritage
    this.sats.points.visible = s.sats
    this.marks.visible = this.rings.visible = this.ribbons.tracks.visible = s.marks
    this.ribbons.links.visible = s.links
    this.ribbons.orbit.visible = s.sats
    this.ribbons.sigmets.visible = s.sigmets && this.live
    if (s.plates) this.fetchPlates()
    this.lines.ridge.visible = this.lines.trench.visible = s.plates
    this.spots.peaks.at.visible = s.volcanoes
    this.spots.ports.at.visible = s.airports && this.live
    this.spots.buoys.at.visible = this.spots.gauges.at.visible = s.sea && this.live
    this.spots.pads.at.visible = s.sats && this.live
    u.uShadeOn.value = s.shade && filled(u.uShade) ? SHADE : 0
    this.over.mode.value = { lights: 1, flood: 2 }[s.overlay] ?? 0
    this.over.use(s.overlay && picture ? picture.source : '', picture?.max ?? 0)
    if (s.base === 'satellite') this.tiles.use(`truecolor/${day || new Date(this.time * 1000 - 864e5).toISOString().slice(0, 10)}`, 8)
    else if (s.base === 'relief') this.tiles.use('relief/default', 7)
    else this.tiles.use('', 0)
    if (s.field !== this.painted) this.paint()
    this.poke()
  }

  private platesAsked = false
  private fetchPlates() {
    if (this.platesAsked) return
    this.platesAsked = true
    void fetch('/geo/plates.bin').then(async (r) => {
      const b = await r.arrayBuffer()
      const [trench, ridge] = new Uint32Array(b, 0, 2)
      const all = new Int16Array(b, 8)
      const set = (o: T.LineSegments, from: number, n: number) => o.geometry.setAttribute('aLL', new T.BufferAttribute(all.slice(from * 4, (from + n) * 4), 2, true)).setAttribute('position', new T.BufferAttribute(new Float32Array(n * 6), 3))
      set(this.lines.trench, 0, trench)
      set(this.lines.ridge, trench, ridge)
      this.poke()
    }, () => (this.platesAsked = false))
  }

  // ---------------------------------------------------------- live layers

  /** Replace a map and free the one before it, or a window left open would slowly fill the graphics memory. */
  private swap(u: T.IUniform, t: T.Texture) {
    const old = u.value as T.Texture
    u.value = t
    if (old === this.blank) return
    old.dispose()
    ;(old.image as Partial<ImageBitmap> | undefined)?.close?.()
  }

  async setClouds(b: ArrayBuffer) {
    const t = new T.Texture((await createImageBitmap(new Blob([b]), { imageOrientation: 'flipY' })) as unknown as HTMLImageElement)
    t.flipY = false
    t.wrapS = T.RepeatWrapping
    t.anisotropy = 8
    t.needsUpdate = true
    this.swap(this.shared.uCloud, t)
    this.apply(this.show)
  }
  setAurora(b: ArrayBuffer) {
    const t = new T.DataTexture(new Uint8Array(b), 360, 181, T.RedFormat)
    t.magFilter = t.minFilter = T.LinearFilter
    t.wrapS = T.RepeatWrapping
    t.needsUpdate = true
    this.swap(this.shared.uAurora, t)
    this.apply(this.show)
  }
  setGrid(b: ArrayBuffer) {
    this.wind.grid = new Grid(b)
    this.painted = ''
    this.contoured = false
    this.apply(this.show)
  }
  private contoured = false
  /** Lines of equal pressure take a moment to work out, so only once someone wants them. */
  private contour() {
    if (this.contoured || !this.wind.grid) return
    this.contoured = true
    const iso = isobars(this.wind.grid)
    this.peaks = iso.peaks
    this.lines.isobar.geometry.dispose()
    this.lines.isobar.geometry = new T.BufferGeometry().setAttribute('aLL', new T.BufferAttribute(iso.lines, 2)).setAttribute('position', new T.BufferAttribute(new Float32Array((iso.lines.length / 2) * 3), 3))
    ;(this.lines.isobar.material as T.ShaderMaterial).uniforms.uFull.value = 1
  }
  get grid() {
    return this.wind.grid
  }
  private painted = ''
  private paint() {
    this.painted = this.show.field
    const g = this.wind.grid
    if (!g || this.show.field === 'none') return
    const ramp = FIELDS[this.show.field], colour = ramp.colours()
    const W = 360, H = 181
    const px = new Uint8Array(W * H * 4)
    for (let y = 0; y < H; y++) for (let x = 0; x < W; x++) {
      const [r, gr, b, a] = colour(ramp.read(g, 90 - y, x - 180))
      px.set([r, gr, b, a], (y * W + x) * 4)
    }
    const t = new T.DataTexture(px, W, H)
    t.magFilter = t.minFilter = T.LinearFilter
    t.wrapS = T.RepeatWrapping
    t.needsUpdate = true
    this.swap(this.shared.uField, t)
  }
  /** One colour per country number, or nothing to clear the shading away. */
  setShade(table: Uint8Array<ArrayBuffer> | null) {
    const t = table ? new T.DataTexture(table, 256, 1) : this.blank
    t.needsUpdate = true
    this.swap(this.shared.uShade, t)
    this.shared.uShadeOn.value = table && this.show.shade ? SHADE : 0
    this.poke()
  }

  private fill(set: SpotSet, rows: Spot[]) {
    const n = rows.length
    const ll = new Float32Array(n * 2), ink = new Uint8Array(n * 4), form = new Float32Array(n * 2)
    rows.forEach((r, i) => {
      ll.set([r.lon, r.lat], i * 2)
      ink.set([...rgb(r.ink).map((v) => Math.round(v * 255)), Math.round(r.a * 255)], i * 4)
      form.set([r.form, r.size], i * 2)
    })
    const g = new T.BufferGeometry()
    g.setAttribute('position', new T.BufferAttribute(new Float32Array(n * 3), 3))
    g.setAttribute('aLL', new T.BufferAttribute(ll, 2))
    g.setAttribute('aInk', new T.BufferAttribute(ink, 4, true))
    g.setAttribute('aForm', new T.BufferAttribute(form, 2))
    const s = this.spots[set]
    s.at.geometry.dispose()
    s.at.geometry = g
    s.units = rows.map((r) => vec(r.lat, r.lon))
    this.poke()
  }
  private peakList: Peak[] = []
  private gaugeList: Gauge[] = []
  private buoyRows: number[] = []
  private portRows: number[] = []
  setPeaks(l: Peak[]) {
    this.peakList = l
    const ink = pen.rock
    this.fill('peaks', l.map((v) => ({ lat: v.lat, lon: v.lon, ink, a: (v.last ?? -1e5) > 1800 ? 0.95 : 0.5, form: 1, size: (v.last ?? -1e5) > 1800 ? 8.5 : 6.5 })))
  }
  /** Buoys grow with the waves they ride. Tide gauges are all alike. */
  setSea(b: Buoys | undefined, g: Gauge[] | undefined) {
    this.buoys = b ?? null
    const { water, title } = palette()
    this.buoyRows = (b?.id ?? []).map((_, i) => i).sort((x, y) => (b!.wave[x] ?? 0) - (b!.wave[y] ?? 0))
    this.fill('buoys', this.buoyRows.map((i) => ({ lat: b!.lat[i], lon: b!.lon[i], ink: water, a: b!.wave[i] === null ? 0.5 : 0.88, form: 0, size: 2.6 + Math.min(12, b!.wave[i] ?? 0) * 1.5 })))
    const t = Date.now() / 1000
    this.gaugeList = (g ?? []).filter((x) => t - x.last < 2 * 86400)
    this.fill('gauges', this.gaugeList.map((x) => ({ lat: x.lat, lon: x.lon, ink: title, a: 0.8, form: 2, size: 7 })))
  }
  /** Airports by how well one can see there, the worst drawn last. */
  setPorts(m: Metar, ports: Airports) {
    this.metar = m
    this.ports = ports
    const order = (i: number) => ({ '': -1, VFR: 0, MVFR: 1, IFR: 2, LIFR: 3 })[m.cat[i]] ?? -1
    const inks = Object.fromEntries(Object.entries(CATEGORY).map(([k, c]) => [k, c.ink])), none = pen.dim
    this.portRows = m.id.map((_, i) => i).sort((a, b) => order(a) - order(b))
    this.fill('ports', this.portRows.map((i) => ({ lat: m.lat[i], lon: m.lon[i], ink: inks[m.cat[i]] ?? none, a: [0.34, 0.62, 0.8, 0.95, 1][order(i) + 1], form: 0, size: [2.4, 3.1, 3.4, 4.4, 4.8][order(i) + 1] })))
  }
  setPads(l: Launch[]) {
    const t = Date.now() / 1000
    const seen = new Set<string>()
    // One mark for each pad, for its next launch.
    this.launches = l.filter((x) => x.t > t - 3600).sort((a, b) => a.t - b.t).filter((x) => { const k = `${x.lat.toFixed(1)} ${x.lon.toFixed(1)}`; return !seen.has(k) && seen.add(k) })
    this.fill('pads', this.launches.map((x, i) => ({ lat: x.lat, lon: x.lon, ink: pen.magenta, a: i < 4 ? 1 : 0.6, form: 3, size: i < 4 ? 12 : 9 })))
  }
  setSigmets(l: Sigmet[]) {
    this.sigmets = l
    this.stroke(this.ribbons.sigmets, l.map((s) => ({ pts: close(s.area).map(([lo, la]) => vec(la, lo, 1.0006)), color: rgb(s.later ? pen.magenta : grave(s) ? pen.amber : pen.ink), a: grave(s) ? 0.95 : 0.42, width: grave(s) ? 1.7 : 1, dash: s.later ? 60 : undefined })))
    this.ribbons.sigmets.visible = this.show.sigmets && this.live
  }
  pickedSat = -1
  /** A satellite's way around the planet as seen from the turning ground, half an orbit back and one ahead. */
  chooseSat(i: number) {
    this.pickedSat = i
    const out: Stroke[] = []
    if (i >= 0) {
      const lap = this.sats.lap(i), path = (from: number, to: number) => Array.from({ length: 121 }, (_, k) => this.sats.where(i, this.time + from + ((to - from) * k) / 120)).filter((p): p is V3 => !!p)
      const back = path(-lap / 2, 0), ahead = path(0, lap)
      if (back.length > 1) out.push({ pts: back, color: rgb(pen.dim), a: 0.6, width: 1.2 })
      if (ahead.length > 1) out.push({ pts: ahead, color: rgb(pen.magenta), a: 0.85, width: 1.5 })
    }
    this.stroke(this.ribbons.orbit, out)
    this.ribbons.orbit.visible = this.show.sats
  }
  setFires(b: ArrayBuffer) {
    const n = Math.floor(b.byteLength / 12)
    const g = new T.BufferGeometry()
    const f = new T.InterleavedBuffer(new Float32Array(b), 3)
    const w = new T.InterleavedBuffer(new Uint16Array(b), 6)
    const c = new T.InterleavedBuffer(new Uint8Array(b), 12)
    g.setAttribute('position', new T.BufferAttribute(new Float32Array(n * 3), 3))
    g.setAttribute('aLL', new T.InterleavedBufferAttribute(f, 2, 0))
    g.setAttribute('aMW', new T.InterleavedBufferAttribute(w, 1, 4))
    g.setAttribute('aAge', new T.InterleavedBufferAttribute(c, 1, 10))
    this.embers.geometry.dispose()
    this.embers.geometry = g
    this.poke()
  }
  setFleet(f: Craft) {
    this.fleet = f
    const n = f.lat.length
    const fix = new Float32Array(n * 4)
    const more = new Float32Array(n * 2)
    for (let i = 0; i < n; i++) {
      fix.set([f.lat[i], f.lon[i], f.trk[i], f.spd[i] ?? 0], i * 4)
      more[i * 2] = f.age[i]
      more[i * 2 + 1] = f.hex[i] === this.pickedPlane ? 1 : f.sq[i] ? 2 : 0
    }
    this.instances(this.planes, n, { aFix: [fix, 4], aMore: [more, 2] })
  }
  planeAt(i: number): [number, number] {
    const f = this.fleet!
    return travel(f.lat[i], f.lon[i], f.trk[i], (Math.min(1800, Date.now() / 1000 - f.t + f.age[i]) * (f.spd[i] ?? 0)) / 1000)
  }
  choosePlane(hex: string | null) {
    this.pickedPlane = hex
    const a = this.planes.geometry.getAttribute('aMore') as T.BufferAttribute | undefined
    if (a && this.fleet) {
      for (let k = 0; k < a.count; k++) a.setY(k, this.fleet.hex[k] === hex ? 1 : this.fleet.sq[k] ? 2 : 0)
      a.needsUpdate = true
    }
    this.poke()
  }
  /** Solid is what it has flown, dashed what is left or was not heard. */
  setRoute(r: Route | null) {
    this.route = r
    const out: Stroke[] = [], q = palette()
    const arc = (a: [number, number], b: [number, number]) => {
      const p = vec(...a), s = vec(...b), w = Math.acos(clamp(dot(p, s), -1, 1))
      return greatCircle(p, s, Math.max(4, Math.min(120, Math.ceil(w * 60)))).map((v) => v.map((x) => x * 1.0012) as V3)
    }
    const add = (pts: V3[], ink: string, a: number, width: number, dash?: number) => { if (pts.length > 1) out.push({ pts, color: rgb(ink), a, width, dash }) }
    if (r?.at) {
      // Where nobody heard it, faint dashes show the shortest way.
      let last: [number, number] | null = r.from && [r.from.lat, r.from.lon]
      const leap = (to: [number, number]) => { if (last && distance(...last, ...to) > 15) add(arc(last, to), q.dim, 0.7, 1.3, 70) }
      for (const run of r.heard) {
        leap(run[0])
        // Twice the same place has no direction, and would tear the ribbon.
        add(run.filter((p, i, l) => !i || distance(...p, ...l[i - 1]) > 0.05).map((p) => vec(...p, 1.0012)), q.ink, 0.92, 1.8)
        last = run[run.length - 1]
      }
      leap(r.at)
      if (r.to && distance(...r.at, r.to.lat, r.to.lon) > 2) add(arc(r.at, [r.to.lat, r.to.lon]), q.magenta, 0.95, 1.8, 60)
    }
    this.stroke(this.ribbons.route, out)
    this.ribbons.route.visible = this.show.flights && this.live
  }

  // ------------------------------------------------------ the sea and trade

  setShips(s: Ships) {
    this.hulls = s
    const n = s.id.length, q = palette()
    const inks = [...q.ships, q.hull].map(rgb)
    const fix = new Float32Array(n * 4), more = new Float32Array(n * 4), tint = new Float32Array(n * 4)
    for (let i = 0; i < n; i++) {
      const still = lies(s, i)
      fix.set([s.lat[i], s.lon[i], s.trk[i], s.spd[i] * 0.514444], i * 4)
      more.set([s.age[i], 3.7 + Math.min(1, (s.len[i] || 40) / 330) * 3.6, still ? 1 : 0, s.id[i] === this.pickedShip ? 1 : 0], i * 4)
      tint.set([...inks[Math.min(3, classOf(s.kind[i]))], still ? 0.62 : 0.96], i * 4)
    }
    this.instances(this.fleetAtSea, n, { aFix: [fix, 4], aMore: [more, 4], aTint: [tint, 4] })
  }
  shipAt(i: number): [number, number] {
    const s = this.hulls!
    return lies(s, i) ? [s.lat[i], s.lon[i]] : travel(s.lat[i], s.lon[i], s.trk[i], (Math.min(1200, Date.now() / 1000 - s.t + s.age[i]) * s.spd[i] * 0.514444) / 1000)
  }
  chooseShip(id: number | null) {
    this.pickedShip = id
    const a = this.fleetAtSea.geometry.getAttribute('aMore') as T.BufferAttribute | undefined
    if (a && this.hulls) {
      for (let k = 0; k < a.count; k++) a.setW(k, this.hulls.id[k] === id ? 1 : 0)
      a.needsUpdate = true
    }
    this.poke()
  }
  setWxShips(w: WxShips) {
    this.wxships = w
    const ink = pen.water
    this.fill('wxships', w.lat.map((lat, i) => ({ lat, lon: w.lon[i], ink, a: 0.9, form: 2, size: 7 })))
  }
  private harbourRows: number[] = []
  /** Ports as large as their traffic, blue or brown where a week was much busier or quieter than usual. */
  setHarbours(p: PortList) {
    this.harbours = p
    const { hull, around } = palette()
    this.harbourRows = p.id.map((_, i) => i).filter((i) => p.year[i] > 0).sort((a, b) => p.year[b] - p.year[a])
    this.fill('harbours', this.harbourRows.map((i) => {
      const k = p.usual[i] >= 7 ? p.week[i] / p.usual[i] - 1 : 0 // a handful of ships is no trend
      return { lat: p.lat[i], lon: p.lon[i], ink: k < -0.3 ? around[1] : k < -0.12 ? around[2] : k > 0.3 ? around[4] : k > 0.12 ? around[3] : hull, a: 0.86, form: 0, size: 2.2 + Math.sqrt(p.year[i]) * 0.058 }
    }))
  }
  works?: Plants
  private workRows: number[] = []
  /** Works and mines, larger where they give off more. Those whose emissions nobody has estimated are small. One group may be shown alone. */
  setWorks(p: Plants, only: number | null) {
    this.works = p
    const { kinds } = palette()
    const group = p.kinds.map(tradeOf)
    this.workRows = p.kind.map((_, i) => i).filter((i) => only === null || group[p.kind[i]] === only).sort((a, b) => p.co2[b] - p.co2[a])
    this.fill('works', this.workRows.map((i) => ({ lat: p.lat[i], lon: p.lon[i], ink: kinds[group[p.kind[i]]], a: 0.85, form: 0, size: 2.6 + Math.min(6, Math.sqrt(p.co2[i] / 1e6) * 1.3) })))
  }
  sites: Site[] = []
  setSites(l: Site[]) {
    this.sites = l
    const { ink, amber } = palette()
    this.fill('sites', l.map((s) => ({ lat: s.lat, lon: s.lon, ink: s.danger ? amber : ink, a: 0.9, form: 2, size: s.danger ? 8 : 6.5 })))
  }
  setStraits(l: Strait[]) {
    this.straits = l
    const { amber, title } = palette()
    this.fill('straits', l.map((s) => ({ lat: s.lat, lon: s.lon, ink: empty(s) ? amber : title, a: 1, form: 2, size: 11 })))
  }
  /** Exchanges are lit while they trade. */
  setExchanges(l: Exchange[]) {
    const t = Date.now() / 1000
    this.exchanges = l
    const { green, dim } = palette()
    this.fill('exchanges', l.map((x) => (trading(x, t).open ? { lat: x.lat, lon: x.lon, ink: green, a: 1, form: 0, size: 7.5 } : { lat: x.lat, lon: x.lon, ink: dim, a: 1, form: 0, size: 6 })))
  }
  setPower(l: PowerGrid[]) {
    this.power = l
    this.poke()
  }

  private instances(m: T.Mesh, n: number, attrs: Record<string, [Float32Array, number]>) {
    const old = m.geometry as T.InstancedBufferGeometry
    const g = new T.InstancedBufferGeometry()
    g.index = old.index
    g.setAttribute('position', old.getAttribute('position'))
    for (const [k, [a, size]] of Object.entries(attrs)) g.setAttribute(k, new T.InstancedBufferAttribute(a, size))
    g.instanceCount = n
    old.dispose()
    m.geometry = g
    this.poke()
  }

  // --------------------------------------------------------------- events

  setEvents(all: Iterable<Ev>, inScope: (e: Ev) => boolean) {
    this.inScope = inScope
    // The most serious are drawn last, so they are never buried.
    this.events = [...all].filter((e) => e.geo).sort((a, b) => a.level - b.level || a.t0 - b.t0)
    const n = this.events.length
    this.units = new Array(n)
    const pos = new Float32Array(n * 3), when = new Float32Array(n * 4), look = new Float32Array(n * 4)
    this.events.forEach((e, i) => {
      const p = (this.units[i] = vec(e.lat, e.lon))
      pos.set(p, i * 3)
      when.set([e.t0 / 3600 - this.epoch, e.open ? 1e7 : Math.max(e.t0, e.t1) / 3600 - this.epoch, e.level, KIND_ORDER.indexOf(e.kind) + (lasts(e) ? 32 : 0)], i * 4)
      look.set([size(e), (i * 0.618) % 1, inScope(e) ? 1 : 0, this.lit(e) ? 1 : 0], i * 4)
    })
    this.instances(this.marks, n, { aPos: [pos, 3], aWhen: [when, 4], aLook: [look, 4] })
    this.setRings()
    this.setTracks()
  }
  setFilter(f: { hours: number; minLevel: number; kinds: ReadonlySet<Kind> | null }) {
    let bits = 0
    KIND_ORDER.forEach((k, i) => (bits |= !f.kinds || f.kinds.has(k) ? 1 << i : 0))
    this.filter = { hours: f.hours, minLevel: f.minLevel, kinds: bits }
    const u = (this.marks.material as T.ShaderMaterial).uniforms
    u.uHours.value = f.hours
    u.uMinLevel.value = f.minLevel
    u.uKinds.value = bits
    this.setRings()
    this.setTracks()
  }
  setTime(t: number, isLive: boolean) {
    const jumped = isLive !== this.live || Math.abs(t - this.time) > 1800
    this.time = t
    if (isLive !== this.live) {
      this.live = isLive
      this.apply(this.show)
    }
    const [la, lo] = subsolar(t)
    ;(this.shared.uSun.value as T.Vector3).set(...vec(la, lo))
    ;(this.marks.material as T.ShaderMaterial).uniforms.uNow.value = t / 3600 - this.epoch
    if (jumped) {
      this.setRings()
      this.setTracks()
    }
    this.dirty = true
  }
  /** Being looked at, so it is drawn whatever the filters and the clock say. */
  private lit = (e: Ev) => e.id === this.chosen || this.ends.includes(e.id)
  private light() {
    const look = this.marks.geometry.getAttribute('aLook') as T.BufferAttribute | undefined
    if (look) {
      this.events.forEach((e, i) => look.setW(i, this.lit(e) ? 1 : 0))
      look.needsUpdate = true
    }
    this.setTracks()
  }
  shown(e: Ev): boolean {
    if (this.lit(e)) return true
    if (!this.show.marks) return false
    const f = this.filter
    const level = this.levelOf(e)
    if (e.kind === 'fire' && level === 0 && this.embers.visible) return false
    return e.t0 <= this.time && (!!e.open || Math.max(e.t0, e.t1) >= this.time - f.hours * 3600) && level >= f.minLevel && ((f.kinds >> KIND_ORDER.indexOf(e.kind)) & 1) === 1
  }
  scopeOf = (e: Ev) => this.inScope(e)
  levelOf = (e: Ev) => levelAt(e, this.time)
  unit = (i: number) => this.units[i]

  private setRings() {
    const list = this.events.filter((e) => this.shown(e) && this.inScope(e) && this.time - e.t0 < 86400 && ((e.kind === 'quake' && (e.mag ?? 0) >= 4.5) || (this.levelOf(e) >= 2 && e.kind !== 'weather'))).slice(-60)
    const pos = new Float32Array(list.length * 3), ring = new Float32Array(list.length * 4)
    list.forEach((e, i) => {
      pos.set(vec(e.lat, e.lon), i * 3)
      const reach = e.kind === 'quake' ? 60 * 1.75 ** ((e.mag ?? 5) - 4.5) + 60 : 220
      ring.set([Math.min(1100, reach) / EARTH_KM, this.levelOf(e), (i * 0.618) % 1, 0], i * 4)
    })
    this.instances(this.rings, list.length, { aPos: [pos, 3], aRing: [ring, 4] })
  }
  private setTracks() {
    const out: Stroke[] = [], q = palette()
    for (const e of this.events) {
      if (!e.track || e.track.length < 2 || !this.shown(e)) continue
      const past = e.track.filter((p) => p.t <= this.time), next = e.track.filter((p) => p.t > this.time)
      const path = (l: typeof past) => l.map((p) => vec(p.lat, p.lon, 1.001))
      if (past.length > 1) out.push({ pts: path(past), color: rgb(q.level[this.levelOf(e)]), a: 0.85, width: 1.6 })
      if (next.length) out.push({ pts: path([...past.slice(-1), ...next]), color: rgb(q.magenta), a: 0.8, width: 1.6, dash: 60 })
    }
    this.stroke(this.ribbons.tracks, out)
  }

  /** Links between events. Their ends are equal: nothing here implies a cause. */
  setLinks(list: Relation[], byId: (id: string) => Ev | undefined, chosen: string | null) {
    const out: Stroke[] = [], q0 = palette()
    for (const r of list) {
      const a = byId(r.a), b = byId(r.b)
      if (!a?.geo || !b?.geo) continue
      const p = vec(a.lat, a.lon), q = vec(b.lat, b.lon)
      const w = Math.acos(clamp(dot(p, q), -1, 1))
      if (w < 0.002) continue
      const n = Math.max(8, Math.min(48, Math.ceil(w * 40)))
      const on = r.id === chosen
      const strong = r.grade === 'consistent' || r.grade === 'stated'
      out.push({
        pts: greatCircle(p, q, n).map((v, i, l) => {
          const t = i / (l.length - 1)
          const h = 1.001 + Math.min(0.3, 0.012 + w * 0.22) * 4 * t * (1 - t) * 0.6
          return [v[0] * h, v[1] * h, v[2] * h] as V3
        }),
        color: rgb(r.grade === 'stated' ? q0.ink : q0.magenta), a: on ? 1 : strong ? 0.8 : 0.34, width: on ? 2.6 : strong ? 1.7 : 1, dash: strong || on ? undefined : 70,
      })
    }
    this.stroke(this.ribbons.links, out)
    const r = list.find((x) => x.id === chosen)
    const ends = r ? [r.a, r.b] : []
    if (ends.join() !== this.ends.join()) {
      this.ends = ends
      this.light()
    }
  }

  /** The chosen event's footprint, and its line in the marks buffer. */
  choose(e: Ev | null) {
    this.chosen = e?.id ?? null
    this.focus = e
    this.light()
    const out: Stroke[] = []
    if (e?.geo && e.r && e.r > 15) out.push({ pts: circle(e.lat, e.lon, Math.min(4000, e.r)), color: rgb(pen.level[this.levelOf(e)]), a: 0.7, width: 1.2, dash: 50 })
    this.stroke(this.ribbons.focus, out)
    this.poke()
  }

  outline(id: number, polys: [number, number][][][] | null) {
    this.shared.uPick.value = id
    this.lined = [id, polys]
    const color = rgb(pen.cyan)
    this.stroke(this.ribbons.outline, (polys ?? []).flatMap((p) => p.map((ring) => ({ pts: ring.map(([lo, la]) => vec(la, lo, 1.0004)), color, a: 0.85, width: 1.1 }))))
  }

  private stroke(m: T.Mesh, list: Stroke[]) {
    let verts = 0, quads = 0
    for (const s of list) (verts += s.pts.length * 2), (quads += s.pts.length - 1)
    const pos = new Float32Array(verts * 3), next = new Float32Array(verts * 3), info = new Float32Array(verts * 4), tint = new Float32Array(verts * 4)
    const index = new Uint32Array(quads * 6)
    let v = 0, q = 0
    for (const s of list) {
      let along = 0
      s.pts.forEach((p, i) => {
        const n = s.pts.length
        const b = i < n - 1 ? s.pts[i + 1] : [2 * p[0] - s.pts[i - 1][0], 2 * p[1] - s.pts[i - 1][1], 2 * p[2] - s.pts[i - 1][2]]
        if (i) along += Math.hypot(p[0] - s.pts[i - 1][0], p[1] - s.pts[i - 1][1], p[2] - s.pts[i - 1][2])
        for (const side of [-1, 1]) {
          pos.set(p, v * 3)
          next.set(b as V3, v * 3)
          info.set([side, along, s.width, s.dash ?? 0], v * 4)
          tint.set([...s.color, s.a], v * 4)
          v++
        }
        if (i < n - 1) index.set([v - 2, v - 1, v, v, v - 1, v + 1], q++ * 6)
      })
    }
    const g = new T.BufferGeometry()
    g.setIndex(new T.BufferAttribute(index, 1))
    g.setAttribute('position', new T.BufferAttribute(pos, 3))
    g.setAttribute('aNext', new T.BufferAttribute(next, 3))
    g.setAttribute('aInfo', new T.BufferAttribute(info, 4))
    g.setAttribute('aTint', new T.BufferAttribute(tint, 4))
    m.geometry.dispose()
    m.geometry = g
    m.visible = m === this.ribbons.links ? this.show.links : m === this.ribbons.tracks ? this.show.marks : true
    this.poke()
  }

  // --------------------------------------------------------------- camera

  resize(w: number, h: number) {
    if (w < 2 || h < 2) return
    const first = this.width === 1
    const share = first ? 1 : this.view.alt / this.fit()
    this.width = w
    this.height = h
    this.gl.setPixelRatio(this.ratio)
    this.gl.setSize(w, h, false)
    this.hud.resize(w, h)
    this.cam.aspect = w / h
    if (share > 0.8) this.view.alt = clamp(share * this.fit(), NEAREST, FARTHEST) // the whole planet stays in view
    if (this.ready) this.render(performance.now()) // never show a stretched frame
  }
  /** The altitude at which the whole planet just fits. */
  fit(): number {
    const half = Math.atan(TAN * Math.min(1, this.width / this.height))
    return 1 / Math.sin(half * 0.885) - 1 // with room for the ring around it
  }
  flyTo(lat: number, lon: number, alt = Math.min(this.view.alt, 1.1), ms = 1300) {
    this.spin = [0, 0]
    alt = clamp(alt, NEAREST, FARTHEST)
    if (calm.matches) {
      Object.assign(this.view, { lat, lon, alt })
      this.flight = null
    } else {
      const v = this.view
      const far = distance(v.lat, v.lon, lat, lon) / EARTH_KM
      const hop = Math.max(0, Math.min(1.3, far * 1.1 - Math.max(v.alt, alt) * 0.5))
      this.flight = { from: [v.lat, v.lon, v.alt], to: [lat, lon, alt], start: performance.now(), time: ms * (0.75 + Math.min(0.75, far * 0.5)), hop }
      this.wind.clear()
    }
    this.poke(2500)
  }
  private steer(ms: number) {
    const f = this.flight, v = this.view
    if (f) {
      const x = clamp((ms - f.start) / f.time, 0, 1)
      const e = x < 0.5 ? 4 * x ** 3 : 1 - (-2 * x + 2) ** 3 / 2
      const a = vec(f.from[0], f.from[1]), b = vec(f.to[0], f.to[1])
      const w = Math.acos(clamp(dot(a, b), -1, 1))
      if (w > 1e-5) {
        const p = Math.sin((1 - e) * w) / Math.sin(w), q = Math.sin(e * w) / Math.sin(w)
        ;[v.lat, v.lon] = latlon([a[0] * p + b[0] * q, a[1] * p + b[1] * q, a[2] * p + b[2] * q])
      } else [v.lat, v.lon] = [f.to[0], f.to[1]]
      v.alt = Math.exp(Math.log(f.from[2]) * (1 - e) + Math.log(f.to[2]) * e) + f.hop * Math.sin(Math.PI * e) ** 2
      if (x >= 1) this.flight = null
    } else if (this.tail && !this.drag) {
      const p = this.tail()
      if (p) {
        v.lat += (p[0] - v.lat) * 0.14
        v.lon += wrap(p[1] - v.lon) * 0.14
      }
    } else if (!this.drag && (Math.abs(this.spin[0]) > 1e-3 || Math.abs(this.spin[1]) > 1e-3)) {
      v.lat += this.spin[0]
      v.lon += this.spin[1]
      this.spin = [this.spin[0] * 0.92, this.spin[1] * 0.92]
      this.poke(200)
    }
    v.lat = clamp(v.lat, -86, 86)
    v.lon = wrap(v.lon)
  }
  /** Degrees of arc per css pixel at the centre of the view. */
  get perPixel() {
    return (2 * TAN * this.view.alt) / this.height / RAD
  }

  /** Screen position of a point, or null behind the horizon. */
  project(p: V3, lift = 1): [number, number] | null {
    const eye = this.shared.uEye.value as T.Vector3
    const d = eye.length()
    if ((p[0] * eye.x + p[1] * eye.y + p[2] * eye.z) / d < 1 / d + 0.004 && lift === 1) return null
    const v = this.spare.set(p[0] * lift, p[1] * lift, p[2] * lift, 1).applyMatrix4(this.matrix)
    if (v.w <= 0) return null
    return [(v.x / v.w * 0.5 + 0.5) * this.width, (0.5 - (v.y / v.w) * 0.5) * this.height]
  }
  private readonly spare = new T.Vector4()

  /** The place under a screen position. */
  ground(x: number, y: number): [number, number] | null {
    const e = this.earth.uniforms
    const nx = (x / this.width) * 2 - 1, ny = 1 - (y / this.height) * 2
    const f = e.uFwd.value as T.Vector3, r = e.uRight.value as T.Vector3, up = e.uUp.value as T.Vector3
    const eye = this.shared.uEye.value as T.Vector3
    const ray = f.clone().addScaledVector(r, nx).addScaledVector(up, ny).normalize()
    const b = eye.dot(ray), h = b * b - eye.lengthSq() + 1
    if (h < 0 || b > 0) return null
    const p = eye.clone().addScaledVector(ray, -b - Math.sqrt(h))
    return latlon([p.x, p.y, p.z])
  }

  // ---------------------------------------------------------- interaction

  private listen() {
    const g = this.glass
    const opt = { signal: this.off.signal }
    this.canvas.addEventListener('webglcontextrestored', () => void this.warm(), opt)
    const at = (e: PointerEvent | WheelEvent | MouseEvent): [number, number] => {
      const b = g.getBoundingClientRect()
      return [e.clientX - b.left, e.clientY - b.top]
    }
    g.addEventListener('pointerdown', (e) => {
      if (e.button !== 0) return
      g.setPointerCapture(e.pointerId)
      const [x, y] = at(e)
      this.flight = null
      this.spin = [0, 0]
      this.drag = { x, y, px: x, py: y, t: performance.now(), moved: false }
    }, opt)
    g.addEventListener('pointermove', (e) => {
      const [x, y] = at(e)
      const d = this.drag
      if (d) {
        if (!d.moved && Math.hypot(x - d.x, y - d.y) < 4) return
        d.moved = true
        const k = this.perPixel
        const da = (y - d.py) * k, dl = (-(x - d.px) * k) / Math.max(0.25, Math.cos(this.view.lat * RAD))
        this.view.lat = clamp(this.view.lat + da, -86, 86)
        this.view.lon = wrap(this.view.lon + dl)
        this.spin = [this.spin[0] * 0.5 + da * 0.5, this.spin[1] * 0.5 + dl * 0.5]
        d.px = x
        d.py = y
        g.style.cursor = 'grabbing'
        this.poke(400)
        this.onView()
        this.onDrag()
      } else this.hover(x, y)
    }, opt)
    g.addEventListener('pointerup', (e) => {
      const d = this.drag
      this.drag = null
      if (!d) return
      const [x, y] = at(e)
      if (d.moved) {
        if (calm.matches) this.spin = [0, 0]
        this.poke(1200)
      } else this.onPick(this.pick(x, y))
      this.hover(x, y)
    }, opt)
    g.addEventListener('pointercancel', () => (this.drag = null), opt)
    g.addEventListener('pointerleave', () => {
      if (!this.drag) this.setHover(null, 0, 0)
    }, opt)
    g.addEventListener('wheel', (e) => {
      e.preventDefault()
      const [x, y] = at(e)
      this.zoom(Math.exp(clamp(e.deltaY * (e.deltaMode === 1 ? 30 : 1), -240, 240) * 0.0017), x, y)
    }, { passive: false, signal: this.off.signal })
    g.addEventListener('dblclick', (e) => {
      const [x, y] = at(e)
      const p = this.ground(x, y)
      if (p) this.flyTo(p[0], p[1], this.view.alt * 0.4, 700)
    }, opt)
    g.addEventListener('keydown', (e) => {
      const k = this.perPixel * 60
      const v = this.view
      if (e.key === 'ArrowLeft') v.lon = wrap(v.lon - k)
      else if (e.key === 'ArrowRight') v.lon = wrap(v.lon + k)
      else if (e.key === 'ArrowUp') v.lat = clamp(v.lat + k, -86, 86)
      else if (e.key === 'ArrowDown') v.lat = clamp(v.lat - k, -86, 86)
      else if (e.key === '+' || e.key === '=') this.zoom(0.8)
      else if (e.key === '-') this.zoom(1.25)
      else if (e.key === 'Enter') this.onPick(this.pick(this.width / 2, this.height / 2))
      else return
      e.preventDefault()
      this.flight = null
      this.poke(300)
    }, opt)
  }
  zoom(by: number, x = this.width / 2, y = this.height / 2) {
    this.flight = null
    const v = this.view
    const before = this.ground(x, y)
    v.alt = clamp(v.alt * by, NEAREST, Math.max(FARTHEST, this.fit()))
    this.aim()
    const after = this.ground(x, y)
    if (before && after) {
      v.lat = clamp(v.lat + (before[0] - after[0]) * 0.9, -86, 86)
      v.lon = wrap(v.lon + wrap(before[1] - after[1]) * 0.9)
    }
    this.poke(500)
    this.onView()
  }

  private hover(x: number, y: number) {
    this.setHover(this.pick(x, y), x, y)
  }
  private setHover(t: Target | null, x: number, y: number) {
    this.hovered = t
    const id = t?.type === 'country' ? t.id : 0
    this.shared.uHover.value = id
    this.glass.style.cursor = t && t.type !== 'country' ? 'pointer' : 'grab'
    this.onHover(t, x, y)
    this.dirty = true
  }

  pick(x: number, y: number): Target | null {
    let best: Target | null = null
    let near = 13
    const test = (p: V3, reach: number, make: () => Target, lift = 1) => {
      const s = this.project(p, lift)
      if (!s) return
      const d = Math.hypot(s[0] - x, s[1] - y) - reach
      if (d < near) {
        near = d
        best = make()
      }
    }
    for (let i = this.events.length - 1; i >= 0; i--) {
      const e = this.events[i]
      if (this.shown(e)) test(this.units[i], this.levelOf(e) * 3 + (this.inScope(e) ? 1 : -4), () => ({ type: 'event', ev: e }))
    }
    if (best) return best
    near = 9
    for (const c of this.hud.dots) test(vec(c.lat, c.lon), 0, () => ({ type: 'city', city: c }))
    if (best) return best
    if (this.sats.points.visible) this.sats.each((p, i) => test(p, 0, () => ({ type: 'sat', i }), 1.000001))
    if (best) return best
    for (const d of this.hud.donuts) if (Math.hypot(d.x - x, d.y - y) < d.r + 3) return { type: 'grid', grid: d.grid }
    // From near, whatever moves is easier to miss than what stands still, so it is looked for first.
    const low = this.view.alt < 0.6
    if (low && (best = this.mover(x, y))) return best
    near = 9
    for (const s of [this.spots.pads, this.spots.straits, this.spots.exchanges, this.spots.sites, this.spots.ports, this.spots.buoys, this.spots.gauges, this.spots.wxships, this.spots.harbours, this.spots.works, this.spots.peaks]) {
      if (!s.at.visible || (s.at.material as T.ShaderMaterial).uniforms.uAlpha.value < 0.2) continue
      s.units.forEach((p, i) => test(p, 0, () => s.target(i)))
      if (best) return best
    }
    if (!low && (best = this.mover(x, y))) return best
    const g = this.ground(x, y)
    if (g && this.ribbons.sigmets.visible) {
      const s = this.sigmets.filter((s) => within(s.area, g[0], g[1])).sort((a, b) => Number(grave(b)) - Number(grave(a)) || Number(!!a.later) - Number(!!b.later))[0]
      if (s) return { type: 'sigmet', sigmet: s }
    }
    const id = g ? countryAt(g[0], g[1]) : 0
    return id ? { type: 'country', id } : null
  }

  /** The aircraft or ship under the pointer. */
  private mover(x: number, y: number): Target | null {
    if (this.view.alt > 2.4) return null
    const eye = this.shared.uEye.value as T.Vector3, d = eye.length()
    let near = this.view.alt < 0.3 ? 11 : 7, best: Target | null = null
    const look = (n: number, lat: number[], lon: number[], at: (i: number) => [number, number], make: (i: number) => Target) => {
      for (let i = 0; i < n; i++) {
        const p = vec(lat[i], lon[i])
        if ((p[0] * eye.x + p[1] * eye.y + p[2] * eye.z) / d < 1 / d) continue
        const s = this.project(p) // most are far away, and need no closer look
        if (!s || Math.abs(s[0] - x) > 160 || Math.abs(s[1] - y) > 160) continue
        const q = this.project(vec(...at(i))) ?? s
        const far = Math.hypot(q[0] - x, q[1] - y)
        if (far < near) (near = far), (best = make(i))
      }
    }
    const f = this.fleet, s = this.hulls
    if (this.planes.visible && f) look(f.lat.length, f.lat, f.lon, (i) => this.planeAt(i), (i) => ({ type: 'plane', hex: f.hex[i] }))
    if (this.fleetAtSea.visible && s) look(s.lat.length, s.lat, s.lon, (i) => this.shipAt(i), (i) => ({ type: 'ship', id: s.id[i] }))
    return best
  }

  // ---------------------------------------------------------------- frame

  /** Something changed: draw again, and stay smooth for a while. */
  poke(ms = 0) {
    this.dirty = true
    if (ms) this.awake = Math.max(this.awake, performance.now() + ms)
  }

  private aim() {
    const v = this.view, dist = 1 + v.alt
    const p = vec(v.lat, v.lon, dist)
    this.cam.position.set(...p)
    this.cam.up.set(0, 1, 0)
    this.cam.lookAt(0, 0, 0)
    this.cam.near = Math.max(0.002, v.alt * 0.2)
    this.cam.far = dist + 3
    this.cam.updateProjectionMatrix()
    this.cam.updateMatrixWorld()
    this.matrix.multiplyMatrices(this.cam.projectionMatrix, this.cam.matrixWorldInverse)
    ;(this.shared.uEye.value as T.Vector3).copy(this.cam.position)
    const e = this.earth.uniforms
    const [r, u, f] = [e.uRight.value, e.uUp.value, e.uFwd.value] as T.Vector3[]
    this.cam.matrixWorld.extractBasis(r, u, f)
    f.negate()
    r.multiplyScalar(TAN * this.cam.aspect)
    u.multiplyScalar(TAN)
  }

  private resting = false
  /** Stop drawing while something else covers the globe. */
  rest(yes: boolean) {
    this.resting = yes
    if (!yes) this.poke()
  }

  private frame = (ms: number) => {
    this.raf = requestAnimationFrame(this.frame)
    if (!this.ready || this.resting || document.hidden || !this.canvas.isConnected || this.canvas.offsetParent === null) return
    const lively = !!this.flight || !!this.drag || ms < this.awake
    const drifting = (this.wind.mesh.visible && this.view.alt > 0.05) || ((this.rings.geometry as T.InstancedBufferGeometry).instanceCount > 0 && !calm.matches) || this.planes.visible || this.sats.points.visible || (this.fleetAtSea.visible && this.view.alt < 0.4) || this.shared.uSweep.value > 0 || this.hud.adrift
    const gap = lively ? 0 : drifting ? 33 : this.dirty ? 33 : 1000
    const waited = ms - this.last
    if (waited < gap - 3) return
    if (lively && waited < 400) this.pace(waited)
    this.fps = this.fps * 0.92 + (1000 / Math.max(1, waited)) * 0.08
    this.last = ms
    this.render(ms)
  }

  /** Trade a little sharpness for smoothness when the graphics chip is busy. */
  private pace(waited: number) {
    this.slow = clamp(this.slow + (waited > 27 ? 1 : waited < 18 ? -0.6 : 0), -400, 24)
    if (this.slow >= 24 && this.ratio > 0.75) {
      this.ratio = Math.max(0.75, this.ratio - 0.2)
      this.slow = 0
      this.gl.setPixelRatio(this.ratio)
      this.gl.setSize(this.width, this.height, false)
    }
  }

  private render(ms: number) {
    this.dirty = false
    this.steer(ms)
    this.aim()
    const u = this.shared
    const alt = this.view.alt
    ;(u.uRes.value as T.Vector2).set(this.width * this.ratio, this.height * this.ratio)
    u.uRatio.value = this.ratio
    u.uAlt.value = alt
    if (!calm.matches) u.uAnim.value = (ms / 1000) % 3600
    u.uPicked.value += ((u.uPick.value ? 1 : 0) - u.uPicked.value) * (calm.matches ? 1 : 0.12)
    const px = 1 / this.perPixel
    u.uGrid.value = [1, 2, 5, 10, 15, 30].find((g) => g * px > 64) ?? 30
    const close = clamp(1.25 - Math.log2(Math.max(alt, 0.03)) * 0.10, 0.92, 1.45)
    ;(this.marks.material as T.ShaderMaterial).uniforms.uScale.value = close
    ;(this.embers.material as T.ShaderMaterial).uniforms.uZoom.value = clamp(1.2 / Math.sqrt(alt), 0.85, 3)
    ;(this.lines.province.material as T.ShaderMaterial).uniforms.uAlpha.value = clamp((1.6 - alt) * 0.32, 0, 0.3)
    const t = Date.now() / 1000
    if (this.planes.visible && this.fleet) {
      const p = (this.planes.material as T.ShaderMaterial).uniforms
      p.uSince.value = t - this.fleet.t
      // Without the marks of events, aircraft are what the globe is about.
      const alone = !this.show.marks
      p.uScale.value = clamp(1.18 - Math.log2(Math.max(alt, 0.05)) * 0.30, alone ? 0.74 : 0.58, 2)
      p.uDim.value = clamp((this.show.base === 'tactical' ? 0.62 : 0.8) - alt * 0.135, alone ? 0.72 : 0.2, 0.94) + (alt < 0.5 ? 0.24 : 0)
      p.uForm.value = clamp((p.uScale.value - 1.22) / 0.32, 0, 1)
    }
    if (this.fleetAtSea.visible && this.hulls) {
      const p = (this.fleetAtSea.material as T.ShaderMaterial).uniforms
      p.uSince.value = t - this.hulls.t
      p.uScale.value = clamp(1.0 - Math.log2(Math.max(alt, 0.03)) * 0.27, 0.5, 2.2)
    }
    const zoom = (s: Spots, size: number, a = 1) => { const m = (s.at.material as T.ShaderMaterial).uniforms; m.uZoom.value = size; m.uAlpha.value = a }
    const near = 1 / Math.sqrt(Math.max(alt, 0.05))
    zoom(this.spots.ports, clamp(0.55 + near * 0.55, 0.85, 2.6))
    zoom(this.spots.buoys, clamp(0.5 + near * 0.6, 0.85, 1.7))
    zoom(this.spots.gauges, clamp(0.6 + near * 0.4, 0.9, 1.4), clamp((1.7 - alt) * 1.6, 0, 1)) // a thousand of them, so only up close
    zoom(this.spots.peaks, clamp(0.55 + near * 0.5, 0.8, 1.7), clamp(1.15 - alt * 0.13, 0.55, 1))
    zoom(this.spots.pads, clamp(0.7 + near * 0.3, 0.9, 1.4))
    zoom(this.spots.harbours, clamp(0.35 + near * 0.62, 0.62, 2.1), clamp(0.72 + near * 0.2, 0.72, 1))
    zoom(this.spots.wxships, clamp(0.6 + near * 0.4, 0.8, 1.5), clamp(1.2 - alt * 0.14, 0.6, 1))
    zoom(this.spots.straits, clamp(0.8 + near * 0.2, 0.9, 1.3))
    zoom(this.spots.works, clamp(0.4 + near * 0.5, 0.62, 2.2), clamp(0.72 + near * 0.2, 0.72, 1))
    zoom(this.spots.sites, clamp(0.55 + near * 0.45, 0.75, 1.7), clamp(1.15 - alt * 0.12, 0.62, 1))
    zoom(this.spots.exchanges, clamp(0.8 + near * 0.25, 0.9, 1.5))
    // Close to the ground one country would fill the view with its colour.
    if (u.uShadeOn.value) u.uShadeOn.value = SHADE * clamp(0.3 + alt * 0.6, 0.38, 1)
    if (this.sats.points.visible) this.sats.update(this.time + (this.live ? (t % 1) : 0))
    if (this.wind.mesh.visible && ms - this.windAt > 30 && !this.flight) {
      this.windAt = ms
      const reach = Math.min(82, (Math.hypot(this.width, this.height) / 2) * this.perPixel * 1.15)
      this.wind.step(this.view.lat, this.view.lon, reach, alt)
    }
    const eye = u.uEye.value as T.Vector3
    if (this.tiles.update([eye.x, eye.y, eye.z], this.matrix, px * this.ratio, ms)) this.poke(120)
    if (this.over.update([eye.x, eye.y, eye.z], this.matrix, px * this.ratio, ms)) this.poke(120)
    if (Math.abs(u.uPicked.value - (u.uPick.value ? 1 : 0)) > 0.01) this.dirty = true
    this.gl.render(this.scene, this.cam)
    this.hud.draw()
  }
  get pictures() {
    return this.tiles.pictures
  }
  get overlaid() {
    return this.over.pictures
  }
}

// ------------------------------------------------------------------ helpers

/** Hazards that ground aircraft rather than shake them. */
const close = (ring: [number, number][]) => (ring.length && (ring[0][0] !== ring.at(-1)![0] || ring[0][1] !== ring.at(-1)![1]) ? [...ring, ring[0]] : ring)
const filled = (u: T.IUniform) => ((u.value as T.Texture).image as { width: number } | null)!.width > 1

function size(e: Ev): number {
  const base = [9, 13, 17, 21][e.level]
  if (e.kind === 'quake') return clamp(5 + (e.mag ?? 3) * 1.9 + e.level * 2, 7, 27)
  if (e.kind === 'news') return 9
  return base
}

function circle(lat: number, lon: number, km: number): V3[] {
  return Array.from({ length: 97 }, (_, i) => vec(...travel(lat, lon, (i / 96) * 360, km), 1.001))
}

/** All symbols in one texture: red holds the shape, green a wider dark halo. */
function atlas(): T.Texture {
  const cell = 96, n = 4
  const c = document.createElement('canvas')
  c.width = c.height = cell * n
  const g = c.getContext('2d')!
  g.fillStyle = '#000'
  g.fillRect(0, 0, c.width, c.height)
  g.globalCompositeOperation = 'lighter'
  g.lineCap = g.lineJoin = 'round'
  KIND_ORDER.forEach((k, i) => {
    const { s, f } = GLYPHS[k]
    g.setTransform(cell / 30, 0, 0, cell / 30, (i % n) * cell + cell / 10, Math.floor(i / n) * cell + cell / 10)
    for (const [ink, extra] of [['#0f0', 4.4], ['#f00', 0]] as const) {
      g.strokeStyle = g.fillStyle = ink
      if (s) {
        g.lineWidth = 2.5 + extra
        g.stroke(new Path2D(s))
      }
      if (f) {
        g.fill(new Path2D(f))
        if (extra) {
          g.lineWidth = extra
          g.stroke(new Path2D(f))
        }
      }
    }
  })
  const t = new T.CanvasTexture(c)
  t.flipY = false
  t.generateMipmaps = true
  t.minFilter = T.LinearMipmapLinearFilter
  return t
}

type RGBA = [number, number, number, number]
type Stops = [at: number, ink: string, strength: number][]
interface Ramp { name: string; unit: string; readonly stops: Stops; read: (g: Grid, lat: number, lon: number) => number; colours: () => (v: number) => RGBA }
/** A scale of colours in two editions: strong means light on a dark map and dark on a pale one. */
function ramp(name: string, unit: string, dark: Stops, pale: Stops, read: Ramp['read']): Ramp {
  return {
    name, unit, read,
    get stops() { return pen.dark ? dark : pale },
    colours() {
      const c = this.stops.map(([v, hex, a]) => [v, ...rgb(hex).map((x) => x * 255), a * 255])
      return (v) => {
        if (v <= c[0][0]) return c[0].slice(1) as RGBA
        for (let i = 1; i < c.length; i++) if (v <= c[i][0]) {
          const t = (v - c[i - 1][0]) / (c[i][0] - c[i - 1][0])
          return c[i].slice(1).map((x, k) => x * t + c[i - 1][k + 1] * (1 - t)) as RGBA
        }
        return c[c.length - 1].slice(1) as RGBA
      }
    },
  }
}
/** Forecast fields. Temperature and pressure diverge around a normal value, wind and rain climb one hue. */
export const FIELDS: Record<Exclude<Show['field'], 'none'>, Ramp> = {
  temp: ramp('Temperature', '°C', [[-40, '#2a4fb8', 0.85], [-15, '#4f8fe0', 0.8], [5, '#8fbfd6', 0.62], [15, '#59656d', 0.5], [25, '#d79a63', 0.66], [35, '#e2643b', 0.82], [45, '#c42f2a', 0.9]],
    [[-40, '#1c3c9c', 0.88], [-15, '#3f82d2', 0.78], [5, '#a3caea', 0.66], [15, '#f1eee6', 0.45], [25, '#efb585', 0.68], [35, '#d95f2e', 0.82], [45, '#a31d1a', 0.92]], (g, a, o) => g.temp(a, o)),
  rain: ramp('Rainfall', 'mm/h', [[0.05, '#1c4a78', 0], [0.4, '#23649c', 0.5], [2, '#3b8ed0', 0.72], [6, '#7cc0ee', 0.85], [15, '#e3f4ff', 0.95]],
    [[0.05, '#cde2f5', 0], [0.4, '#93bfe6', 0.66], [2, '#5596d2', 0.8], [6, '#2163a8', 0.9], [15, '#0a3673', 0.96]], (g, a, o) => g.rain(a, o)),
  wind: ramp('Wind speed', 'kt', [[0, '#123a35', 0.1], [15, '#1d6a5c', 0.42], [30, '#35a58a', 0.66], [50, '#8fe0c0', 0.82], [80, '#f1fff8', 0.94]],
    [[0, '#e4f2ed', 0.08], [15, '#a3d6c4', 0.55], [30, '#52a98b', 0.74], [50, '#1c7156', 0.88], [80, '#053b2b', 0.96]], (g, a, o) => Math.hypot(...g.wind(a, o)) * 1.944),
  press: ramp('Sea-level pressure', 'hPa', [[960, '#7c4fd0', 0.85], [990, '#7f7fd2', 0.68], [1013, '#59656d', 0.35], [1030, '#c9a457', 0.62], [1050, '#efc768', 0.85]],
    [[960, '#5429ab', 0.86], [990, '#968bd9', 0.66], [1013, '#f0ede5', 0.35], [1030, '#d6a746', 0.66], [1050, '#94630a', 0.88]], (g, a, o) => g.pressure(a, o)),
}
