/** What makes electricity, grouped so that every group can be told apart in a drawing. */
import { createRoot } from 'solid-js'
import type { Fuel, PowerGrid } from './types'
import { data, now } from '../state'
import { pen } from './theme'

/** In the order of the drawing: first what burns nothing, then what does. The last has no colour, because nobody knows what it is. */
export const SOURCES: { name: string; of: Fuel[]; low: boolean; readonly ink: string }[] = [
  { name: 'Water', of: ['hydro'], low: true, get ink() { return pen.kinds[0] } },
  { name: 'Biomass, geothermal', of: ['bio', 'geo'], low: true, get ink() { return pen.kinds[1] } },
  { name: 'Nuclear', of: ['nuclear'], low: true, get ink() { return pen.kinds[2] } },
  { name: 'Sun', of: ['solar'], low: true, get ink() { return pen.kinds[3] } },
  { name: 'Wind', of: ['wind'], low: true, get ink() { return pen.kinds[4] } },
  { name: 'Gas', of: ['gas'], low: false, get ink() { return pen.kinds[5] } },
  { name: 'Oil, other fuels', of: ['oil', 'fuel'], low: false, get ink() { return pen.kinds[6] } },
  { name: 'Coal', of: ['coal'], low: false, get ink() { return pen.kinds[7] } },
  { name: 'Not told', of: ['other'], low: false, get ink() { return pen.off } },
]

/** Megawatts of each group. */
export const parts = (g: PowerGrid): number[] => SOURCES.map((s) => s.of.reduce((n, f) => n + Math.max(0, g.mw[f] ?? 0), 0))
/** Whether the operator tells how all of its electricity is made, and not only one part of it. */
export const complete = (g: PowerGrid) => g.make > 0 && parts(g).filter((v) => v > 0).length > 1
/** Recent enough to be called the present. Some operators report two hours late. */
export const recent = (g: PowerGrid) => now() - g.t < 4 * 3600
/** Fit to be added up with others: all of it, and of now. */
export const counts = (g: PowerGrid) => complete(g) && !g.lack && recent(g)
/** What an operator usually tells but does not at the moment, in words. */
export const lacks = (g: PowerGrid) => SOURCES.filter((s) => s.of.some((f) => g.lack?.includes(f))).map((s) => s.name.toLowerCase()).join(' and ')
/** Percent made without burning coal, oil or gas, or nothing if the operator does not tell enough. */
export function lowCarbon(g: PowerGrid): number | null {
  if (!complete(g) || g.lack) return null
  const p = parts(g), all = p.reduce((a, b) => a + b, 0)
  return all ? (p.reduce((a, v, i) => a + (SOURCES[i].low ? v : 0), 0) / all) * 100 : null
}
/** What is used, or failing that, made. */
export const size = (g: PowerGrid) => g.load || g.make

/** Where each grid is drawn on the globe. */
export const PLACE: Record<string, [lat: number, lon: number]> = {
  gb: [52.9, -1.4], fr: [46.6, 2.4], de: [51.1, 10.3], dk: [56, 9.4], no: [61.3, 9], se: [62.3, 15.5], fi: [63.2, 26.5], ee: [58.7, 25.6], lv: [56.9, 24.9], lt: [55.3, 23.9], br: [-10.5, -52.5],
  ca: [37.1, -119.7], miso: [41.8, -92], tw: [23.8, 121], bd: [23.9, 90.2], mx: [23.9, -102.3], jp: [36.1, 139.4], ng: [9.4, 8.1],
}
export const grids = createRoot(() => data<PowerGrid[]>('power'))
