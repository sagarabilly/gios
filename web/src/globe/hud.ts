import type { City, Ev, PowerGrid } from '../lib/types'
import { coords, measure, num, span } from '../lib/fmt'
import { hazard } from '../lib/flying'
import { countdown } from '../lib/heavens'
import { cover, type Box } from '../lib/cover'
import { change, trading } from '../lib/market'
import { complete, parts, PLACE, size, SOURCES } from '../lib/power'
import { against, empty, lately } from '../lib/sea'
import { code, pace } from '../lib/sky'
import { bearing, dot, RAD, subsolar, travel, vec, EARTH_KM, type V3 } from '../lib/sphere'
import { alpha, calm, mix, pen } from '../lib/theme'
import { crewed } from './sats'
import type { Globe } from './globe'

const FONT = '"B612", sans-serif'
const NUM = FONT // same figure widths as B612 Mono, without its gaps after points
const CODE = '"B612 Mono", monospace'

/** Lettering and brackets drawn over the globe, like symbology on a glass display. */
export class Hud {
  private readonly c: CanvasRenderingContext2D
  private taken: Box[] = []
  private readonly covered = cover(() => this.canvas.parentElement!)
  /** Cities drawn in the last frame, which are the ones that can be clicked. */
  dots: City[] = []
  /** Power grids drawn in the last frame, for the same reason. */
  donuts: { grid: PowerGrid; x: number; y: number; r: number }[] = []
  /** Names of countries, with the monitored ones first and then by how large they are on a map. */
  static lands: { iso: string; name: string; at: V3; rank: number }[] = []
  static focus: string | null = null
  /** Whether petals drift past, which needs a new picture again and again. */
  adrift = false

  constructor(private readonly g: Globe, private readonly canvas: HTMLCanvasElement) {
    this.c = canvas.getContext('2d')!
    void Promise.all([document.fonts.load(`11px ${FONT}`), document.fonts.load(`11px ${CODE}`)]).then(() => g.poke())
  }
  resize(w: number, h: number) {
    const r = devicePixelRatio || 1
    this.canvas.width = Math.round(w * r)
    this.canvas.height = Math.round(h * r)
  }

  private free(b: Box): boolean {
    if (b[0] < 4 || b[1] < 4 || b[0] + b[2] > this.g.width - 4 || b[1] + b[3] > this.g.height - 4) return false
    return !this.taken.some((t) => b[0] < t[0] + t[2] && t[0] < b[0] + b[2] && b[1] < t[1] + t[3] && t[1] < b[1] + b[3])
  }
  private text(s: string, x: number, y: number, ink: string, halo = 3) {
    const c = this.c
    c.lineWidth = halo
    c.strokeStyle = alpha(pen.halo, 0.84)
    c.strokeText(s, x, y)
    c.fillStyle = ink
    c.fillText(s, x, y)
  }

