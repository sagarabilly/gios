import { stats } from '../state'

const YEAR = 365.2425 * 86400

/** The latest official count carried forward at the latest growth rate. An estimate, so it is always shown in magenta. */
export function population(iso: string, t: number): number | null {
  const f = stats()?.[iso]?.facts
  if (!f?.pop) return null
  return f.pop.v * (1 + (f.growth?.v ?? 0) / 100) ** ((t - Date.UTC(f.pop.y, 6, 1) / 1000) / YEAR)
}
export function worldPopulation(t: number): number | null {
  const all = stats()
  if (!all) return null
  let sum = 0
  for (const iso in all) sum += population(iso, t) ?? 0
  return sum
}
/** Net change per day at the current rate. */
export function daily(iso: string, t: number): number {
  return (population(iso, t + 86400) ?? 0) - (population(iso, t) ?? 0)
}
/** Position among all countries by population. */
export function rank(iso: string, t: number): number {
  const all = stats()
  const mine = population(iso, t)
  if (!all || mine === null) return 0
  return 1 + Object.keys(all).filter((k) => (population(k, t) ?? 0) > mine).length
}
