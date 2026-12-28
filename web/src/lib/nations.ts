/** What countries are like: how they are governed, who lives there, what they grow, make and sell. */
import { createMemo, createRoot, createSignal } from 'solid-js'
import type { Election, Goods, Harvest, Heads, Heritage, Leader, Nation, Plants } from './types'
import { factOf, FACTS, type Fact } from './facts'
import { countryName, data, get, living, stats } from '../state'

/** The profiles from the last World Factbook, asked for once, by whoever needs them first. */
export const nations = createRoot(() => {
  const [all, setAll] = createSignal<Record<string, Nation>>()
  let asked = false
  return () => {
    if (!asked) {
      asked = true
      get<Record<string, Nation>>('/api/lands').then(setAll, () => (asked = false))
    }
    return all()
  }
})
/** When the profiles were last written. */
export const EDITION = 'January 2026'

export const leaders = createRoot(() => data<Record<string, Heads>>('leaders'))
export const elections = createRoot(() => data<Election[]>('elections'))
export const heritage = createRoot(() => data<Heritage>('heritage'))
export const harvests = createRoot(() => data<Harvest[]>('harvests'))
export const goods = createRoot(() => data<Goods>('goods'))
export const plants = createRoot(() => data<Plants>('plants'))

// ---------------------------------------------------------------- standing

export interface Standing { fact: Fact; v: number; y: number; rank: number; of: number; middle: number; share: number; world?: number }

const lists = createRoot(() => {
  const kept = new Map<string, { v: number; iso: string; y: number }[]>()
  const on = createMemo(() => { kept.clear(); return stats() })
  return (key: string) => {
    const all = on()
    let l = kept.get(key)
    if (!l) kept.set(key, (l = Object.entries(all ?? {}).flatMap(([iso, s]) => (s.facts[key] && countryName(iso) ? [{ iso, v: s.facts[key].v, y: s.facts[key].y }] : [])).sort((a, b) => b.v - a.v)))
    return l
  }
})
/** Every country that has this figure, the highest first. */
export const ranking = (key: string) => lists(key)
/** How one country's figure compares with all others. A share of 0 is the lowest, 1 the highest. */
export function standing(key: string, iso: string): Standing | null {
  const fact = factOf(key), l = ranking(key), own = l.find((x) => x.iso === iso)
  if (!fact || !own) return null
  return place(fact, own.v, own.y, l.map((x) => x.v), living()?.WLD?.facts[key]?.v)
}
/** The same for any figure and any list of others, highest first. Equal figures share a rank. */
export function place(fact: Fact, v: number, y: number, all: number[], world?: number): Standing {
  const above = all.filter((x) => x > v).length, below = all.filter((x) => x < v).length
  const n = all.length, middle = n % 2 ? all[(n - 1) / 2] : (all[n / 2 - 1] + all[n / 2]) / 2
  return { fact, v, y, rank: above + 1, of: n, middle, share: above + below ? below / (above + below) : 0.5, world }
}
/** What sets a country apart: the figures in which it lies closest to either end, one for each subject. */
const PARTS = ['beer', 'spirits', 'overweight'] // parts of another figure, which would say the same twice
export function outstanding(iso: string, keys: readonly string[], n = 8): Standing[] {
  return keys.filter((k) => !PARTS.includes(k)).flatMap((k) => { const s = standing(k, iso); return s && s.of >= 60 ? [s] : [] })
    .sort((a, b) => Math.abs(b.share - 0.5) - Math.abs(a.share - 0.5)).filter((s) => s.share > 0.85 || s.share < 0.15).slice(0, n)
}
export const allKeys = () => FACTS.map((f) => f.key)

// ---------------------------------------------------------------- politics

export const REGIMES = ['Closed autocracy', 'Electoral autocracy', 'Electoral democracy', 'Liberal democracy'] as const
export const REGIME_ABOUT: Record<string, string> = {
  'Closed autocracy': 'Citizens cannot choose the head of government or parliament in elections with several parties',
  'Electoral autocracy': 'There are elections with several parties, but they are not free and fair',
  'Electoral democracy': 'Elections are free and fair and several parties take part',
  'Liberal democracy': 'Free and fair elections, equality before the law, and courts and parliament that check the government',
}
export const regime = (iso: string) => living()?.[iso]?.words?.regime
export const faith = (iso: string) => living()?.[iso]?.words?.faith