  draw() {
    const { g, c } = this
    const r = devicePixelRatio || 1
    c.setTransform(r, 0, 0, r, 0, 0)
    c.clearRect(0, 0, g.width, g.height)
    c.lineJoin = 'round'
    c.textBaseline = 'middle'
    this.taken = [...this.covered()]
    const hoop = g.ringed && g.project(vec(g.ringed.lat, g.ringed.lon))
    if (hoop) { const { r } = g.ringed!; this.taken.push([hoop[0] - r, hoop[1] - r, 2 * r, 2 * r]) } // no lettering under the ring
    const alt = g.view.alt
    this.petals(alt)
    this.bezel(alt)

    const pick = g.chosen ? g.events.findIndex((e) => e.id === g.chosen) : -1
    if (pick >= 0) this.bracket(g.events[pick], g.unit(pick))
    for (const id of g.ends) {
      const i = id === g.chosen ? -1 : g.events.findIndex((e) => e.id === id)
      if (i >= 0) this.end(g.events[i], g.unit(i))
    }
    if (g.show.flights && g.live) this.plane()
    this.donuts = []
    if (g.show.grids && g.live) this.grids(alt)
    this.cities(alt)
    if (g.show.sats) this.stations()
    if (g.show.labels) {
      if (g.show.harbours) this.straits(alt)
      if (g.show.exchanges && g.live) this.exchanges()
      if (g.show.flights && g.live && alt < 0.17) this.blocks(alt)
      if (g.show.ships && g.live && alt < 0.09) this.ships(alt)
      this.events(alt)
      if (g.show.sats && g.live) this.pads()
      if (g.show.airports && g.live) this.airports(alt)
      if (g.show.harbours && alt < 0.7) this.harbours(alt)
      this.countries(alt)
      if (g.show.plates) this.plates(alt)
    }
    if (g.show.isobars && g.live) this.pressure()
    if (alt < 1.2) this.scale()
    if (g.show.sats && g.pickedSat >= 0) this.satellite()
    if (g.ringed) this.ring(vec(g.ringed.lat, g.ringed.lon), pen.cyan, g.ringed.r)
    if (g.goal && g.live) this.bound(g.goal)
    const h = g.hovered
    if (h?.type === 'event' && h.ev.id !== g.chosen) this.ring(vec(h.ev.lat, h.ev.lon), pen.cyan)
    else if (h?.type === 'port') this.ring(vec(g.metar!.lat[h.i], g.metar!.lon[h.i]), pen.cyan, 9)
    else if (h?.type === 'buoy') this.ring(vec(g.buoys!.lat[h.i], g.buoys!.lon[h.i]), pen.cyan, 11)
    else if (h?.type === 'gauge') this.ring(vec(h.gauge.lat, h.gauge.lon), pen.cyan, 9)
    else if (h?.type === 'peak') this.ring(vec(h.peak.lat, h.peak.lon), pen.cyan, 9)
    else if (h?.type === 'pad') this.ring(vec(h.launch.lat, h.launch.lon), pen.cyan, 11)
    else if (h?.type === 'sigmet') this.area(h.sigmet)
    else if (h?.type === 'plane') { const i = g.fleet?.hex.indexOf(h.hex) ?? -1; if (i >= 0 && h.hex !== g.pickedPlane) this.ring(vec(...g.planeAt(i)), pen.cyan, 12) }
    else if (h?.type === 'ship') { const i = g.hulls?.id.indexOf(h.id) ?? -1; if (i >= 0) this.ring(vec(...g.shipAt(i)), pen.cyan, 12) }
    else if (h?.type === 'wxship') this.ring(vec(g.wxships!.lat[h.i], g.wxships!.lon[h.i]), pen.cyan, 10)
    else if (h?.type === 'harbour') this.ring(vec(g.harbours!.lat[h.i], g.harbours!.lon[h.i]), pen.cyan, 6 + Math.sqrt(g.harbours!.year[h.i]) * 0.05)
    else if (h?.type === 'works') this.ring(vec(g.works!.lat[h.i], g.works!.lon[h.i]), pen.cyan, 9)
    else if (h?.type === 'site') this.ring(vec(h.site.lat, h.site.lon), pen.cyan, 10)
    else if (h?.type === 'strait') this.ring(vec(h.strait.lat, h.strait.lon), pen.cyan, 12)
    else if (h?.type === 'exchange') this.ring(vec(h.exchange.lat, h.exchange.lon), pen.cyan, 9)
    else if (h?.type === 'grid') { const d = this.donuts.find((x) => x.grid.id === h.grid.id); if (d) { c.strokeStyle = pen.cyan; c.lineWidth = 1.5; c.beginPath(); c.arc(d.x, d.y, d.r + 4, 0, 7); c.stroke() } }
  }

  /** Where the chosen ship is bound for. Nobody knows her way there, so none is drawn. */
  private bound(goal: { lat: number; lon: number; name: string }) {
    const { g, c } = this, s = g.project(vec(goal.lat, goal.lon))
    if (!s) return
    c.strokeStyle = pen.magenta
    c.lineWidth = 1.5
    c.setLineDash([3, 3])
    c.beginPath()
    c.arc(s[0], s[1], 8, 0, 7)
    c.stroke()
    c.setLineDash([])
    c.textAlign = 'left'
    c.font = `700 11px ${FONT}`
    this.label(goal.name, s, pen.magenta, 13)
  }

