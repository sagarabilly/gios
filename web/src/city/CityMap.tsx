import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show, untrack } from 'solid-js'
import type { Airports, City, Ev, Gauge, Metar, Peak } from '../lib/types'
import { ago, compass, coords, describeAge, eruption, measure, num, span, utc } from '../lib/fmt'
import { CATEGORY, weatherWords } from '../lib/flying'
import { cover, type Box } from '../lib/cover'
import { bearing, distance, subsolar, sunAltitude, travel } from '../lib/sphere'
import { GLYPHS } from '../lib/glyph'
import { alpha, pen, theme } from '../lib/theme'
import { activeAll, binary, chooseEvent, cityNow, data, get, kindOn, live, minLevel, now, selected, setCityMap, time } from '../state'
import { Choice, Glyph, Key } from '../ui/bits'
import { Rain, RAIN_INK, frames as askFrames, type Frame } from './rain'
import { latOf, lonOf, pxPerKm, Streets, TILE, worldX, worldY, type View } from './streets'

interface Craft { hex: string; call: string; type: string; reg: string; fl: number | null; gs: number; trk: number; vs: number; lat: number; lon: number }
/** Something that is always there: an airport with its report, a tide gauge, a volcano. */
interface Post { form: 'port' | 'gauge' | 'peak'; lat: number; lon: number; code: string; name: string; about: string; ink: string }
type Hit = { craft: Craft } | { ev: Ev } | { post: Post }
const RANGES = [5, 10, 25, 50, 100, 200] as const

