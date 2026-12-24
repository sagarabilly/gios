import type { Ev } from './types'

export interface Law { b: number; err: number; n: number; steps: { m: number; n: number }[]; a: number }
/** Aki's estimate of the b-value: how much rarer each step up in magnitude is. */
export function gutenberg(list: Ev[]): Law | null {
  const m = list.map((e) => e.mag ?? 0)
  if (m.length < 40) return null
  const min = 4.5
  const mean = m.reduce((a, b) => a + b, 0) / m.length
  const b = Math.LOG10E / (mean - (min - 0.05))
  const steps = []
  for (let k = min; k <= Math.max(...m) + 1e-9; k += 0.1) steps.push({ m: +k.toFixed(1), n: m.filter((v) => v >= k - 1e-6).length })
  return { b, err: b / Math.sqrt(m.length), n: m.length, steps, a: Math.log10(m.length) + b * min }
}
