// Walks through the interface in one browser window and saves a picture of each
// stop, which is much quicker than starting a browser per picture.
//   node tools/tour.mjs <url> <out folder> <stops.json> [first wait ms]
// stops.json: [{ "name": "fire", "do": "script run in the page", "wait": 1500 }]
// A stop may also have "clip": [x, y, w, h], "log": true to print its result,
// "keys": ["Escape"], "mouse": [["move", x, y], ["down"], ["up"], ["click", x, y]]
// and "point" or "click": words that the note under the pointer must contain,
// which are looked for all over the globe. ZONE=Asia/Tokyo sets the clock, and
// with it the home city, SIZE the window and SCALE the pixels.
import { createRequire } from 'node:module'
import { readFileSync } from 'node:fs'
const { chromium } = createRequire(new URL('../web/package.json', import.meta.url))('playwright-core')

const [url, out, file, first = '5500'] = process.argv.slice(2)
const [width, height] = (process.env.SIZE ?? '1536x872').split('x').map(Number)
const b = await chromium.launch({ channel: 'msedge', headless: true, args: ['--use-angle=d3d11', '--enable-gpu', '--ignore-gpu-blocklist'] })
const context = await b.newContext({ viewport: { width, height }, deviceScaleFactor: Number(process.env.SCALE ?? 1.25), reducedMotion: process.env.CALM ? 'reduce' : 'no-preference', timezoneId: process.env.ZONE })
const page = await context.newPage()
const seen = new Set()
let stop = 'start'
const shout = (s) => !seen.has(s) && seen.add(s) && console.log(`[${stop}] ${s.slice(0, 600)}`) // never lost among other messages
const say = (s) => !seen.has(s) && seen.add(s) && seen.size < 25 && console.log(`[${stop}] ${s.slice(0, 600)}`)
page.on('console', (m) => ['error', 'warning'].includes(m.type()) && say(`${m.type()}: ${m.text()}`))
page.on('pageerror', (e) => shout(`page error: ${e.message}\n${(e.stack ?? '').split('\n').slice(1, 4).join('\n')}`))
page.on('response', (r) => r.status() >= 400 && say(`${r.status()} ${r.url()}`))
await page.goto(url, { waitUntil: 'domcontentloaded' })
await page.waitForTimeout(Number(first))
// Helpers for the stops: press a key, press a button by its words, wait.
await page.evaluate(`
  window.key = (k, o = {}) => dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, ...o }))
  window.press = (words, within = 'body') => { const b = [...document.querySelectorAll(within + ' button')].find((b) => b.textContent.trim().startsWith(words)); if (!b) return 'no button ' + words; b.click(); return 'ok' }
  window.rest = (ms) => new Promise((r) => setTimeout(r, ms))
  window.find = (words) => {
    const c = document.querySelector('.scope canvas.hud'), b = c.getBoundingClientRect()
    const spots = []
    for (let y = 30; y < b.height - 30; y += 7) for (let x = 20; x < b.width - 20; x += 7) spots.push([x, y, Math.hypot(x - b.width / 2, y - b.height / 2)])
    for (const [x, y] of spots.sort((p, q) => p[2] - q[2])) {
      c.dispatchEvent(new PointerEvent('pointermove', { clientX: b.left + x, clientY: b.top + y, bubbles: true }))
      if (document.querySelector('.tip')?.textContent.includes(words)) return [b.left + x, b.top + y]
    }
    return null
  }`)
for (const s of JSON.parse(readFileSync(file, 'utf8'))) {
  stop = s.name
  try {
    const v = s.do ? await page.evaluate(s.do) : undefined
    if (s.log || (typeof v === 'string' && v.startsWith('no button'))) console.log(`${s.name}:`, typeof v === 'string' ? v : JSON.stringify(v))
  } catch (e) {
    console.log(`${s.name} failed: ${e.message.slice(0, 300)}`)
  }
  // Real input, for things that a script in the page cannot imitate.
  for (const k of s.keys ?? []) await page.keyboard.press(k)
  for (const [act, x, y] of s.mouse ?? []) await (act === 'move' ? page.mouse.move(x, y, { steps: 6 }) : act === 'down' ? page.mouse.down() : act === 'up' ? page.mouse.up() : act === 'wheel' ? page.mouse.wheel(0, y) : page.mouse.click(x, y))
  if (s.point || s.click) {
    const at = await page.evaluate(`find(${JSON.stringify(s.point ?? s.click)})`)
    if (!at) console.log(`${s.name}: nothing on the globe says "${s.point ?? s.click}"`)
    else await (s.click ? page.mouse.click(...at) : page.mouse.move(...at))
  }
  await page.waitForTimeout(s.wait ?? 1500)
  if (s.pic !== false) await page.screenshot({ path: `${out}/${s.name}.png`, ...(s.clip ? { clip: { x: s.clip[0], y: s.clip[1], width: s.clip[2], height: s.clip[3] } } : {}) })
}
console.log('fps', await page.evaluate('window.globe ? Math.round(window.globe.fps) : null'), 'ratio', await page.evaluate('window.globe?.ratio ?? null'))
await b.close()
