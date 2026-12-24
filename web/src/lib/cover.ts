export type Box = [x: number, y: number, w: number, h: number]

/**
 * Where buttons and text lie on top of a map, so that nothing is lettered
 * beneath them. Measured about once a second, or when the size changes.
 */
export function cover(box: () => HTMLElement): () => Box[] {
  let list: Box[] = []
  let at = -Infinity, w = 0, h = 0
  return () => {
    const el = box()
    if (performance.now() - at < 900 && el.clientWidth === w && el.clientHeight === h) return list
    at = performance.now()
    w = el.clientWidth
    h = el.clientHeight
    const o = el.getBoundingClientRect()
    list = [...el.querySelectorAll('.keys, .corner > div, .readout:not(.corner), .sheet:not(.tip)')].map((x) => {
      const b = x.getBoundingClientRect()
      return [b.left - o.left - 4, b.top - o.top - 2, b.width + 8, b.height + 4]
    })
    return list
  }
}
