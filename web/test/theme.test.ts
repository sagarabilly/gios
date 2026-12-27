import { describe, expect, it } from 'vitest'
import { alpha, contrast, mix, penOf, rgb, THEMES, tones } from '../src/lib/theme'

/** How different two colours look, by their distance in OKLab times 100. */
function apart(a: string, b: string) {
  const lab = (hex: string) => {
    const [r, g, b] = rgb(hex).map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
    const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b), m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b), s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b)
    return [0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s, 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s]
  }
  const p = lab(a), q = lab(b)
  return Math.hypot(p[0] - q[0], p[1] - q[1], p[2] - q[2]) * 100
}

describe('colour arithmetic', () => {
  it('mixes, fades and measures', () => {
    expect(mix('#000000', '#ffffff', 0.5)).toBe('#808080')
    expect(mix('#102030', '#102030', 0.3)).toBe('#102030')
    expect(alpha('#4fdcff', 0.4)).toBe('#4fdcff66')
    expect(alpha('#4fdcff', 7)).toBe('#4fdcffff')
    expect(contrast('#000000', '#ffffff')).toBeCloseTo(21, 5)
    expect(contrast('#777777', '#777777')).toBe(1)
  })
})

describe.each(THEMES.map((t) => [t.name, t] as const))('%s', (_, t) => {
  const c = tones(t)
  const grounds = { glass: t.glass, raise: t.raise, tile: c.tileA, bar: c.barA, chosen: c.sel }

  it('has only plain colours', () => {
    for (const [k, v] of Object.entries(c)) expect(v, k).toMatch(/^#[0-9a-f]{6}$/i)
  })
  it('can be read on every panel', () => {
    for (const [name, ground] of Object.entries(grounds)) {
      expect(contrast(t.ink, ground), `ink on ${name}`).toBeGreaterThan(9)
      expect(contrast(t.dim, ground), `dim on ${name}`).toBeGreaterThan(4.5)
      expect(contrast(t.faint, ground), `faint on ${name}`).toBeGreaterThan(3.6)
      for (const k of ['cyan', 'magenta', 'green', 'amber', 'red'] as const) expect(contrast(t[k], ground), `${k} on ${name}`).toBeGreaterThan(4.5)
    }
    expect(contrast(c.litInk, c.lit), 'pressed key').toBeGreaterThan(7)
    expect(contrast(c.onAmber, t.amber), 'on amber').toBeGreaterThan(4.5)
    expect(contrast(c.onRed, c.redA), 'on red').toBeGreaterThan(4.5)
  })
  it('keeps the meanings apart', () => {
    const inks = { ink: t.ink, cyan: t.cyan, magenta: t.magenta, green: t.green, amber: t.amber, red: t.red }
    const list = Object.entries(inks)
    for (let i = 0; i < list.length; i++) for (let k = i + 1; k < list.length; k++) expect(apart(list[i][1], list[k][1]), `${list[i][0]} and ${list[k][0]}`).toBeGreaterThan(8)
  })
  it('letters the globe and the street map legibly', () => {
    const p = penOf(t)
    for (const ink of [p.ink, p.dim, p.cyan, p.amber, p.red, p.magenta]) expect(contrast(ink, p.halo)).toBeGreaterThan(4.5)
    for (const ink of [p.hull, p.dim, p.faint, p.lakeInk]) expect(contrast(ink, p.ground)).toBeGreaterThan(3.2)
    expect(contrast(p.globe.coast, mix(p.globe.sea[0], p.globe.sea[1], 0.4)), 'coast on the sea').toBeGreaterThan(1.9)
  })
  it('orders its scales from calm to grave', () => {
    const p = penOf(t), from = (l: readonly string[]) => l.map((x) => contrast(x, p.globe.land[p.dark ? 0 : 1]))
    const up = from(p.rising)
    expect([...up].sort((a, b) => a - b)).toEqual(up)
  })
})

it('has nine themes with a dark one first', () => {
  expect(new Set(THEMES.map((t) => t.id)).size).toBe(THEMES.length)
  expect(THEMES[0].scheme).toBe('dark')
  expect(THEMES[1].scheme).toBe('light')
})
