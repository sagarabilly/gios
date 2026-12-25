import type { Entry } from './types'

/** Adds lines by number. The live stream may well arrive before the full list that holds the past. */
export function merge(old: Entry[], more: Entry[], most: number): Entry[] {
  const last = old.at(-1)?.id ?? 0
  if (more.every((e) => e.id > last)) return more.length ? [...old, ...more].slice(-most) : old
  const by = new Map([...old, ...more].map((e) => [e.id, e]))
  return [...by.values()].sort((a, b) => a.id - b.id).slice(-most)
}
