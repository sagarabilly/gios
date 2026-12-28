import { beforeAll, describe, expect, it, vi } from 'vitest'
import type { Heads, Living } from '../src/lib/types'

vi.stubGlobal('fetch', async () => new Response(null, { status: 204 }))
vi.useFakeTimers({ now: Date.UTC(2026, 11, 29, 6, 0, 0) })
const T = Date.UTC(2026, 11, 29, 6, 0, 0) / 1000

let n: typeof import('../src/lib/nations'), f: typeof import('../src/lib/facts'), s: typeof import('../src/lib/shading')
beforeAll(async () => {
  n = await import('../src/lib/nations')
  f = await import('../src/lib/facts')
  s = await import('../src/lib/shading')
})

describe('where a country stands', () => {
  const place = (v: number, all: number[]) => n.place(f.FACTS[0], v, 2025, all)
  it('ranks from the highest, and equal figures share a rank', () => {
    expect(place(9, [9, 5, 5, 1])).toMatchObject({ rank: 1, of: 4, middle: 5, share: 1 })
    expect(place(5, [9, 5, 5, 1])).toMatchObject({ rank: 2, share: 0.5 })
    expect(place(1, [9, 5, 5, 1])).toMatchObject({ rank: 4, share: 0 })
  })
  it('does not divide by nothing when all are alike', () => expect(place(3, [3, 3, 3])).toMatchObject({ rank: 1, middle: 3, share: 0.5 }))
})

describe('who leads', () => {
  const one: Heads = { state: [{ name: 'A', role: 'President' }], gov: [{ name: 'A', role: 'President' }] }
  it('names somebody with two offices once', () => {
    expect(n.atTheTop(one)).toEqual([{ name: 'A', role: 'President' }])
    expect(n.atTheTop({ state: [{ name: 'A', role: 'King' }], gov: [{ name: 'A', role: 'Prime Minister' }] })).toEqual([{ name: 'A', role: 'King, Prime Minister' }])
  })
  it('does not change the data it was given', () => {
    const h: Heads = { state: [{ name: 'A', role: 'King' }], gov: [{ name: 'A', role: 'Prime Minister' }] }
    n.atTheTop(h)
    expect(h.state![0].role).toBe('King')
  })
  it('takes the head of government before the head of state', () => {
    expect(n.chief({ state: [{ name: 'K', role: 'King' }], gov: [{ name: 'P', role: 'Prime Minister' }] })?.name).toBe('P')
    expect(n.chief({ state: [{ name: 'K', role: 'King' }] })?.name).toBe('K')
    expect(n.chief(undefined)).toBeUndefined()
    const both: Heads = { state: [{ name: 'S', role: 'General Secretary of the Communist Party' }, { name: 'S', role: 'President' }], gov: [{ name: 'S', role: 'General Secretary of the Communist Party' }, { name: 'P', role: 'Premier' }] }
    for (const form of ['communist party-led state', 'semi-presidential federation', 'presidential republic', 'theocratic republic']) expect(n.chief(both, form), form).toEqual({ name: 'S', role: 'President' })
    expect(n.chief(both, 'federal parliamentary republic')?.name).toBe('P')
    expect(n.chief({ state: [{ name: 'C', role: 'Crown Prince' }, { name: 'K', role: 'King' }], gov: [{ name: 'C', role: 'Prime Minister' }] }, 'absolute monarchy')?.name).toBe('K')
  })
  it('tells how long, and never less than nothing', () => {
    expect(n.tenure('2026-12-28', T)).toBe('1 day')
    expect(n.tenure('2027-01-05', T)).toBe('0 days')
    expect(n.tenure('2024-10-20', T)).toBe('2 years')
    expect(n.tenure('2025-10-20', T)).toBe('14 months')
  })
  it('does not claim a day where the IPU knows only the month or the year', () => {
    expect(n.due('2027-12-31')).toBe('by the end of 2027')
    expect(n.due('2029-04-30')).toBe('Apr 2029')
    expect(n.due('2028-02-29')).toBe('Feb 2028')
    expect(n.due('2027-03-14')).toBe('14 Mar 2027')
  })
})

describe('works', () => {
  it('counts refineries in barrels and the rest in tonnes, and says nothing for an unknown size', () => {
    expect(n.capacity('Oil refining', 1_240_000)).toBe('1.2M barrels/day')
    expect(n.capacity('Steel', 15_000_000)).toBe('15M t/year')
    expect(n.capacity('Cement', 0)).toBe('')
  })
  it('puts every kind into one group', () => {
    const all = n.TRADES.flatMap((t) => t.of)
    expect(new Set(all).size).toBe(all.length)
    expect(n.tradeOf('Shipyards')).toBe(5)
  })
})

describe('figures', () => {
  it('have keys of their own, and a source when they are not from the World Bank', () => {
    const keys = n.allKeys()
    expect(new Set(keys).size).toBe(keys.length)
    for (const x of f.FACTS) expect(x.about.length, x.key).toBeGreaterThan(10)
  })
  it('paints countries by a word, and leaves out the world and what it does not know', () => {
    const word = (v: string) => ({ facts: {}, words: { regime: { v, y: 2025 } } }) as unknown as Living
    const x = s.byWord('regime', { AAA: word('Liberal democracy'), BBB: word('Closed autocracy'), CCC: word('Something new'), WLD: word('Liberal democracy') })
    expect([...x.ink.keys()]).toEqual(['AAA', 'BBB'])
    expect(x.steps.map((k) => k.name)).toEqual([...n.REGIMES])
    expect(x.ink.get('AAA')).not.toBe(x.ink.get('BBB'))
    const none = s.byFact(f.FACTS[0], {})
    expect([none.from, none.to]).toEqual([undefined, undefined])
  })
})
