/** Round values for the axes of charts. */
import { utc, utcDay } from './fmt'

const HOUR = 3600, DAY = 86400

export function timeTicks(from: number, to: number, most: number): { t: number; label: string }[] {
  const steps = [HOUR, 2 * HOUR, 3 * HOUR, 6 * HOUR, 12 * HOUR, DAY, 2 * DAY, 5 * DAY, 7 * DAY, 14 * DAY]
  const step = steps.find((s) => (to - from) / s <= most)
  const out: { t: number; label: string }[] = []
  if (to - from > 1000 * DAY) {
    const years = (to - from) / DAY / 365.25
    const jump = [1, 2, 5, 10, 20, 25, 50].find((n) => years / n <= most) ?? 100
    for (let y = Math.ceil((new Date(from * 1000).getUTCFullYear() + 0.01) / jump) * jump; ; y += jump) {
      const t = Date.UTC(y, 0, 1) / 1000
      if (t > to) return out
      out.push({ t, label: String(y) })
    }
  }
  if (!step) {
    const d = new Date(from * 1000)
    d.setUTCDate(1)
    d.setUTCHours(0, 0, 0, 0)
    const jump = Math.ceil((to - from) / DAY / 30.4 / most)
    for (let m = d.getUTCMonth() + 1; ; m += jump) {
      const t = Date.UTC(d.getUTCFullYear(), m, 1) / 1000
      if (t > to) return out
      if (t >= from) out.push({ t, label: utcDay(t).split(' ')[1] })
    }
  }
  for (let t = Math.ceil(from / step) * step; t <= to; t += step) out.push({ t, label: t % DAY === 0 ? utcDay(t) : utc(t) })
  return out
}
/** The stretches of a record without a hole of more than `gap` seconds. What happened in a hole nobody knows, so nothing is drawn there. */
export function stretches<P extends readonly [t: number, ...rest: unknown[]]>(pts: readonly P[], gap: number): P[][] {
  const out: P[][] = []
  for (const q of pts) {
    const run = out[out.length - 1]
    if (run && q[0] - run[run.length - 1][0] <= gap) run.push(q)
    else out.push([q])
  }
  return out
}
export function niceTicks(lo: number, hi: number, most: number): number[] {
  const raw = (hi - lo) / most || 1
  const mag = 10 ** Math.floor(Math.log10(raw))
  const step = [1, 2, 2.5, 5, 10].map((k) => k * mag).find((s) => (hi - lo) / s <= most) ?? mag * 10
  const out = []
  for (let v = Math.ceil(lo / step - 1e-9) * step; v <= hi + step * 1e-6; v += step) out.push(+v.toPrecision(12))
  return out
}
