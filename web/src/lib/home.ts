import type { City, Ev } from './types'
import { clock } from './fmt'
import { distance } from './sphere'
import { activeAll, boot, serious, settings, wall } from '../state'

/**
 * The likeliest monitored city near the reader: same time zone, or failing
 * that the same clock, preferring the country in the browser's language
 * setting. Nothing is looked up and nothing leaves this computer. The user can
 * name another city in the settings.
 */
export function homeCity(): City | undefined {
  const all = boot()?.theatres.flatMap((t) => t.cities)
  const named = settings.home && all?.find((c) => c.id === settings.home)
  if (named) return named
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone
  const here = clock(wall())
  const lands = new Set(navigator.languages.map((l) => l.split('-')[1]))
  const score = (c: City) => (c.tz === tz ? 4 : 0) + (lands.has(boot()!.theatres.find((t) => t.iso3 === c.iso3)!.iso2) ? 2 : 0)
  return all?.filter((c) => clock(wall(), c.tz) === here).sort((a, b) => score(b) - score(a) || b.pop - a.pop)[0]
}

/** Events near home that deserve a look, the most serious first. */
export function nearHome(): { e: Ev; km: number }[] {
  const h = homeCity()
  if (!h) return []
  const out: { e: Ev; km: number }[] = []
  for (const e of activeAll()) {
    if (!e.geo || e.kind === 'news' || e.kind === 'unrest' || (e.level < 1 && !(e.kind === 'quake' && (e.mag ?? 0) >= 4))) continue
    const km = distance(h.lat, h.lon, e.lat, e.lon)
    if (km <= settings.watch) out.push({ e, km })
  }
  return out.sort((a, b) => serious(a.e, b.e))
}