  /** Rose petals adrift in space around the planet, never in front of it. */
  private petals(alt: number) {
    this.adrift = false
    if (pen.globe.extra !== 'petals') return
    const { g, c } = this, t = calm.matches ? 0 : performance.now() / 1000
    const cx = g.width / 2, cy = g.height / 2, limb = (Math.tan(Math.asin(1 / (1 + alt))) / Math.tan(15 * RAD)) * cy
    if (limb > Math.hypot(cx, cy)) return
    const W = g.width + 60, H = g.height + 60
    for (let i = 0; i < 26; i++) {
      const x = ((((i * 0.618 + 0.07) % 1) * W + Math.sin(t * 0.3 + i * 1.7) * 16 + t * (1.5 + (i % 3))) % W) - 30
      const y = ((((i * 0.414 + 0.13) % 1) * H + t * (4 + (i % 5) * 1.8)) % H) - 30
      const room = Math.hypot(x - cx, y - cy) - limb - 34
      if (room < 0) continue
      const s = 4 + (i % 4) * 1.7
      c.save()
      c.translate(x, y)
      c.rotate(i * 2.4 + t * (0.14 + (i % 4) * 0.05) * (i % 2 ? 1 : -1))
      c.scale(s, s * (0.62 + 0.38 * Math.abs(Math.cos(t * 0.35 + i)))) // turning over as it falls
      c.globalAlpha = Math.min(1, room / 26) * (pen.dark ? 0.5 : 0.62)
      c.fillStyle = mix(pen.trim, i % 3 ? pen.globe.land[1] : pen.redB, 0.32)
      c.beginPath()
      c.moveTo(0, -0.8)
      c.bezierCurveTo(0.5, -1.12, 1.3, -0.5, 0.86, 0.32)
      c.bezierCurveTo(0.6, 0.78, 0.24, 1.02, 0, 1.2)
      c.bezierCurveTo(-0.24, 1.02, -0.6, 0.78, -0.86, 0.32)
      c.bezierCurveTo(-1.3, -0.5, -0.5, -1.12, 0, -0.8)
      c.fill()
      c.restore()
      this.adrift = !calm.matches
    }
  }

  /** A warning area under the pointer, drawn whole and named. */
  private area(m: { haz: string; area: [number, number][] }) {
    const { g, c } = this
    const pts = m.area.map(([lo, la]) => g.project(vec(la, lo)))
    if (pts.some((p) => !p)) return
    c.beginPath()
    pts.forEach((p, i) => (i ? c.lineTo(p![0], p![1]) : c.moveTo(p![0], p![1])))
    c.closePath()
    c.fillStyle = alpha(pen.amber, 0.1)
    c.fill()
    c.strokeStyle = pen.amber
    c.lineWidth = 1.4
    c.stroke()
    c.font = `700 11px ${FONT}`
    c.textAlign = 'center'
    this.text(hazard(m.haz), pts.reduce((a, p) => a + p![0], 0) / pts.length, Math.min(...pts.map((p) => p![1])) - 9, pen.amber)
  }

  private ring(p: V3, ink: string, size = 15) {
    const s = this.g.project(p)
    if (!s) return
    this.c.strokeStyle = ink
    this.c.lineWidth = 1.5
    this.c.beginPath()
    this.c.arc(s[0], s[1], size, 0, 7)
    this.c.stroke()
  }

  /** One end of the chosen link. Both look alike: neither is marked as a cause. */
  private end(e: Ev, p: V3) {
    const s = this.g.project(p)
    if (!s) return
    this.ring(p, pen.magenta)
    this.taken.push([s[0] - 14, s[1] - 14, 28, 28])
    this.c.font = `700 12px ${FONT}`
    this.c.textAlign = 'left'
    this.label(clip(e.title, 44), s, pen.ink, 22)
  }

  /** Letters a point where there is room: right of it, left, above or below. The gap leaves space for the ring that the point gets when it is chosen. */
  private label(words: string, [x, y]: readonly number[], ink: string, gap = 14): boolean {
    const w = this.c.measureText(words).width
    for (const [dx, dy] of [[gap, 0], [-gap - w, 0], [-w / 2, -gap - 3], [-w / 2, gap + 3]]) {
      const box: Box = [x + dx - 3, y + dy - 7, w + 6, 14]
      if (!this.free(box)) continue
      this.taken.push(box)
      this.text(words, x + dx, y + dy, ink)
      return true
    }
    return false
  }

  private bracket(e: Ev, p: V3) {
    const s = this.g.project(p)
    if (!s) return
    const c = this.c
    const [x, y] = s
    const h = 19, l = 7
    c.strokeStyle = pen.cyan
    c.lineWidth = 1.6
    c.beginPath()
    for (const [sx, sy] of [[-1, -1], [1, -1], [1, 1], [-1, 1]]) {
      c.moveTo(x + sx * h, y + sy * (h - l))
      c.lineTo(x + sx * h, y + sy * h)
      c.lineTo(x + sx * (h - l), y + sy * h)
    }
    c.stroke()
    this.taken.push([x - h, y - h, h * 2, h * 2])
    c.font = `700 12px ${FONT}`
    c.textAlign = 'left'
    const lines = [clip(e.title, 44), [measure(e), coords(e.lat, e.lon)].filter(Boolean).join('  ')]
    const w = Math.max(...lines.map((t) => c.measureText(t).width)) + 4
    const left = x + h + 10 + w > this.g.width
    const tx = left ? x - h - 10 - w : x + h + 10
    this.taken.push([tx - 4, y - 16, w + 8, 34])
    this.text(lines[0], tx, y - 7, pen.level[Math.max(1, this.g.levelOf(e))])
    c.font = `11px ${NUM}`
    this.text(lines[1], tx, y + 9, pen.ink)
  }

