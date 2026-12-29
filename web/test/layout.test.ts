import { expect, test, vi } from 'vitest'
import { PAGE } from '../src/lib/icons'

vi.stubGlobal('fetch', async () => new Response(null, { status: 204 })) // no server here
const { GROUPS, PROGRAM, room, TILES } = await import('../src/lib/layout')
const { PAGES, STANDARD } = await import('../src/state')

test('every page can be reached from the rail, once', () => {
  expect([...GROUPS.flatMap((g) => g.pages), ...PROGRAM].sort()).toEqual([...PAGES].sort())
})

test('every page has a key of its own, and none takes the one for themes', () => {
  const keys = PAGES.map((p) => PAGE[p].key)
  expect(new Set([...keys, 't', '/']).size).toBe(PAGES.length + 2)
})

test('every instrument has one name in the settings', () => {
  expect(new Set(TILES.map(([id]) => id)).size).toBe(TILES.length)
})

test('the page never squeezes the globe out, and never vanishes itself', () => {
  expect(room('overview', STANDARD, 1920)).toBe(580)
  expect(room('markets', STANDARD, 1920)).toBe(640)
  expect(room('markets', { ...STANDARD, text: 1.25 }, 1920)).toBe(800)
  for (const wide of [0, 1, 700, 5000]) for (const text of [0.9, 1, 1.25]) for (const left of [true, false]) for (const win of [1100, 1366, 1536, 2560]) {
    const w = room('markets', { wide, text, left }, win)
    expect(w).toBeGreaterThanOrEqual(340)
    if (w > 340) expect(win - w - (left ? 290 * text : 0) - 60 * text).toBeGreaterThanOrEqual(339)
  }
})
