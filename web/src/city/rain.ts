/** Rain radar over the city map: pictures of the last two hours, ten minutes apart. */
import { get } from '../state'
import { TILE, type View } from './streets'

export interface Frame { t: number; path: string }
const DEEPEST = 7 // the free service ends here, at about 600 m a pixel
const KEEP = 160

export const frames = () => get<{ frames: Frame[] }>('/api/radar').then((r) => r.frames)

/** The palette the pictures come in, called Universal Blue, by strength of the echo. The first is often drizzle that dries on its way down. */
export const RAIN_INK = ['#a89a6c', '#88ddee', '#2aaee2', '#0077aa', '#005588', '#ffee00', '#ffaa00', '#ff4400', '#c00000'] as const

interface Square { img: ImageBitmap | null; state: 'loading' | 'ready' | 'none'; echo: boolean; used: number }

export class Rain {
  private readonly squares = new Map<string, Square>()
  private tick = 0
  constructor(private readonly changed: () => void) {}

  private span(v: View, w: number, h: number) {
    const z = Math.max(3, Math.min(DEEPEST, Math.ceil(v.zoom) - 1)), n = 2 ** z, s = TILE * 2 ** v.zoom
    const out: { z: number; x: number; y: number; px: number; py: number; size: number }[] = []
    for (let y = Math.max(0, Math.floor((v.y - h / 2 / s) * n)); y <= Math.min(n - 1, Math.floor((v.y + h / 2 / s) * n)); y++) {
      for (let x = Math.floor((v.x - w / 2 / s) * n); x <= Math.floor((v.x + w / 2 / s) * n); x++) {
        out.push({ z, x: ((x % n) + n) % n, y, px: (x / n - v.x) * s + w / 2, py: (y / n - v.y) * s + h / 2, size: s / n })
      }
    }
    return out
  }

  private ask(key: string) {
    const q: Square = { img: null, state: 'loading', echo: false, used: this.tick }
    this.squares.set(key, q)
    void fetch(`/api/radar/${key}`)
      .then(async (r) => {
        if (!r.ok) throw new Error(String(r.status))
        q.img = await createImageBitmap(await r.blob())
        q.echo = rained(q.img)
        q.state = 'ready'
      })
      .catch(() => {
        q.state = 'none'
        setTimeout(() => this.squares.delete(key), 30000) // try again later
      })
      .finally(this.changed)
  }

  /** Fetches a picture ahead of time, and says whether all of it is here. */
  prepare(f: Frame, v: View, w: number, h: number): boolean {
    let all = true
    for (const q of this.span(v, w, h)) {
      const key = `${f.path}/${q.z}/${q.x}/${q.y}`, s = this.squares.get(key)
      if (!s) this.ask(key)
      if (!s || s.state === 'loading') all = false
    }
    return all
  }

  /** Draws one picture. Returns what it shows, as an empty map can mean two things. */
  draw(c: CanvasRenderingContext2D, f: Frame, v: View, w: number, h: number, ratio: number): 'rain' | 'nothing' | 'loading' | 'missing' {
    this.tick++
    c.setTransform(ratio, 0, 0, ratio, 0, 0)
    c.clearRect(0, 0, w, h)
    c.globalAlpha = 0.66
    let here = 0, waiting = 0, echo = false, asked = 0
    for (const q of this.span(v, w, h)) {
      const key = `${f.path}/${q.z}/${q.x}/${q.y}`
      asked++
      if (!this.squares.has(key)) this.ask(key)
      const s = this.squares.get(key)!
      s.used = this.tick
      if (s.state === 'loading') waiting++
      if (!s.img) continue
      here++
      echo ||= s.echo
      c.drawImage(s.img, q.px, q.py, q.size + 0.5, q.size + 0.5)
    }
    this.trim()
    return echo ? 'rain' : waiting ? 'loading' : here === asked ? 'nothing' : 'missing'
  }

  private trim() {
    if (this.squares.size <= KEEP) return
    const old = [...this.squares].filter(([, s]) => s.state === 'ready').sort((a, b) => a[1].used - b[1].used)
    for (const [key, s] of old.slice(0, this.squares.size - KEEP)) {
      s.img?.close()
      this.squares.delete(key)
    }
  }
  clear() {
    for (const s of this.squares.values()) s.img?.close()
    this.squares.clear()
  }
}

let scratch: OffscreenCanvasRenderingContext2D | null = null
/** Whether a picture holds any echo. Looking at a small copy is enough. */
function rained(img: ImageBitmap): boolean {
  scratch ??= new OffscreenCanvas(64, 64).getContext('2d', { willReadFrequently: true })
  if (!scratch) return true
  scratch.clearRect(0, 0, 64, 64)
  scratch.drawImage(img, 0, 0, 64, 64)
  const d = scratch.getImageData(0, 0, 64, 64).data
  for (let i = 3; i < d.length; i += 4) if (d[i] > 12) return true
  return false
}
