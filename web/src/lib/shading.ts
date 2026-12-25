/** Countries shaded by one figure or by travel advice. */
import type { Advice, Stats } from './types'
import { ADVICE, ADVICE_INK, factOf, type Fact } from './facts'
import { rgb } from './theme'

const RISING = ['#1757ac', '#2370cd', '#338ced', '#6aabf1', '#9dc8f7', '#cce3fd']
/** For figures that can be below zero: brown below, blue above, stronger the further from zero. */
const AROUND = ['#efb684', '#b87a48', '#7a5233', '#2b5a94', '#4f8fd6', '#a9cff8']

export interface Step { ink: string; name: string }
export interface Shading { name: string; about: string; by: string; steps: Step[]; ink: Map<string, string>; from?: number; to?: number }

/**
 * The values at which one colour gives way to the next. Every class holds
 * about as many countries as the others, because most figures are so uneven
 * that equal steps would paint all but a few countries alike.
 */
export function borders(values: number[], classes = RISING.length): number[] {
  const v = [...values].sort((a, b) => a - b)
  const out: number[] = []
  for (let i = 1; i < classes; i++) {
    const at = v[Math.floor((i * v.length) / classes)]
    if (at !== undefined && at > v[0] && at !== out.at(-1)) out.push(at)
  }
  return out
}

export function byFact(fact: Fact, stats: Record<string, Stats>): Shading {
  const rows = Object.entries(stats).flatMap(([iso, s]) => (s.facts[fact.key] ? [[iso, s.facts[fact.key]] as const] : []))
  const v = rows.map(([, f]) => f.v)
  const sizes = borders(v.map(Math.abs), 3)
  const signed = sizes.length === 2 && v.some((x) => x < 0) && v.some((x) => x > 0)
  const cuts = signed ? [-sizes[1], -sizes[0], 0, ...sizes] : borders(v)
  const inks = signed ? AROUND : [...cuts, 0].map((_, i) => RISING[cuts.length ? Math.round((i * (RISING.length - 1)) / cuts.length) : 3])
  // A loss of exactly the size of a border counts as the greater one, as a gain does.
  const classOf = (x: number) => cuts.filter((c) => (c < 0 ? x > c : x >= c)).length
  return {
    name: fact.name, about: fact.about, by: 'World Bank',
    steps: inks.map((ink, i) => ({ ink, name: i ? fact.show(cuts[i - 1]) : '' })),
    ink: new Map(rows.map(([iso, f]) => [iso, inks[classOf(f.v)]])),
    from: Math.min(...rows.map(([, f]) => f.y)), to: Math.max(...rows.map(([, f]) => f.y)),
  }
}

export function byAdvice(advice: Record<string, Advice>): Shading {
  return {
    name: 'Travel advice', about: 'What the US State Department tells its own citizens', by: 'US State Department',
    steps: [1, 2, 3, 4].map((l) => ({ ink: ADVICE_INK[l], name: ADVICE[l] })),
    ink: new Map(Object.entries(advice).filter(([, a]) => a.level > 0).map(([iso, a]) => [iso, ADVICE_INK[a.level]])),
  }
}

export function shading(key: string, stats?: Record<string, Stats>, advice?: Record<string, Advice>): Shading | null {
  if (key === 'advice') return advice ? byAdvice(advice) : null
  const f = factOf(key)
  return f && stats ? byFact(f, stats) : null
}

/** The colours as the graphics chip wants them: four bytes for each country number. */
export function table(s: Shading, ids: Record<number, string>): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(256 * 4)
  for (const [id, iso] of Object.entries(ids)) {
    const ink = s.ink.get(iso)
    if (ink && +id < 256) out.set([...rgb(ink).map((v) => Math.round(v * 255)), 255], +id * 4)
  }
  return out
}
