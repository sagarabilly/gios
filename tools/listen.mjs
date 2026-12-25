// Presses play on every checked station, the way a listener would, and lists the
// ones that stay silent. Stations move and close, so run this now and then.
//
//   node tools/listen.mjs [address] [msedge|chrome] [part of a name ...]
//
// It needs a running GIOS and an installed Edge or Chrome. Nothing is heard:
// the browser is muted and has no window.
import { createRequire } from 'node:module'
const { chromium } = createRequire(new URL('../web/package.json', import.meta.url))('playwright-core')
const [address = 'http://127.0.0.1:4600/', channel = 'msedge', ...only] = process.argv.slice(2)

const list = (await (await fetch(new URL('api/radio', address))).json())
  .filter((s) => !only.length || only.some((w) => s.name.toLowerCase().includes(w.toLowerCase())))
const browser = await chromium.launch({ channel, headless: true, args: ['--mute-audio'] })
const silent = []

async function listener() {
  const page = await (await browser.newContext({ viewport: { width: 1280, height: 800 } })).newPage()
  await page.addInitScript(() => {
    const Plain = window.Audio
    window.Audio = function () { return (window.__audio = new Plain()) }
    const make = AudioContext.prototype.createAnalyser
    AudioContext.prototype.createAnalyser = function () { return (window.__ear = make.call(this)) }
  })
  await page.goto(address, { waitUntil: 'domcontentloaded' })
  await page.locator('.head', { hasText: 'Overview' }).first().waitFor()
  await page.keyboard.press('r')
  for (let s; (s = list.shift()); ) {
    const key = page.getByRole('button', { name: `Play ${s.name}`, exact: true }).first()
    await key.click()
    const r = await page.evaluate(async () => {
      const t0 = performance.now(), took = () => Math.round(performance.now() - t0), d = new Uint8Array(128)
      const from = () => window.__audio.buffered.length ? window.__audio.buffered.start(0) : 0
      let start = 0, loud = 0
      while (took() < 42000) {
        await new Promise((ok) => setTimeout(ok, 100))
        const a = window.__audio
        if (document.querySelector('.right .l2')) break // the page says what is wrong
        if (a.paused || a.readyState < 3 || a.currentTime <= from()) continue
        start ||= took()
        window.__ear.getByteFrequencyData(d)
        if (took() - start > 700) loud = Math.max(loud, ...d) // by then the station before has faded
        if (took() - start > 2500 && loud) break
      }
      return { start, loud, says: [...document.querySelectorAll('.right .cut')].slice(1, 3).map((x) => x.textContent).join(': ') }
    })
    const good = r.start && r.loud
    if (!good) silent.push(s.name)
    console.log(`${good ? 'plays ' : r.start ? 'QUIET ' : 'SILENT'} ${s.name.padEnd(32)} ${s.iso3 || '   '} after ${String(r.start || '–').padStart(5)} ms, loudest ${String(r.loud).padStart(3)}  ${good ? '' : r.says}`)
    await page.locator('.right .play').first().click().catch(() => {})
  }
  await page.close()
}

const total = list.length
await Promise.all(Array.from({ length: Math.min(4, total) }, listener))
await browser.close()
console.log(`${total - silent.length} of ${total} stations play in ${channel}.${silent.length ? ' Not heard: ' + silent.join(', ') : ''}`)