  private events(alt: number) {
    const { g, c } = this
    const most = alt > 2 ? 9 : 16
    let n = 0
    c.font = `11px ${FONT}`
    c.textAlign = 'left'
    for (let i = g.events.length - 1; i >= 0 && n < most; i--) {
      const e = g.events[i]
      const level = g.levelOf(e)
      const enough = level >= 2 || (alt < 0.8 && level === 1) || (e.kind === 'quake' && (e.mag ?? 0) >= 5.5)
      if (!enough) {
        if (e.level < 1) break
        continue
      }
      if (e.id === g.chosen || g.ends.includes(e.id) || !g.shown(e) || !g.scopeOf(e) || e.kind === 'news') continue
      const s = g.project(g.unit(i))
      if (!s || s[0] < 0 || s[1] < 0 || s[0] > g.width || s[1] > g.height) continue
      if (this.label(clip(tag(e), 34), s, pen.level[Math.max(1, level)])) n++
    }
  }

  /**
   * A ring around the planet, bright where the edge lies in daylight. Its
   * marks stand where every tenth parallel meets the horizon.
   */
  private bezel(alt: number) {
    const { g, c } = this
    const dist = 1 + alt, cx = g.width / 2, cy = g.height / 2
    const limb = (Math.tan(Math.asin(1 / dist)) / Math.tan(15 * RAD)) * cy
    const R = limb + 9, room = Math.min(cx, cy) - R
    if (room < 8) return
    const { lat, lon } = g.view, d = Math.acos(1 / dist) // from the middle of the view to the horizon
    const sunAt = subsolar(g.time), sun = vec(...sunAt)
    c.lineWidth = 1
    for (let i = 0; i < 120; i++) {
      const lit = dot(vec(...travel(lat, lon, i * 3 + 1.5, d * EARTH_KM)), sun)
      c.strokeStyle = lit > 0 ? alpha(pen.trim, 0.8) : alpha(pen.shade, 0.6)
      c.beginPath()
      c.arc(cx, cy, R, (i * 3 - 90) * RAD, (i * 3 - 87.4) * RAD)
      c.stroke()
    }
    c.font = `9.5px ${NUM}`
    c.textAlign = 'center'
    for (let la = -80; la <= 80; la += 10) {
      const k = (Math.sin(la * RAD) - Math.sin(lat * RAD) * Math.cos(d)) / (Math.cos(lat * RAD) * Math.sin(d))
      if (Math.abs(k) > 1) continue
      const major = la % 30 === 0
      for (const side of [1, -1]) {
        const b = side * Math.acos(k), x = Math.sin(b), y = -Math.cos(b)
        c.strokeStyle = major ? alpha(pen.dim, 0.8) : alpha(pen.faint, 0.6)
        c.beginPath()
        c.moveTo(cx + x * R, cy + y * R)
        c.lineTo(cx + x * (R + (major ? 6 : 3)), cy + y * (R + (major ? 6 : 3)))
        c.stroke()
        if (major && room > 22) this.text(la ? `${Math.abs(la)}${la > 0 ? 'N' : 'S'}` : '0', cx + x * (R + 16), cy + y * (R + 14), alpha(pen.dim, 0.85), 2)
      }
    }
    // Where the sun is, seen from above.
    const b = bearing(lat, lon, ...sunAt) * RAD, x = cx + Math.sin(b) * R, y = cy - Math.cos(b) * R
    c.fillStyle = pen.sun
    c.beginPath()
    c.arc(x, y, 3.4, 0, 7)
    c.fill()
    c.strokeStyle = pen.sun
    c.beginPath()
    for (let i = 0; i < 8; i++) {
      const a = (i * Math.PI) / 4
      c.moveTo(x + Math.cos(a) * 5.4, y + Math.sin(a) * 5.4)
      c.lineTo(x + Math.cos(a) * 7.6, y + Math.sin(a) * 7.6)
    }
    c.stroke()
  }

