/** Countries shaded by one figure or by travel advice. */
import type { Advice, Living, Stats } from './types'
import { ADVICE, factOf, type Fact } from './facts'
import { pen, rgb } from './theme'

const CLASSES = 6

export interface Step { ink: string; name: string }
export interface Shading { name: string; about: string; by: string; steps: Step[]; ink: Map<string, string>; from?: number; to?: number; /** the steps are names, not numbers */ names?: boolean }

/**
 * The values at which one colour gives way to the next. Every class holds
 * about as many countries as the others, because most figures are so uneven
 * that equal steps would paint all but a few countries alike.
 */
export function borders(values: number[], classes = CLASSES): number[] {
  const v = [...values].sort((a, b) => a - b)
  const out: number[] = []
  for (let i = 1; i < classes; i++) {
    const at = v[Math.floor((i * v.length) / classes)]
    if (at !== undefined && at > v[0] && at !== out.at(-1)) out.push(at)
  }
  return out
}

/** The first and the last year. Nothing, as long as no country has a figure. */
const span = (years: number[]) => (years.length ? { from: Math.min(...years), to: Math.max(...years) } : {})

export function byFact(fact: Fact, stats: Record<string, Stats>): Shading {
  const rows = Object.entries(stats).flatMap(([iso, s]) => (s.facts[fact.key] ? [[iso, s.facts[fact.key]] as const] : []))
  const v = rows.map(([, f]) => f.v)
  const sizes = borders(v.map(Math.abs), 3)
  const signed = sizes.length === 2 && v.some((x) => x < 0) && v.some((x) => x > 0)
  const cuts = signed ? [-sizes[1], -sizes[0], 0, ...sizes] : borders(v)
  const inks = signed ? pen.around : [...cuts, 0].map((_, i) => pen.rising[cuts.length ? Math.round((i * (CLASSES - 1)) / cuts.length) : 3])
  // A loss of exactly the size of a border counts as the greater one, as a gain does.
  const classOf = (x: number) => cuts.filter((c) => (c < 0 ? x > c : x >= c)).length
  return {
    name: fact.name, about: fact.about, by: fact.by ?? 'World Bank',
    steps: inks.map((ink, i) => ({ ink, name: i ? fact.show(cuts[i - 1]) : '' })),
    ink: new Map(rows.map(([iso, f]) => [iso, inks[classOf(f.v)]])),
    ...span(rows.map(([, f]) => f.y)),
  }
}

export function byAdvice(advice: Record<string, Advice>): Shading {
  return {
    name: 'Travel advice', about: 'What the US State Department tells its own citizens', by: 'US State Department', names: true,
    steps: [1, 2, 3, 4].map((l) => ({ ink: pen.advice[l], name: ADVICE[l] })),
    ink: new Map(Object.entries(advice).filter(([, a]) => a.level).map(([iso, a]) => [iso, pen.advice[a.level!]])),
  }
}

/** Facts in words. Kinds of government have an order, religions have none. */
export const WORDS = {
  regime: { name: 'Kind of government', about: 'Judged by experts for V-Dem', by: 'V-Dem', of: ['Closed autocracy', 'Electoral autocracy', 'Electoral democracy', 'Liberal democracy'], ink: (i: number) => pen.around[[0, 1, 4, 5][i]] },
  faith: { name: 'Largest religious group', about: 'The largest group in each country, which need not be a majority', by: 'Pew Research Center', of: ['Christians', 'Muslims', 'Religiously Unaffiliated', 'Hindus', 'Buddhists', 'Other Religions', 'Jews'], ink: (i: number) => (i === 5 ? pen.dim : pen.kinds[[0, 4, 7, 3, 6, 0, 2][i]]) },
} as const
export const isWord = (k: string): k is keyof typeof WORDS => k in WORDS
export function byWord(key: keyof typeof WORDS, all: Record<string, Living>): Shading {
  const w = WORDS[key], of = w.of as readonly string[]
  const rows = Object.entries(all).flatMap(([iso, l]) => { const x = l.words?.[key], i = x ? of.indexOf(x.v) : -1; return i >= 0 && iso !== 'WLD' ? [[iso, w.ink(i), x!.y] as const] : [] })
  return {
    name: w.name, about: w.about, by: w.by, names: true, steps: of.map((n, i) => ({ ink: w.ink(i), name: n === 'Religiously Unaffiliated' ? 'No religion' : n === 'Other Religions' ? 'Other' : n })),
    ink: new Map(rows.map(([iso, ink]) => [iso, ink])), ...span(rows.map((r) => r[2])),
  }
}

export function shading(key: string, stats?: Record<string, Stats>, advice?: Record<string, Advice>, living?: Record<string, Living>): Shading | null {
  if (key === 'advice') return advice ? byAdvice(advice) : null
  if (isWord(key)) return living ? byWord(key, living) : null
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