/** The city as a pilot would see it: range rings, streets, traffic and hazards. */
export function CityMap(p: { c: City }) {
  let box!: HTMLDivElement, base!: HTMLCanvasElement, wet!: HTMLCanvasElement, top!: HTMLCanvasElement
  const [size, setSize] = createSignal({ w: 0, h: 0 })
  const [view, setView] = createSignal<View>({ x: 0, y: 0, zoom: 10 })
  const [drawn, setDrawn] = createSignal(0)
  const [tip, setTip] = createSignal<{ hit: Hit; x: number; y: number } | null>(null)
  const [traffic, setTraffic] = createSignal(true)
  const [craft, setCraft] = createSignal<{ t: number; ac: Craft[] } | null>(null)
  const [quiet, setQuiet] = createSignal(false)
  const trails = new Map<string, [number, number, number][]>()
  const streets = new Streets(() => setDrawn((n) => n + 1))

  // Rain radar: the newest picture, or the past two hours in a loop.
  const [radar, setRadar] = createSignal(true)
  const [shots, setShots] = createSignal<Frame[] | null>(null)
  const [step, setStep] = createSignal(-1) // which picture, or -1 for the newest
  const [loop, setLoop] = createSignal(false)
  const [came, setCame] = createSignal(0)
  const [echo, setEcho] = createSignal<ReturnType<Rain['draw']>>('loading')
  const rain = new Rain(() => setCame((n) => n + 1))
  onCleanup(() => rain.clear())
  const shot = () => { const l = shots(); return l?.length ? l[step() < 0 ? l.length - 1 : Math.min(step(), l.length - 1)] : undefined }
  createEffect(() => {
    if (!radar() || !live()) return
    let stop = false
    const ask = () => void (document.hidden || askFrames().then((l) => !stop && setShots(l), () => !stop && !shots() && setShots([])))
    ask()
    const t = setInterval(ask, 5 * 60000)
    onCleanup(() => ((stop = true), clearInterval(t)))
  })
  createEffect(() => {
    if (!loop() || !shots()?.length) return
    let held = 0
    const t = setInterval(() => {
      const l = shots()!, at = step() < 0 ? l.length - 1 : step(), next = (at + 1) % l.length
      if (at === l.length - 1 && held++ < 4) return // rest on the newest one
      const { w, h } = size()
      if (!rain.prepare(l[next], view(), w, h)) return
      held = 0
      setStep(next)
    }, 260)
    onCleanup(() => (clearInterval(t), setStep(-1)))
  })
  createEffect(() => {
    came()
    const { w, h } = size(), f = radar() && live() ? shot() : undefined
    if (!w) return
    const r = fit(wet), c = wet.getContext('2d')!
    if (f) setEcho(rain.draw(c, f, view(), w, h, r))
    else (c.setTransform(1, 0, 0, 1, 0, 0), c.clearRect(0, 0, wet.width, wet.height))
  })

  // Airports with their measured weather, tide gauges and volcanoes around the city.
  const metar = data<Metar>('metar'), ports = data<Airports>('airports'), gauges = data<Gauge[]>('gauges'), peaks = data<Peak[]>('volcanoes')
  const posts = createMemo<Post[]>(() => {
    const out: Post[] = [], m = metar(), a = ports(), t = untrack(now)
    const close = (lat: number, lon: number) => Math.abs(lat - p.c.lat) < 4 && distance(p.c.lat, p.c.lon, lat, lon) < 350
    for (let i = 0; i < (m?.id.length ?? 0); i++) {
      if (!close(m!.lat[i], m!.lon[i])) continue
      const x = a?.[m!.id[i]]
      out.push({ form: 'port', lat: m!.lat[i], lon: m!.lon[i], code: x?.[1] || m!.id[i], name: x?.[0] ?? m!.id[i], ink: CATEGORY[m!.cat[i]]?.ink ?? pen.dim,
        about: [m!.temp[i] !== null && `${num(m!.temp[i])}°C`, m!.spd[i] !== null && `wind ${num(m!.spd[i])} kt${m!.dir[i] === null || !m!.spd[i] ? '' : ` ${compass(m!.dir[i]!)}`}`, weatherWords(m!.wx[i]), CATEGORY[m!.cat[i]]?.about.toLowerCase(), `measured ${ago(m!.at[i], t)} ago`].filter(Boolean).join(', ') })
    }
    for (const g of gauges() ?? []) if (close(g.lat, g.lon) && t - g.last < 5 * 86400) out.push({ form: 'gauge', lat: g.lat, lon: g.lon, code: '', name: g.name, ink: pen.title, about: `Tide gauge, heard ${ago(g.last, t)} ago` })
    for (const v of peaks() ?? []) if (close(v.lat, v.lon)) out.push({ form: 'peak', lat: v.lat, lon: v.lon, code: v.name, name: v.name, ink: pen.rock, about: [v.type, v.elev !== null && `${num(v.elev)} m`, eruption(v.last)].filter(Boolean).join(', ') })
    return out
  })

  const half = () => Math.min(size().w, size().h) / 2 - 34
  const zoomFor = (km: number) => Math.log2((half() * 40075.017 * Math.cos((p.c.lat * Math.PI) / 180)) / (TILE * km))
  /** The ring distance that fits the window at the present zoom. */
  const range = createMemo(() => {
    const km = half() / pxPerKm(view().zoom, latOf(view().y))
    return RANGES.findLast((r) => r <= km * 1.04) ?? Math.max(0.5, +km.toPrecision(1))
  })
  const home = (km = 25) => setView({ x: worldX(p.c.lon), y: worldY(p.c.lat), zoom: zoomFor(km) })
  const put = (lat: number, lon: number): [number, number] => {
    const s = TILE * 2 ** view().zoom
    return [(worldX(lon) - view().x) * s + size().w / 2, (worldY(lat) - view().y) * s + size().h / 2]
  }

  onMount(() => {
    const o = new ResizeObserver(() => {
      const first = !size().w
      setSize({ w: box.clientWidth, h: box.clientHeight })
      if (first) home()
    })
    o.observe(box)
    onCleanup(() => o.disconnect())
  })
  createEffect(on(() => p.c.id, () => {
    trails.clear()
    setCraft(null)
    if (size().w) home()
  }, { defer: true }))

  // Aircraft positions arrive every ten seconds while this map is open.
  createEffect(() => {
    if (!traffic() || !live()) return void setCraft(null)
    const id = p.c.id
    let stop = false
    const ask = async () => {
      if (document.hidden) return
      const d = await get<{ t: number; ac: Craft[] }>(`/api/city/${id}/traffic`).catch(() => null)
      if (stop) return
      setQuiet(!d)
      if (!d) return
      for (const a of d.ac) {
        const l = trails.get(a.hex) ?? trails.set(a.hex, []).get(a.hex)!
        if (!l.length || l[l.length - 1][0] < d.t) l.push([d.t, a.lat, a.lon])
        if (l.length > 30) l.shift()
      }
      setCraft(d)
    }
    void ask()
    const t = setInterval(ask, 10000)
    onCleanup(() => ((stop = true), clearInterval(t)))
  })
  const placeOf = (a: Craft): [number, number] => travel(a.lat, a.lon, a.trk, (a.gs * 1.852 * Math.min(40, Math.max(0, Date.now() / 1000 - (craft()?.t ?? 0)))) / 3600)

  const near = createMemo(() => activeAll().filter((e) => e.geo && e.kind !== 'news' && kindOn(e.kind) && e.level >= minLevel() && distance(p.c.lat, p.c.lon, e.lat, e.lon) < 600))
  const raw = binary('fires')
  const embers = createMemo(() => {
    const b = raw()
    if (!b || !live()) return []
    const f = new Float32Array(b), w = new Uint16Array(b), out: [number, number, number][] = []
    for (let i = 0; i < Math.floor(b.byteLength / 12); i++) if (Math.abs(f[i * 3] - p.c.lat) < 4 && distance(p.c.lat, p.c.lon, f[i * 3], f[i * 3 + 1]) < 400) out.push([f[i * 3], f[i * 3 + 1], w[i * 6 + 4] / 10])
    return out
  })

  const fit = (c: HTMLCanvasElement) => {
    const r = devicePixelRatio || 1, { w, h } = size()
    if (c.width !== Math.round(w * r) || c.height !== Math.round(h * r)) (c.width = Math.round(w * r)), (c.height = Math.round(h * r))
    return r
  }
  const taken: Box[] = []
  const covered = cover(() => box)
  const free = (x: number, y: number, w: number, h: number) => {
    if (x < 4 || y < 4 || x + w > size().w - 4 || y + h > size().h - 4 || taken.some((t) => x < t[0] + t[2] && t[0] < x + w && y < t[1] + t[3] && t[1] < y + h)) return false
    taken.push([x, y, w, h])
    return true
  }
  const text = (c: CanvasRenderingContext2D, s: string, x: number, y: number, ink: string) => {
    c.lineWidth = 3
    c.strokeStyle = alpha(pen.halo, 0.86)
    c.strokeText(s, x, y)
    c.fillStyle = ink
    c.fillText(s, x, y)
  }

  let lettering: ReturnType<Streets['draw']> = []
  createEffect(() => {
    drawn()
    const { w, h } = size()
    if (!w) return
    const r = fit(base)
    lettering = streets.draw(base.getContext('2d')!, view(), w, h, r)
    dirty = true
  })

  let dirty = true
  let raf = 0
  onMount(() => {
    let last = 0
    const loop = (ms: number) => {
      raf = requestAnimationFrame(loop)
      if (!dirty && ms - last < (craft()?.ac.length ? 90 : 1000)) return
      if (!size().w) return
      last = ms
      dirty = false
      paint()
    }
    raf = requestAnimationFrame(loop)
    onCleanup(() => cancelAnimationFrame(raf))
  })
  createEffect(() => (near(), embers(), selected(), tip(), view(), size(), craft(), posts(), theme(), (dirty = true)))

  function paint() {
    const r = fit(top)
    const c = top.getContext('2d')!
    const { w, h } = size()
    c.setTransform(r, 0, 0, r, 0, 0)
    c.clearRect(0, 0, w, h)
    c.textBaseline = 'middle'
    c.lineJoin = 'round'
    taken.length = 0
    taken.push(...covered())
    const [cx, cy] = put(p.c.lat, p.c.lon)
    const k = pxPerKm(view().zoom, p.c.lat)

    // Rings and compass rose
    const R = range()
    c.strokeStyle = alpha(pen.ink, 0.3)
    c.lineWidth = 1
    c.font = '10.5px "B612"'
    for (const f of [0.25, 0.5, 0.75, 1]) {
      c.setLineDash(f === 1 ? [] : [3, 5])
      c.beginPath()
      c.arc(cx, cy, R * f * k, 0, 7)
      c.stroke()
    }
    c.setLineDash([])
    for (const f of [0.5, 1]) {
      const y = cy + R * f * k - 9
      const label = `${num(R * f, R * f < 1 ? 1 : R * f % 1 ? 1 : 0)} km`
      if (free(cx - 22, y - 8, 44, 15)) (c.textAlign = 'center'), text(c, label, cx, y, pen.dim)
    }
    for (let a = 0; a < 360; a += 10) {
      const s = Math.sin((a * Math.PI) / 180), q = -Math.cos((a * Math.PI) / 180), o = R * k
      const len = a % 30 ? 5 : 10
      c.strokeStyle = alpha(pen.ink, 0.55)
      c.beginPath()
      c.moveTo(cx + s * o, cy + q * o)
      c.lineTo(cx + s * (o + len), cy + q * (o + len))
      c.stroke()
      if (a % 30) continue
      // The four letters move inside the ring where something covers them. The numbers just give way.
      for (const out of a % 90 ? [20] : [20, -16]) {
        const x = cx + s * (o + out), y = cy + q * (o + out)
        if (!free(x - 9, y - 9, 18, 18)) continue
        c.textAlign = 'center'
        c.font = a % 90 ? '10.5px "B612"' : '700 12px "B612"'
        text(c, a % 90 ? String(a / 10) : 'NESW'[a / 90], x, y, a % 90 ? pen.dim : pen.ink)
        break
      }
    }
    const alt = sunAltitude(p.c.lat, p.c.lon, time())
    if (alt > -6) { // where the sun stands
      const [sa, so] = subsolar(time())
      const az = (bearing(p.c.lat, p.c.lon, sa, so) * Math.PI) / 180, o = R * k
      const x = cx + Math.sin(az) * o, y = cy - Math.cos(az) * o
      c.strokeStyle = c.fillStyle = pen.ink
      c.lineWidth = 1.4
      c.beginPath()
      c.arc(x, y, 5, 0, 7)
      alt > 0 ? c.fill() : c.stroke()
      for (let i = 0; i < 8; i++) (c.beginPath(), c.moveTo(x + Math.cos(i * 0.785) * 7.5, y + Math.sin(i * 0.785) * 7.5), c.lineTo(x + Math.cos(i * 0.785) * 10.5, y + Math.sin(i * 0.785) * 10.5), c.stroke())
    }

    // Fire detections
    for (const [la, lo, mw] of embers()) {
      const [x, y] = put(la, lo)
      if (x < -5 || y < -5 || x > w + 5 || y > h + 5) continue
      c.fillStyle = alpha(pen.ember, 0.35 + Math.min(0.5, mw / 60))
      c.beginPath()
      c.arc(x, y, 1.6 + Math.min(4, Math.sqrt(mw) * 0.5), 0, 7)
      c.fill()
    }
    // The city itself
    c.strokeStyle = pen.cyan
    c.lineWidth = 1.5
    c.strokeRect(cx - 4, cy - 4, 8, 8)

    // Airports, gauges and volcanoes
    for (const q of posts()) {
      const [x, y] = put(q.lat, q.lon)
      if (x < 0 || y < 0 || x > w || y > h) continue
      c.lineWidth = 1.4
      c.strokeStyle = q.ink
      c.fillStyle = alpha(pen.halo, 0.76)
      c.beginPath()
      if (q.form === 'port') c.arc(x, y, 4, 0, 7)
      else if (q.form === 'gauge') (c.moveTo(x, y - 5), c.lineTo(x + 5, y), c.lineTo(x, y + 5), c.lineTo(x - 5, y), c.closePath())
      else (c.moveTo(x, y - 5), c.lineTo(x + 5.5, y + 4.5), c.lineTo(x - 5.5, y + 4.5), c.closePath())
      c.fill()
      c.stroke()
      if (!q.code) continue
      c.font = q.form === 'port' ? '700 10.5px "B612 Mono"' : 'italic 10.5px "B612"'
      c.textAlign = 'left'
      if (free(x + 7, y - 7, c.measureText(q.code).width + 5, 14)) text(c, q.code, x + 9, y, q.form === 'port' ? pen.ink : q.ink)
    }

    // Hazards
    for (const e of [...near()].sort((a, b) => a.level - b.level)) {
      const [x, y] = put(e.lat, e.lon)
      if (x < -20 || y < -20 || x > w + 20 || y > h + 20) continue
      const ink = pen.level[e.level]
      if (e.kind === 'quake' && time() - e.t0 < 86400) {
        c.strokeStyle = alpha(ink, 0.4)
        c.beginPath()
        c.arc(x, y, 12 + ((e.mag ?? 3) - 2) * 5, 0, 7)
        c.stroke()
      }
      c.save()
      c.translate(x - 9, y - 9)
      c.scale(0.75, 0.75)
      const a = new Path2D(GLYPHS[e.kind].s), b = new Path2D(GLYPHS[e.kind].f)
      c.lineWidth = 6
      c.strokeStyle = alpha(pen.halo, 0.9)
      c.stroke(a)
      c.lineWidth = 2
      c.strokeStyle = c.fillStyle = ink
      c.stroke(a)
      c.fill(b)
      c.restore()
      if (e.id === selected()) (c.strokeStyle = pen.cyan), (c.lineWidth = 1.6), c.strokeRect(x - 14, y - 14, 28, 28)
      const s = e.kind === 'quake' ? `M ${e.mag?.toFixed(1)}` : e.level >= 1 ? e.title.slice(0, 30) : ''
      c.font = '11px "B612"'
      if (s && free(x + 13, y - 7, c.measureText(s).width + 4, 14)) (c.textAlign = 'left'), text(c, s, x + 14, y, pen.level[Math.max(1, e.level)])
    }

    // Traffic
    const list = craft()?.ac ?? []
    for (const a of list) {
      const [la, lo] = placeOf(a)
      const [x, y] = put(la, lo)
      if (x < -30 || y < -30 || x > w + 30 || y > h + 30) continue
      const trail = trails.get(a.hex) ?? []
      c.fillStyle = alpha(pen.dim, 0.75)
      for (const [, tla, tlo] of trail.slice(0, -1)) {
        const [tx, ty] = put(tla, tlo)
        c.fillRect(tx - 0.8, ty - 0.8, 1.6, 1.6)
      }
      c.save()
      c.translate(x, y)
      c.rotate((a.trk * Math.PI) / 180)
      c.beginPath() // a swept-wing silhouette, nose up
      for (const [i, q] of [[0, -8], [1.5, -4], [1.5, -1.5], [8, 3], [8, 5], [1.5, 2.6], [1.2, 6], [3.6, 8], [3.6, 9.2], [0, 8.2], [-3.6, 9.2], [-3.6, 8], [-1.2, 6], [-1.5, 2.6], [-8, 5], [-8, 3], [-1.5, -1.5], [-1.5, -4]].entries()) i ? c.lineTo(q[0], q[1]) : c.moveTo(q[0], q[1])
      c.closePath()
      c.lineWidth = 3
      c.strokeStyle = alpha(pen.halo, 0.9)
      c.stroke()
      c.fillStyle = pen.ink
      c.fill()
      c.restore()
      c.textAlign = 'left'
      const fl = a.fl === null || a.fl === undefined ? 'ground' : `${String(Math.max(0, a.fl)).padStart(3, '0')}${a.vs > 250 ? '↑' : a.vs < -250 ? '↓' : ''}`
      if (free(x + 11, y - 14, 58, 26)) {
        c.font = '700 10.5px "B612 Mono"'
        text(c, a.call || a.reg || a.hex, x + 12, y - 7, pen.ink)
        c.font = '10.5px "B612"'
        text(c, fl, x + 12, y + 5, pen.dim)
      }
    }

    // Lettering comes last and gives way to everything else.
    let n = 0
    const reported = new Set(posts().map((q) => q.code))
    for (const a of lettering) {
      if (n > 46) break
      if (a.px < 0 || a.py < 0 || a.px > w || a.py > h) continue
      if (a.kind === 'airport') {
        if (reported.has(a.text)) continue // drawn above, with its weather
        if (!free(a.px - 14, a.py - 20, 28, 26)) continue
        c.font = '700 10.5px "B612 Mono"'
        c.textAlign = 'center'
        c.strokeStyle = pen.dim
        c.lineWidth = 1.3
        c.beginPath()
        c.arc(a.px, a.py, 4.5, 0, 7)
        c.stroke()
        text(c, a.text, a.px, a.py - 13, pen.ink)
        continue
      }
      c.font = a.kind === 'city' ? '700 12.5px "B612"' : a.kind === 'town' ? '11.5px "B612"' : a.kind === 'water' ? 'italic 11px "B612"' : '10.5px "B612"'
      const tw = c.measureText(a.text).width
      if (!free(a.px - tw / 2 - 7, a.py - 10, tw + 14, 20)) continue
      c.textAlign = 'center'
      text(c, a.text, a.px, a.py, a.kind === 'city' ? pen.hull : a.kind === 'town' ? pen.dim : a.kind === 'water' ? pen.lakeInk : pen.faint)
      n++
    }
  }

  // -------------------------------------------------------------- handling
  let drag: { x: number; y: number; v: View; moved: boolean } | null = null
  const at = (e: PointerEvent | WheelEvent) => {
    const b = top.getBoundingClientRect()
    return [e.clientX - b.left, e.clientY - b.top] as const
  }
  const hit = (x: number, y: number): Hit | null => {
    let best: Hit | null = null, d = 15
    for (const a of craft()?.ac ?? []) {
      const q = put(...placeOf(a)), k = Math.hypot(q[0] - x, q[1] - y)
      if (k < d) (d = k), (best = { craft: a })
    }
    for (const e of near()) {
      const q = put(e.lat, e.lon), k = Math.hypot(q[0] - x, q[1] - y) - e.level
      if (k < d) (d = k), (best = { ev: e })
    }
    if (best) return best
    for (const q of posts()) {
      const s = put(q.lat, q.lon), k = Math.hypot(s[0] - x, s[1] - y)
      if (k < d) (d = k), (best = { post: q })
    }
    return best
  }
  const zoomBy = (dz: number, x = size().w / 2, y = size().h / 2) => {
    const v = view()
    const z = Math.max(6, Math.min(16, v.zoom + dz))
    const s0 = TILE * 2 ** v.zoom, s1 = TILE * 2 ** z
    const ox = x - size().w / 2, oy = y - size().h / 2
    setView({ x: v.x + ox / s0 - ox / s1, y: v.y + oy / s0 - oy / s1, zoom: z })
  }
  const pan = (dx: number, dy: number, v = view()) => {
    const s = TILE * 2 ** v.zoom
    setView({ ...v, x: v.x - dx / s, y: Math.max(0.02, Math.min(0.98, v.y - dy / s)) })
  }
  const away = () => {
    const d = distance(p.c.lat, p.c.lon, latOf(view().y), lonOf(view().x))
    return d > 1 ? `centre ${num(d)} km from the city` : ''
  }
  const wind = () => cityNow(p.c.id)

  return (
    <div class="citymap" ref={box}>
      <canvas ref={base} aria-hidden="true" />
      <canvas ref={wet} aria-hidden="true" style={{ filter: `blur(${Math.min(5, 2 ** Math.max(0, view().zoom - 7) * 0.5).toFixed(1)}px)` }} />
      <canvas ref={top} class="hud" tabindex="0" role="application" aria-label={`Map of ${p.c.name}. Drag or use the arrow keys to move, plus and minus to zoom.`} style={{ cursor: tip() ? 'pointer' : 'grab' }}
        onPointerDown={(e) => { top.setPointerCapture(e.pointerId); drag = { x: e.clientX, y: e.clientY, v: view(), moved: false } }}
        onPointerMove={(e) => {
          if (drag) {
            const dx = e.clientX - drag.x, dy = e.clientY - drag.y
            if (drag.moved || Math.hypot(dx, dy) > 3) (drag.moved = true), setTip(null), pan(dx, dy, drag.v)
            return
          }
          const [x, y] = at(e)
          const h = hit(x, y)
          setTip(h ? { hit: h, x, y } : null)
        }}
        onPointerUp={(e) => {
          const h = drag && !drag.moved ? hit(...at(e)) : null
          drag = null
          if (h && 'ev' in h) chooseEvent(h.ev.id)
        }}
        onPointerCancel={() => (drag = null)}
        onPointerLeave={() => !drag && setTip(null)}
        onWheel={(e) => { e.preventDefault(); zoomBy(-e.deltaY / (e.ctrlKey ? 90 : 340), ...at(e)) }}
        onKeyDown={(e) => {
          const step = 90
          if (e.key === 'ArrowLeft') pan(step, 0)
          else if (e.key === 'ArrowRight') pan(-step, 0)
          else if (e.key === 'ArrowUp') pan(0, step)
          else if (e.key === 'ArrowDown') pan(0, -step)
          else if (e.key === '+' || e.key === '=') zoomBy(0.5)
          else if (e.key === '-') zoomBy(-0.5)
          else return
          e.preventDefault()
        }}
      />
      <div class="dock" style={{ gap: '6px' }}>
        <div class="keys"><Key onPress={() => setCityMap(false)}>Globe</Key><Key on onPress={() => home()}>City map</Key><Key on={traffic()} onPress={() => setTraffic(!traffic())}>Aircraft</Key><Key on={radar()} onPress={() => { setRadar(!radar()); setLoop(false) }}>Rain radar</Key></div>
        <Choice<number> label="Range" value={range()} onPick={(r) => home(r)} options={RANGES.slice(0, 5).map((r) => [r, `${r} km`] as const)} />
      </div>
      <div class="readout corner">
        <div><b>{p.c.name}</b> {coords(p.c.lat, p.c.lon, 2)}</div>
        <div>elevation <b>{num(p.c.elev)}</b> m{wind()?.wind != null ? <>, wind <b class="calc">{String(Math.round((wind()!.dir ?? 0) / 10) * 10 || 360).padStart(3, '0')}°/{num(wind()!.wind)}</b> kt</> : ''}</div>
        <div><Show when={live() && traffic()} fallback={away()}>{craft() ? <><b>{craft()!.ac.length}</b> aircraft in range, {span(Math.max(0, now() - craft()!.t))} ago</> : quiet() ? 'no aircraft data right now' : 'asking for aircraft'}</Show></div>
      </div>
      <div class="feet">
      <Show when={radar() && live()}>
        <div class="readout wet">
          <div class="row" style={{ gap: '7px' }}>
            <Show when={shot()} fallback={<span>{shots() ? <span class="l2">The rain radar does not answer.</span> : 'Asking for the rain radar'}</span>}>{(f) => <>
              <Key onPress={() => setLoop(!loop())} title="The past two hours, one picture every ten minutes">{loop() ? 'Stop' : 'Play 2 h'}</Key>
              <span>radar at <b>{utc(f().t)}</b>, {ago(f().t, now())} ago</span>
            </>}</Show>
          </div>
          <Show when={shot()}>
            <Show when={echo() !== 'nothing'} fallback={<div>The radar shows no rain here. Not every place is in reach of one.</div>}>
              <div class="classes"><For each={RAIN_INK}>{(ink, i) => <span><i style={{ background: ink }} />{['faint', 'light', '', 'steady', '', 'heavy', '', 'violent', ''][i()]}</span>}</For></div>
            </Show>
          </Show>
        </div>
      </Show>
      <div class="readout credit">© <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer">OpenStreetMap</a> contributors, OpenFreeMap. Aircraft: <a href="https://adsb.fi/" target="_blank" rel="noopener noreferrer">adsb.fi</a>. Radar: <a href="https://www.rainviewer.com/" target="_blank" rel="noopener noreferrer">RainViewer</a></div>
      </div>
      <div class="keys" style={{ position: 'absolute', right: '10px', bottom: '10px' }}>
        <Key onPress={() => home()}>Centre</Key><Key class="icon" label="Zoom in" onPress={() => zoomBy(0.6)}>+</Key><Key class="icon" label="Zoom out" onPress={() => zoomBy(-0.6)}>−</Key>
      </div>
      <Show when={tip()}>{(t) => (
        <div class="sheet tip" role="status" style={{ left: `${Math.min(t().x + 16, size().w - 312)}px`, top: `${t().y > size().h - 130 ? t().y - 96 : t().y + 14}px` }}>
          <Show when={'post' in t().hit && (t().hit as { post: Post }).post}>{(q) => <><b>{q().name}</b><div class="dim">{q().about}</div><div class="dim">{num(distance(p.c.lat, p.c.lon, q().lat, q().lon))} km from the city</div></>}</Show>
          <Show when={'ev' in t().hit && (t().hit as { ev: Ev }).ev} fallback={
            <For each={'craft' in t().hit ? [(t().hit as { craft: Craft }).craft] : []}>{(a) => (
              <><b class="mono">{a.call || 'No callsign'}</b> <span class="dim">{[a.type, a.reg].filter(Boolean).join(', ')}</span>
                <div class="dim">{a.fl == null ? 'on the ground' : `${num(Math.max(0, a.fl) * 100)} ft`}, {num(a.gs)} kt, heading {String(Math.round(a.trk)).padStart(3, '0')}°{Math.abs(a.vs) > 100 ? `, ${a.vs > 0 ? 'climbing' : 'descending'} ${num(Math.abs(a.vs))} ft/min` : ''}</div></>
            )}</For>
          }>{(e) => <><div style={{ display: 'flex', gap: '7px', 'align-items': 'center' }}><span class={`l${e().level}`}><Glyph kind={e().kind} size={15} /></span><b>{e().title}</b></div><div class="dim">{[measure(e()), describeAge(e(), time()), `${num(distance(p.c.lat, p.c.lon, e().lat, e().lon))} km from the city`].filter(Boolean).join(', ')}</div></>}</Show>
        </div>
      )}</Show>
    </div>
  )
}