  /** How long a distance is in the middle of the view. */
  private scale() {
    const { g, c } = this
    const px = 1 / (g.perPixel * RAD * EARTH_KM) // for one km
    const km = [5000, 2000, 1000, 500, 200, 100, 50, 20, 10, 5, 2, 1].find((k) => k * px < 110)
    if (!km) return
    const w = km * px, x = g.width - 12, y = g.height - 43
    if (!this.free([x - w, y - 14, w, 18])) return
    c.strokeStyle = alpha(pen.ink, 0.8)
    c.lineWidth = 1
    c.beginPath()
    c.moveTo(x - w, y - 4)
    c.lineTo(x - w, y)
    c.lineTo(x, y)
    c.lineTo(x, y - 4)
    c.stroke()
    c.font = `10px ${NUM}`
    c.textAlign = 'center'
    this.text(`${num(km)} km`, x - w / 2, y - 7, alpha(pen.ink, 0.9))
  }

  /** Upcoming rocket launches, by the time left. */
  private pads() {
    const { g, c } = this
    c.font = `10.5px ${FONT}`
    c.textAlign = 'left'
    for (const l of g.launches.slice(0, 5)) {
      const s = g.project(vec(l.lat, l.lon))
      if (s) this.label(`${clip(l.rocket, 22)}  ${countdown(l, g.time)}`, s, pen.magenta, 15)
    }
  }

  /** Codes and measurements beside airports, once there is room for them. */
  private airports(alt: number) {
    const { g, c } = this
    const m = g.metar
    if (!m || alt > 0.42) return
    c.font = `10px ${CODE}`
    c.textAlign = 'left'
    let n = 0
    const first = (i: number) => (g.ports[m.id[i]]?.[1] ? 0 : 1)
    const near = m.id.map((_, i) => i).filter((i) => Math.abs(m.lat[i] - g.view.lat) < alt * 75).sort((a, b) => first(a) - first(b))
    for (const i of near) {
      const s = g.project(vec(m.lat[i], m.lon[i]))
      if (!s || s[0] < 0 || s[1] < 0 || s[0] > g.width || s[1] > g.height) continue
      const more = alt < 0.24 ? [m.temp[i] === null ? '' : `${num(m.temp[i])}°`, m.spd[i] ? `${num(m.spd[i])}kt` : ''].filter(Boolean).join(' ') : ''
      if (this.label(`${g.ports[m.id[i]]?.[1] || m.id[i]}${more ? ' ' + more : ''}`, s, alpha(pen.ink, 0.82), 13) && ++n > 90) return
    }
  }

  private plates(alt: number) {
    const { g, c } = this
    if (alt < 0.35) return
    c.font = `italic 10.5px ${FONT}`
    c.textAlign = 'center'
    for (const [name, lat, lon] of PLATES) {
      const s = g.project(vec(lat, lon))
      if (!s) continue
      const w = c.measureText(name).width, box: Box = [s[0] - w / 2 - 3, s[1] - 7, w + 6, 14]
      if (!this.free(box)) continue
      this.taken.push(box)
      this.text(name, s[0], s[1], alpha(pen.rock, 0.85))
    }
  }

  private satellite() {
    const { g, c } = this
    const i = g.pickedSat, p = g.sats.where(i, g.time), at = g.sats.below(i, g.time)
    const s = p && g.project(p, 1.000001)
    if (!s || !at) return
    c.strokeStyle = pen.cyan
    c.lineWidth = 1.4
    c.beginPath()
    c.arc(s[0], s[1], 8, 0, 7)
    c.stroke()
    c.textAlign = 'left'
    c.font = `700 11.5px ${FONT}`
    this.text(g.sats.list[i].name, s[0] + 13, s[1] - 6, pen.cyan)
    c.font = `10.5px ${NUM}`
    this.text(`${num(at[2])} km up, ${span(g.sats.lap(i))} an orbit`, s[0] + 13, s[1] + 8, pen.ink)
  }

  private countries(alt: number) {
    const { g, c } = this
    if (alt < 0.12) return
    c.textAlign = 'center'
    // The closer, the smaller the countries that get their name.
    const most = alt > 2.2 ? 0 : alt > 1.3 ? 2 : alt > 0.8 ? 3 : alt > 0.45 ? 4 : 9
    for (const t of Hud.lands) {
      if (t.rank > most && t.iso !== Hud.focus) continue
      const s = g.project(t.at)
      if (!s) continue
      const on = t.iso === Hud.focus
      c.font = `${on ? 700 : 400} ${alt > 2.4 ? 11 : 12}px ${FONT}`
      const w = c.measureText(t.name).width
      const box: Box = [s[0] - w / 2 - 3, s[1] - 7, w + 6, 14]
      if (!this.free(box)) continue
      this.taken.push(box)
      this.text(t.name, s[0], s[1], on ? pen.cyan : alpha(pen.dim, t.rank ? 0.72 : 0.9))
    }
  }

