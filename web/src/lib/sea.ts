/** Ships by their own radio reports, and the ports they call at. */
import { createRoot } from 'solid-js'
import type { PortList, Ships, Strait } from './types'
import { countryName, data, now } from '../state'
import { span } from './fmt'
import { distance } from './sphere'
import { pen } from './theme'

/** Six kinds of ship are told apart in words, but only three by colour, since more could not be told apart on a map. */
export const KINDS = [
  { name: 'Cargo', about: 'Containers, bulk and general cargo', get ink() { return pen.ships[0] } },
  { name: 'Tanker', about: 'Oil, gas and chemicals', get ink() { return pen.ships[1] } },
  { name: 'Passenger', about: 'Ferries, cruise ships and fast craft', get ink() { return pen.ships[2] } },
  { name: 'Fishing', about: 'Fishing vessels', get ink() { return pen.hull } },
  { name: 'Service', about: 'Tugs, pilots, rescue, dredgers, police and navy', get ink() { return pen.hull } },
  { name: 'Other', about: 'Everything else, and those that do not tell', get ink() { return pen.hull } },
] as const
/** The class of a ship by its two-digit radio code. */
export function classOf(kind: number): number {
  const tens = Math.floor(kind / 10)
  if (tens === 7) return 0
  if (tens === 8) return 1
  if (tens === 6 || tens === 4) return 2
  if (kind === 30) return 3
  return tens === 5 || (kind >= 31 && kind <= 35) ? 4 : 5
}
const MORE: Record<number, string> = { 31: 'Towing', 32: 'Towing, long tow', 33: 'Dredger', 34: 'Diving ship', 35: 'Military', 50: 'Pilot boat', 51: 'Search and rescue', 52: 'Tug', 53: 'Port tender', 54: 'Against pollution', 55: 'Police', 58: 'Hospital ship' }
/** What kind of ship that is, as exactly as its code tells. */
export const kindOf = (kind: number) => MORE[kind] ?? (Math.floor(kind / 10) === 4 ? 'Fast craft' : classOf(kind) === 1 && kind % 10 >= 1 && kind % 10 <= 4 ? 'Tanker, dangerous goods' : classOf(kind) === 0 && kind % 10 >= 1 && kind % 10 <= 4 ? 'Cargo, dangerous goods' : KINDS[classOf(kind)].name === 'Other' ? 'Not told' : KINDS[classOf(kind)].name)

export const NAV: Record<number, string> = { 0: 'Under way', 1: 'At anchor', 2: 'Not under command', 3: 'Hard to manoeuvre', 4: 'Held back by her draught', 5: 'Moored', 6: 'Aground', 7: 'Fishing', 8: 'Under sail' }
/** Lying still, by what she says or by her speed. */
export const lies = (s: Ships, i: number) => s.nav[i] === 1 || s.nav[i] === 5 || s.spd[i] < 0.5

export const ships = createRoot(() => data<Ships>('ships'))
export const ports = createRoot(() => data<PortList>('ports'))
/** How long ago the ships were heard, if that is too long to call it live. */
export const hush = () => { const s = ships(); return s && now() - s.t > 900 ? span(now() - s.t) : '' }

export interface Goal { name: string; at?: [lat: number, lon: number]; km: number | null }
/** Where a ship is bound for, as far as what her crew typed could be understood. The way is measured in a straight line. */
export function goalOf(s: Ships, i: number): Goal | null {
  const g = s.goals?.[s.to?.[i] ?? -1]
  if (!g) return null
  const land = g.iso3 ? countryName(g.iso3) : ''
  return { name: land && land !== g.name ? `${g.name}, ${land}` : g.name, at: g.at, km: g.at ? distance(s.lat[i], s.lon[i], g.at[0], g.at[1]) : null }
}

/** The mean of the last n days. */
export const lately = (l: number[], n = 7) => { const x = l.slice(-n); return x.length ? x.reduce((a, b) => a + b, 0) / x.length : 0 }
/** How a strait does against its usual traffic: 1 is as usual. */
export const against = (s: Strait) => (s.usual > 0 ? lately(s.n) / s.usual : 1)
/** Far fewer ships than usual, in a passage that has enough of them to tell. */
export const empty = (s: Strait) => s.usual >= 3 && against(s) < 0.5
export const CARRIES = ['Containers', 'Bulk goods', 'General cargo', 'Vehicles', 'Oil, gas, chemicals'] as const
