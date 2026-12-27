import type { Ev, Kind, Level } from './types'

/** Kinds that last for a while. An earthquake is over at once and is not among them. */
const SPELLS: ReadonlySet<Kind> = new Set(['storm', 'flood', 'weather', 'fire', 'air', 'drought', 'volcano', 'outage'])

export const lasts = (e: Ev) => SPELLS.has(e.kind) || e.sub === 'geomag'
export const isOver = (e: Ev, t: number) => lasts(e) && !e.open && Math.max(e.t0, e.t1) < t
/** For how many seconds nothing new was told about a storm, if longer than the 12 hours that pass between bulletins at most. */
export const unheard = (e: Ev, t: number) => { const s = t - Math.max(e.t0, e.t1); return e.open && s > 43200 ? s : 0 }
/** How serious an event is at a given moment. What is over is no longer an alert. */
export const levelAt = (e: Ev, t: number): Level => (isOver(e, t) ? 0 : e.level)