  private cities(alt: number) {
    const { g, c } = this
    this.dots = []
    const reach = alt < 0.55 ? 144 : 0
    c.font = `11px ${FONT}`
    c.textAlign = 'left'
    for (const x of g.cities) {
      if (x.iso3 !== Hud.focus && !reach) continue
      const s = g.project(vec(x.lat, x.lon))
      if (!s || s[0] < 0 || s[1] < 0 || s[0] > g.width || s[1] > g.height) continue
      this.dots.push(x)
      c.fillStyle = alpha(pen.halo, 0.92)
      c.strokeStyle = pen.cyan
      c.lineWidth = 1.2
      c.beginPath()
      if (x.capital) c.rect(s[0] - 3, s[1] - 3, 6, 6)
      else c.arc(s[0], s[1], 2.6, 0, 7)
      c.fill()
      c.stroke()
      if (!g.show.labels || alt > 1.15) continue
      const w = c.measureText(x.name).width
      const box: Box = [s[0] + 7, s[1] - 7, w + 4, 14]
      if (!this.free(box)) continue
      this.taken.push(box)
      this.text(x.name, s[0] + 8, s[1], alpha(pen.cyan, 0.88))
    }
  }

  private pressure() {
    const { g, c } = this
    c.textAlign = 'center'
    for (const p of g.peaks) {
      const s = g.project(vec(p.lat, p.lon))
      if (!s) continue
      const box: Box = [s[0] - 14, s[1] - 14, 28, 28]
      if (!this.free(box)) continue
      this.taken.push(box)
      c.font = `700 15px ${FONT}`
      this.text(p.high ? 'H' : 'L', s[0], s[1] - 5, pen.isobar)
      c.font = `10px ${NUM}`
      this.text(p.p.toFixed(0), s[0], s[1] + 9, alpha(pen.isobar, 0.85))
    }
  }

  private stations() {
    const { g, c } = this
    c.font = `11px ${FONT}`
    c.textAlign = 'left'
    g.sats.each((p, i) => {
      if (!crewed(g.sats.list[i].name)) return
      const s = g.project(p, 1.000001)
      const eye = vec(g.view.lat, g.view.lon)
      if (!s || p[0] * eye[0] + p[1] * eye[1] + p[2] * eye[2] < 0.35 || i === g.pickedSat) return
      const name = g.sats.list[i].name.startsWith('ISS') ? 'International Space Station' : 'Tiangong'
      this.taken.push([s[0] - 6, s[1] - 8, c.measureText(name).width + 18, 16])
      this.text(name, s[0] + 9, s[1], pen.ink)
    })
  }

