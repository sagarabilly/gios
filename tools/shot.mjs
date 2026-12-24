// Takes screenshots of a running interface with the installed Edge browser.
//   node tools/shot.mjs <url> <out.png> [wait ms] [script to run in the page]
import { createRequire } from 'node:module'
const { chromium } = createRequire(new URL('../web/package.json', import.meta.url))('playwright-core')

const [url, out, wait = '6000', script = ''] = process.argv.slice(2)
const [width, height] = (process.env.SIZE ?? '1536x872').split('x').map(Number)
const b = await chromium.launch({ channel: 'msedge', headless: true, args: ['--use-angle=d3d11', '--enable-gpu', '--ignore-gpu-blocklist'] })
const page = await b.newPage({ viewport: { width, height }, deviceScaleFactor: Number(process.env.SCALE ?? 1.25) })
const seen = new Set()
const say = (s) => !seen.has(s) && seen.add(s) && seen.size < 14 && console.log(s.slice(0, 600))
page.on('console', (m) => ['error', 'warning'].includes(m.type()) && say(`${m.type()}: ${m.text()}`))
page.on('pageerror', (e) => say(`page error: ${e.message}\n${(e.stack ?? '').split('\n').slice(1, 4).join('\n')}`))
page.on('response', (r) => r.status() >= 400 && say(`${r.status()} ${r.url()}`))
await page.goto(url, { waitUntil: 'domcontentloaded' })
await page.waitForTimeout(Number(wait))
if (script) {
  const v = await page.evaluate(script)
  if (v !== undefined) console.log(typeof v === 'string' ? v : JSON.stringify(v))
  await page.waitForTimeout(Number(process.env.THEN ?? 2500))
}
await page.screenshot({ path: out })
console.log('fps', await page.evaluate('window.globe ? Math.round(window.globe.fps) : null'), 'ratio', await page.evaluate('window.globe?.ratio ?? null'))
await b.close()
