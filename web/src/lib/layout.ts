/** How the window is divided, and what the reader has changed about it. */
import { setSetting, settings, type Page } from '../state'

export interface Group { id: string; name: string; pages: readonly Page[] }
/** The pages as they stand in the rail. */
export const GROUPS: readonly Group[] = [
  { id: 'now', name: 'Now', pages: ['overview', 'alerts', 'links', 'report'] },
  { id: 'earth', name: 'Earth', pages: ['seismic', 'weather', 'fire', 'planet', 'space'] },
  { id: 'traffic', name: 'Traffic', pages: ['flights', 'flying', 'shipping', 'networks'] },
  { id: 'economy', name: 'Economy', pages: ['markets', 'industry', 'supply', 'food', 'power'] },
  { id: 'people', name: 'People', pages: ['society', 'politics', 'culture', 'life', 'compare', 'guide', 'radio'] },
]
/** The pages about GIOS itself. */
export const PROGRAM: readonly Page[] = ['settings', 'system', 'log', 'about']

/** The instruments of the overview that can be taken off it. */
export const TILES = [
  ['urgent', 'Needs attention'], ['home', 'Near you'], ['quakes', 'Earthquakes'], ['weather', 'Storms and floods'], ['stations', 'Measured now'], ['markets', 'Markets'], ['economy', 'Economy and money'],
  ['flights', 'Flights'], ['ships', 'Shipping'], ['power', 'Power'], ['seas', 'Seas'], ['volcanoes', 'Volcanoes'], ['fires', 'Fires'], ['air', 'Air quality'], ['flying', 'Flying weather'], ['sun', 'Space weather'], ['sky', 'Sky'], ['planet', 'Planet'],
  ['networks', 'Networks'], ['society', 'Society'], ['links', 'Links'], ['people', 'People'], ['politics', 'Politics'], ['supply', 'Supply'], ['culture', 'Culture'], ['life', 'What sets it apart'], ['figures', 'In figures'],
  ['sos', 'Emergency numbers'], ['advice', 'Travel advice'], ['radio', 'Radio'], ['news', 'Headlines'], ['reading', 'Most read today'], ['feeds', 'Feeds'], ['log', 'Log'],
] as const
export type TileId = (typeof TILES)[number][0]

/** Puts something on a list of the settings, or takes it off. */
export const flip = (list: 'hidden' | 'tiles', id: string) => setSetting(list, settings[list].includes(id) ? settings[list].filter((x) => x !== id) : [...settings[list], id])

/** Instrument pages get more room; the globe gives way. */
const usual = (p: Page) => (p === 'alerts' ? 400 : ['overview', 'report', 'radio', 'about', 'settings'].includes(p) ? 580 : 640)
const LEAST = 340 // of the page, and as much is left to the globe

/** The width of the page beside the globe: what the reader has dragged it to, or what suits the page. */
export function room(p: Page, s: Pick<typeof settings, 'wide' | 'text' | 'left'>, win: number): number {
  const others = Math.round((s.left ? 290 : 0) * s.text + 60 * s.text)
  return Math.round(Math.max(LEAST, Math.min(s.wide || usual(p) * s.text, win - others - LEAST)))
}