  /** The chosen aircraft, and the airports at both ends of its way. */
  private plane() {
    const { g, c } = this, f = g.fleet, r = g.route
    c.textAlign = 'left'
    for (const [end, ink] of [[r?.from, pen.ink], [r?.to, pen.magenta]] as const) {
      const s = end && g.project(vec(end.lat, end.lon))
      if (!s) continue
      c.strokeStyle = ink
      c.lineWidth = 1.5
      c.beginPath()
      c.arc(s[0], s[1], 4.5, 0, 7)
      c.stroke()
      c.font = `700 11px ${FONT}`
      this.label(end.name, s, ink, 10)
    }
    const i = g.pickedPlane && f ? f.hex.indexOf(g.pickedPlane) : -1
    const at = i >= 0 ? g.planeAt(i) : r?.at
    const s = g.pickedPlane && at && g.project(vec(...at))
    if (!s) return
    if (i < 0) return void this.ring(vec(...at), pen.cyan, 9)
    this.taken.push([s[0] - 14, s[1] - 14, 28, 28])
    this.block(s, f!.call[i] || f!.reg[i] || 'No call sign', this.level(i), [code(f!.ports[f!.org[i]], ''), code(f!.ports[f!.dst[i]], '')].filter(Boolean).join(' to ') || f!.type[i] || f!.from[i], true)
  }
  private level(i: number) {
    const f = this.g.fleet!
    return pace(f, i, f.vs[i] > 1.5 ? ' ↑' : f.vs[i] < -1.5 ? ' ↓' : '').join('  ')
  }
  /** Three short lines beside an aircraft or ship, tied to it as on a radar screen. */
  private block([x, y]: readonly number[], a: string, b: string, d: string, on = false): boolean {
    const { c } = this
    c.font = `${on ? 700 : 400} ${on ? 12 : 10.5}px ${CODE}`
    const wa = c.measureText(a).width
    c.font = `${on ? 11 : 9.5}px ${NUM}`
    const step = on ? 14 : 11.5, w = Math.max(wa, c.measureText(b).width, c.measureText(d).width) + 6, n = d ? 3 : 2, h = n * step + 2
    for (const [dx, dy] of [[17, -h - 3], [17, 5], [-17 - w, -h - 3], [-17 - w, 5]]) {
      const box: Box = [x + dx - 2, y + dy, w, h]
      if (!this.free(box)) continue
      this.taken.push(box)
      c.strokeStyle = alpha(on ? pen.cyan : pen.dim, 0.7)
      c.lineWidth = 1
      c.beginPath()
      c.moveTo(x + Math.sign(dx) * 8, y + Math.sign(dy + 1) * 5)
      c.lineTo(dx > 0 ? x + dx - 4 : x + dx + w, y + dy + (dy < 0 ? h - 5 : 6))
      c.stroke()
      const top = y + dy + step / 2 + 1
      c.font = `${on ? 700 : 400} ${on ? 12 : 10.5}px ${CODE}`
      this.text(a, x + dx, top, on ? pen.cyan : pen.ink)
      c.font = `${on ? 11 : 9.5}px ${NUM}`
      this.text(b, x + dx, top + step, on ? pen.ink : pen.title)
      if (d) this.text(d, x + dx, top + step * 2, on ? pen.title : pen.dim)
      return true
    }
    return false
  }
  /** What is within the window, from the middle of the view outwards. */
  private around(n: number, lat: number[], lon: number[], at: (i: number) => [number, number], alt: number): [number, [number, number]][] {
    const { g } = this, reach = alt * 40 + 1.6, slant = Math.max(0.2, Math.cos(g.view.lat * RAD))
    const out: [number, [number, number], number][] = []
    for (let i = 0; i < n; i++) {
      if (Math.abs(lat[i] - g.view.lat) > reach || (Math.abs(lon[i] - g.view.lon) % 360) * slant > reach * 1.8) continue
      const s = g.project(vec(...at(i)))
      if (s && s[0] > 0 && s[1] > 0 && s[0] < g.width && s[1] < g.height) out.push([i, s, Math.hypot(s[0] - g.width / 2, s[1] - g.height / 2)])
    }
    return out.sort((a, b) => a[2] - b[2]).map(([i, s]) => [i, s])
  }
  /** Close to the ground every aircraft gets its data block. */
  private blocks(alt: number) {
    const { g, c } = this, f = g.fleet
    if (!f) return
    c.textAlign = 'left'
    let n = 0
    for (const [i, s] of this.around(f.lat.length, f.lat, f.lon, (k) => g.planeAt(k), alt)) {
      if (f.hex[i] === g.pickedPlane) continue
      if (this.block(s, f.call[i] || f.reg[i] || f.type[i] || '?', this.level(i), [code(f.ports[f.org[i]], ''), code(f.ports[f.dst[i]], '')].filter(Boolean).join(' to ')) && ++n > 44) return
    }
  }
  private ships(alt: number) {
    const { g, c } = this, l = g.hulls
    if (!l) return
    c.textAlign = 'left'
    let n = 0
    for (const [i, s] of this.around(l.id.length, l.lat, l.lon, (k) => g.shipAt(k), alt)) {
      const on = l.id[i] === g.pickedShip
      c.font = `${on ? 700 : 400} 10px ${FONT}`
      if (l.name[i] && this.label(clip(l.name[i], 24), s, on ? pen.cyan : alpha(pen.ink, 0.86), 16) && ++n > 60) return
    }
  }

  /** What makes electricity, as a ring that grows with how much is used. */
  private grids(alt: number) {
    const { g, c } = this
    const k = Math.max(0.72, Math.min(1.35, 1.35 - alt * 0.17)), inks = SOURCES.map((s) => s.ink)
    c.textAlign = 'left'
    c.lineCap = 'butt'
    for (const x of g.power) {
      const at = PLACE[x.id], s = at && g.project(vec(...at))
      if (!s) continue
      const r = (6 + Math.sqrt(size(x) / 1000) * 1.7) * k, w = r * 0.5
      c.fillStyle = alpha(pen.halo, 0.82)
      c.beginPath()
      c.arc(s[0], s[1], r + 2, 0, 7)
      c.fill()
      const mix = complete(x) ? parts(x) : [size(x)], sum = mix.reduce((a, b) => a + b, 0) || 1
      c.lineWidth = w
      let a = -Math.PI / 2
      mix.forEach((v, i) => {
        const d = (v / sum) * 2 * Math.PI, gap = mix.length > 1 ? Math.min(d * 0.3, 1.1 / r) : 0
        if (d > 0) {
          c.strokeStyle = mix.length > 1 ? inks[i] : pen.off
          c.beginPath()
          c.arc(s[0], s[1], r - w / 2, a + gap / 2, a + d - gap / 2)
          c.stroke()
        }
        a += d
      })
      this.taken.push([s[0] - r - 1, s[1] - r - 1, r * 2 + 2, r * 2 + 2])
      this.donuts.push({ grid: x, x: s[0], y: s[1], r })
    }
    if (!g.show.labels) return
    for (const d of this.donuts) {
      c.font = `10.5px ${FONT}`
      const gw = size(d.grid) / 1000
      this.label(`${d.grid.name}  ${num(gw, gw < 9.95 ? 1 : 0)} GW`, [d.x, d.y], pen.ink, d.r + 6)
    }
  }

