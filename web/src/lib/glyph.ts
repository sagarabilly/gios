import type { Kind } from './types'

/**
 * One symbol per kind of event, drawn on a 24 × 24 grid. Kind is always told
 * by shape and code, never by colour, because colour is kept for urgency.
 * "s" parts are stroked and "f" parts filled.
 */
export const GLYPHS: Record<Kind, { s?: string; f?: string }> = {
  quake: { s: 'M12 4a8 8 0 1 0 0 16 8 8 0 0 0 0-16z', f: 'M12 8.6a3.4 3.4 0 1 0 0 6.8 3.4 3.4 0 0 0 0-6.8z' },
  tsunami: { s: 'M3 18c3-9 8-12 14-10-3 1-4.5 3-3.5 5.5C14.5 16 18 17 21 16M3 21h18' },
  volcano: { s: 'M3 20 9.5 9h5L21 20z', f: 'M10.4 6.8 12 2l1.6 4.800z' },
  storm: { s: 'M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7zM8.6 11C8 6 12 3.5 17.5 4M15.4 13c.6 5-3.4 7.5-8.9 7' },
  flood: { s: 'M3 8c2-2 4-2 6 0s4 2 6 0 4-2 6 0M3 13c2-2 4-2 6 0s4 2 6 0 4-2 6 0M3 18c2-2 4-2 6 0s4 2 6 0 4-2 6 0' },
  weather: { s: 'M12 3.5 21.5 20h-19z', f: 'M10.9 9.500h2.200l-.500 5.200h-1.200zM10.900 16h2.200v2h-2.200z' },
  fire: { f: 'M12 2.500c1 4 6 6.500 6 12a6 6 0 0 1-12 0c0-2.500 1.500-4 2.500-5.500.500 1.500 1.200 2.200 2 2.500C10 8 10.500 5 12 2.500z' },
  air: { f: 'M7 5.500a2 2 0 1 0 0 4 2 2 0 0 0 0-4zM16 4a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5zM11.500 11a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5zM5 14.500a2 2 0 1 0 0 4 2 2 0 0 0 0-4zM18 14a3 3 0 1 0 0 6 3 3 0 0 0 0-6z' },
  drought: { s: 'M4 4h16v16H4zM12 4l-2 5 3 3-3 4 1 4M13 12l7-2M10 16l-6-2' },
  space: { f: 'M12 2l2.200 7.800L22 12l-7.800 2.200L12 22l-2.200-7.800L2 12l7.800-2.200z' },
  outage: { s: 'M12 4a8 8 0 1 0 0 16 8 8 0 0 0 0-16zM6.300 6.300l11.400 11.400' },
  unrest: { s: 'M5 5l14 14M19 5 5 19' },
  health: { s: 'M9.500 4h5v5.500H20v5h-5.500V20h-5v-5.500H4v-5h5.500z' },
  object: { s: 'M4 4l8 8M4 10l5 5M10 4l5 5', f: 'M16 12.500a3.500 3.500 0 1 0 0 7 3.500 3.500 0 0 0 0-7z' },
  news: { s: 'M4 5h16v14H4zM7 9h10M7 12h10M7 15h6' },
}
export const KIND_ORDER = Object.keys(GLYPHS) as Kind[]