/** Forms of government in which the head of state leads, even if there is a prime minister. */
const FROM_THE_TOP = /presidential|communist|theocratic|dictator|absolute|authoritarian|military/i
/** The person who leads: the head of government in parliamentary systems, the head of state in the others. */
export const chief = (h?: Heads, form?: string): Leader | undefined => {
  const l = h?.gov?.length && !(h.state?.length && FROM_THE_TOP.test(form ?? '')) ? h.gov : h?.state
  return l?.find((x) => !/Crown Prince|Secretary|Chairman of|Honorary|High Rep|Chief of the High/.test(x.role ?? '')) ?? l?.[0]
}
/** Everybody at the top once, with all of their offices. */
export const leader = (iso?: string | null) => (iso ? chief(leaders()?.[iso], nations()?.[iso]?.form) : undefined)
export function atTheTop(h?: Heads): Leader[] {
  const out: Leader[] = []
  for (const x of [...(h?.state ?? []), ...(h?.gov ?? [])]) {
    const had = out.find((y) => y.name === x.name)
    if (!had) out.push({ ...x })
    else if (x.role && !had.role?.split(', ').includes(x.role)) had.role = [had.role, x.role].filter(Boolean).join(', ')
  }
  return out
}
export const wikipedia = (page?: string) => (page ? `https://en.wikipedia.org/wiki/${encodeURIComponent(page.replace(/ /g, '_'))}` : undefined)
/** Seconds since 1970 of a day such as 2026-07-20. */
export const dayAt = (d: string) => Date.parse(d + 'T00:00:00Z') / 1000
/** When an election is due. The IPU writes the last day of a year where it knows only the year, and the last of a month likewise. */
export function due(d: string): string {
  const t = new Date(d + 'T00:00:00Z'), y = t.getUTCFullYear()
  if (d.endsWith('-12-31')) return `by the end of ${y}`
  const month = t.toLocaleString('en-GB', { month: 'short', timeZone: 'UTC' }), last = new Date(Date.UTC(y, t.getUTCMonth() + 1, 0)).getUTCDate()
  return t.getUTCDate() === last ? `${month} ${y}` : `${t.getUTCDate()} ${month} ${y}`
}
/** How long somebody has held an office. */
export function tenure(since: string, now: number): string {
  const days = Math.floor((now - dayAt(since)) / 86400)
  if (days < 60) return `${Math.max(0, days)} ${days === 1 ? 'day' : 'days'}`
  if (days < 730) return `${Math.floor(days / 30.44)} months`
  return `${Math.floor(days / 365.25)} years`
}

// ----------------------------------------------------------------- culture

export const FAITHS = [['christians', 'Christians'], ['muslims', 'Muslims'], ['noFaith', 'No religion'], ['hindus', 'Hindus'], ['buddhists', 'Buddhists'], ['otherFaiths', 'Other religions'], ['jews', 'Jews']] as const
export const LISTS: Record<string, string> = { RL: 'Living tradition', USL: 'Needs urgent safeguarding', GSP: 'Good practice', Art18: 'Good practice' }
export const SITE_KIND = { c: 'Culture', n: 'Nature', m: 'Culture and nature' } as const

// ---------------------------------------------------------------- industry

/** The kinds of works, gathered into groups that can be told apart by colour. */
export const TRADES: readonly { name: string; of: readonly string[] }[] = [
  { name: 'Metals', of: ['Steel', 'Aluminium'] }, { name: 'Cement, glass', of: ['Cement', 'Glass'] }, { name: 'Chemicals, oil', of: ['Chemicals', 'Plastics base', 'Oil refining'] },
  { name: 'Mines', of: ['Coal mines', 'Iron mines', 'Copper mines', 'Bauxite mines'] }, { name: 'Paper, textiles, food', of: ['Paper', 'Textiles', 'Food industry'] }, { name: 'Cars, chips, ships', of: ['Cars', 'Chips', 'Shipyards'] },
]
export const tradeOf = (kind: string) => TRADES.findIndex((t) => t.of.includes(kind))
/** A capacity in words. Refineries count barrels a day, all others tonnes a year. */
export function capacity(kind: string, v: number): string {
  if (!v) return ''
  const big = v >= 1e6 ? `${(v / 1e6).toFixed(v >= 1e7 ? 0 : 1)}M` : v >= 1000 ? `${Math.round(v / 1000)}k` : String(Math.round(v))
  return kind === 'Oil refining' ? `${big} barrels/day` : `${big} t/year`
}

/** The chapters of the Harmonized System that customs all over the world use, in plain words. */
export const CHAPTERS: Record<string, string> = Object.fromEntries(`01 Live animals|02 Meat|03 Fish, seafood|04 Milk, eggs, honey|05 Other animal products|06 Plants, flowers|07 Vegetables|08 Fruit, nuts|09 Coffee, tea, spices|10 Cereals|11 Flour, starch|12 Oil seeds|13 Gums, resins|14 Other plant products|15 Fats and oils|16 Prepared meat, fish|17 Sugar, sweets|18 Cocoa, chocolate|19 Bakery, pasta|20 Prepared fruit, vegetables|21 Other food|22 Drinks|23 Animal feed|24 Tobacco|25 Salt, stone, cement|26 Ores|27 Oil, gas, coal|28 Inorganic chemicals|29 Organic chemicals|30 Medicines|31 Fertilisers|32 Paints, dyes|33 Perfume, cosmetics|34 Soap, wax|35 Glue, enzymes|36 Explosives|37 Photographic goods|38 Other chemicals|39 Plastics|40 Rubber|41 Raw hides|42 Leather goods, bags|43 Furs|44 Wood|45 Cork|46 Basketwork|47 Wood pulp|48 Paper|49 Books, print|50 Silk|51 Wool|52 Cotton|53 Other plant fibres|54 Synthetic yarn|55 Synthetic fibres|56 Felt, ropes|57 Carpets|58 Special fabrics|59 Coated fabrics|60 Knitted fabrics|61 Knitted clothes|62 Woven clothes|63 Other textiles|64 Shoes|65 Hats|66 Umbrellas|67 Feathers, wigs|68 Stone articles|69 Ceramics|70 Glass|71 Gold, gems, jewellery|72 Iron and steel|73 Steel articles|74 Copper|75 Nickel|76 Aluminium|78 Lead|79 Zinc|80 Tin|81 Other metals|82 Tools, cutlery|83 Metal fittings|84 Machines, computers|85 Electronics|86 Railway|87 Cars, vehicles|88 Aircraft|89 Ships|90 Instruments|91 Watches|92 Musical instruments|93 Weapons|94 Furniture, lamps|95 Toys, sport|96 Other goods|97 Art, antiques|99 Not specified`.split('|').map((x) => [x.slice(0, 2), x.slice(3)]))