  private straits(alt: number) {
    const { g, c } = this
    c.textAlign = 'left'
    for (const x of g.straits) {
      const s = g.project(vec(x.lat, x.lon)), k = against(x)
      if (!s || (alt > 1.6 && x.usual < 40 && k > 0.5)) continue
      c.font = `10.5px ${FONT}`
      const day = lately(x.n)
      this.label(`${x.name.replace(/ ?\bStrait( of)?\b ?/, '')}  ${num(day, day < 20 ? 1 : 0)} a day${Math.abs(k - 1) >= 0.2 ? `, ${change((k - 1) * 100, 0)}` : ''}`, s, empty(x) ? pen.amber : pen.ink, 17)
    }
  }
  /** The largest ports by name, more of them the closer one looks. */
  private harbours(alt: number) {
    const { g, c } = this, p = g.harbours
    if (!p) return
    c.textAlign = 'left'
    c.font = `10px ${FONT}`
    const least = alt > 0.4 ? 9000 : alt > 0.2 ? 2500 : 0
    let n = 0
    for (const [i, s] of this.around(p.id.length, p.lat, p.lon, (k) => [p.lat[k], p.lon[k]], alt).sort((a, b) => p.year[b[0]] - p.year[a[0]]))
      if (p.year[i] >= least && this.label(p.name[i], s, alpha(pen.title, 0.95), 12 + Math.sqrt(p.year[i]) * 0.05) && ++n > 50) return
  }
  private exchanges() {
    const { g, c } = this
    c.textAlign = 'left'
    const list = g.exchanges.map((x) => ({ x, on: trading(x, g.time).open })).sort((a, b) => Number(b.on) - Number(a.on))
    for (const { x, on } of list) {
      const s = g.project(vec(x.lat, x.lon))
      c.font = `${on ? 700 : 400} 10.5px ${FONT}`
      if (s) this.label(x.city, s, on ? pen.green : pen.dim, 13)
    }
  }
}

/** The larger plates, each lettered where there is room. */
const PLATES: [name: string, lat: number, lon: number][] = [
  ['Pacific Plate', 5, -155], ['North American Plate', 52, -88], ['South American Plate', -20, -38], ['African Plate', -12, 2], ['Eurasian Plate', 58, 72], ['Antarctic Plate', -68, 85], ['Australian Plate', -32, 101],
  ['Indian Plate', 5, 82], ['Nazca Plate', -18, -92], ['Cocos Plate', 9, -96], ['Philippine Sea Plate', 19, 133], ['Arabian Plate', 24, 46], ['Caribbean Plate', 15, -74], ['Scotia Plate', -57, -47], ['Somali Plate', -14, 55], ['Juan de Fuca Plate', 46, -128],
]

const clip = (s: string, n: number) => (s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s)

/** The shortest useful name for an event on the map. */
function tag(e: Ev): string {
  switch (e.kind) {
    case 'quake': return `M ${(e.mag ?? 0).toFixed(1)}`
    case 'air': return `${measure(e)}  ${e.title.replace(/^Unhealthy air, /, '')}`
    case 'storm': return e.title.replace(/^(Tropical (Cyclone|Storm|Depression)|Typhoon|Hurricane) /, '')
    case 'outage': return `Internet, ${e.title.replace(/^Internet disruption, /, '')}`
    case 'volcano': return e.title.replace(/ volcano\b.*$/, '')
    // The map shows where it is. What it does not show is how large.
    case 'fire': return /^(Fire cluster|Wildfire)(,| in) /.test(e.title) ? `Fire  ${measure(e)}` : e.title.replace(/^Wildfire /, '')
    default: return e.title
  }
}
