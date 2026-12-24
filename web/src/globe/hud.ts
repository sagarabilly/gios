import type { City, Ev, Theatre } from '../lib/types'
import { coords, measure, num, span } from '../lib/fmt'
import { cover, type Box } from '../lib/cover'
import { vec, type V3 } from '../lib/sphere'
import { alpha, CYAN, DIM, INK, LEVEL_INK, MAGENTA } from '../lib/theme'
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
  static theatres: Theatre[] = []
  static focus: string | null = null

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
    c.strokeStyle = 'rgba(4,8,12,0.82)'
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
    const alt = g.view.alt

    const pick = g.chosen ? g.events.findIndex((e) => e.id === g.chosen) : -1
    if (pick >= 0) this.bracket(g.events[pick], g.unit(pick))
    for (const id of g.ends) {
      const i = id === g.chosen ? -1 : g.events.findIndex((e) => e.id === id)
      if (i >= 0) this.end(g.events[i], g.unit(i))
    }
    this.cities(alt)
    if (g.show.labels) {
      this.events(alt)
      this.countries(alt)
    }
    if (g.show.isobars && g.live) this.pressure()
    if (g.show.sats) this.stations()
    if (g.pickedPlane >= 0 && g.fleet && g.show.flights) this.plane()
    if (g.hovered?.type === 'event' && g.hovered.ev.id !== g.chosen) this.ring(vec(g.hovered.ev.lat, g.hovered.ev.lon), CYAN)
  }

  private ring(p: V3, ink: string) {
    const s = this.g.project(p)
    if (!s) return
    this.c.strokeStyle = ink
    this.c.lineWidth = 1.5
    this.c.beginPath()
    this.c.arc(s[0], s[1], 15, 0, 7)
    this.c.stroke()
  }

  /** One end of the chosen link. Both look alike: neither is marked as a cause. */
  private end(e: Ev, p: V3) {
    const s = this.g.project(p)
    if (!s) return
    this.ring(p, MAGENTA)
    this.taken.push([s[0] - 14, s[1] - 14, 28, 28])
    this.c.font = `700 12px ${FONT}`
    this.c.textAlign = 'left'
    this.label(clip(e.title, 44), s, INK, 22)
  }

  /** Letters a point where there is room: right of it, left, above or below. */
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
    c.strokeStyle = CYAN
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
    this.text(lines[0], tx, y - 7, LEVEL_INK[Math.max(1, this.g.levelOf(e))])
    c.font = `11px ${NUM}`
    this.text(lines[1], tx, y + 9, INK)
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
      if (this.label(clip(tag(e), 34), s, LEVEL_INK[Math.max(1, level)])) n++
    }
  }

  private countries(alt: number) {
    const { g, c } = this
    if (alt < 0.25) return
    c.textAlign = 'center'
    for (const t of Hud.theatres) {
      const s = g.project(vec(t.lat, t.lon))
      if (!s) continue
      const on = t.iso3 === Hud.focus
      c.font = `${on ? 700 : 400} ${alt > 2.4 ? 11 : 12}px ${FONT}`
      const w = c.measureText(t.short).width
      const box: Box = [s[0] - w / 2 - 3, s[1] - 7, w + 6, 14]
      if (!this.free(box)) continue
      this.taken.push(box)
      this.text(t.short, s[0], s[1], on ? CYAN : alpha(DIM, 0.85))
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
      c.fillStyle = 'rgba(4,8,12,0.9)'
      c.strokeStyle = CYAN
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
      this.text(x.name, s[0] + 8, s[1], alpha(CYAN, 0.88))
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
      this.text(p.high ? 'H' : 'L', s[0], s[1] - 5, '#e2c4ee')
      c.font = `10px ${NUM}`
      this.text(p.p.toFixed(0), s[0], s[1] + 9, alpha('#e2c4ee', 0.85))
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
      if (!s || p[0] * eye[0] + p[1] * eye[1] + p[2] * eye[2] < 0.35) return
      this.text(g.sats.list[i].name.startsWith('ISS') ? 'International Space Station' : 'Tiangong', s[0] + 9, s[1], INK)
    })
  }

  private plane() {
    const { g, c } = this
    const i = g.pickedPlane, f = g.fleet!
    const p = g.planeAt(i)
    const s = g.project(vec(...p))
    if (!s) return
    c.textAlign = 'left'
    c.font = `700 12px ${CODE}`
    this.text(f.call[i] || 'No callsign', s[0] + 13, s[1] - 14, CYAN)
    c.font = `11px ${NUM}`
    this.text(`FL${String(Math.round(f.alt[i] / 30.48)).padStart(3, '0')} ${f.vs[i] > 1.5 ? '↑' : f.vs[i] < -1.5 ? '↓' : ' '} ${num(f.spd[i] * 1.944)} kt`, s[0] + 13, s[1], INK)
    this.text(`${f.from[i]}, fix ${span(Date.now() / 1000 - f.t + f.age[i])} old`, s[0] + 13, s[1] + 14, alpha(DIM, 1))
  }
}

const clip = (s: string, n: number) => (s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s)

/** The shortest useful name for an event on the map. */
function tag(e: Ev): string {
  switch (e.kind) {
    case 'quake': return `M ${(e.mag ?? 0).toFixed(1)}`
    case 'air': return `${measure(e)}  ${e.title.replace(/^Unhealthy air, /, '')}`
    case 'storm': return e.title.replace(/^(Tropical (Cyclone|Storm|Depression)|Typhoon|Hurricane) /, '')
    case 'outage': return `Internet, ${e.title.replace(/^Internet disruption, /, '')}`
    case 'volcano': case 'fire': return e.title.replace(/ volcano\b.*$/, '').replace(/^Wildfire (?!in)/, '')
    default: return e.title
  }
}
