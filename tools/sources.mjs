// Writes docs/sources.md from what a running GIOS says about its own feeds, so
// that the list in the repository is the list in the program.
//
//   node tools/sources.mjs [address]
import { readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const { feeds } = await (await fetch(new URL('api/sources', process.argv[2] ?? 'http://127.0.0.1:4600/'))).json()
const more = JSON.parse(readFileSync(join(root, 'web/src/lib/credits.json'), 'utf8'))

const pace = (s) => {
  if (!s) return ''
  for (const [n, one] of [[86400, 'day'], [3600, 'hour'], [60, 'minute']]) if (s >= n) { const k = Math.round(s / n); return k === 1 ? `every ${one}` : `every ${k} ${one}s` }
  return `every ${s} seconds`
}
const orgs = new Map()
for (const f of feeds) {
  const o = orgs.get(f.org) ?? orgs.set(f.org, { ...f, what: [] }).get(f.org)
  o.what.push(f.live ? `${f.name} (kept open${f.key ? ', with a free key of your own' : ''})` : f.every ? `${f.name} (${pace(f.every)})` : `${f.name} (once, on the first start)`)
}
const cell = (s) => s.replaceAll('|', '\\|')
const row = (org, url, what, terms) => `| ${url ? `[${cell(org)}](${url})` : cell(org)} | ${cell(what)} | ${cell(terms)} |`

const out = `# Sources

GIOS only gathers. The work is done by the agencies, universities, volunteers and newsrooms below, who give it away. None of them has anything to do with GIOS or stands behind it.

This list is written by \`tools/sources.mjs\` from the running program. The same list, with live status, is in the program under System and About.

**The terms matter.** GIOS is built for personal, non-commercial use, and several sources allow only that: Open-Meteo, OpenSky, adsb.fi, CoinGecko, IODA, RainViewer, the Inter-Parliamentary Union and the World Health Organization. If you build something else on this code, read their terms first.

## Read on a schedule

| Source | What, and how often | Terms |
|---|---|---|
${[...orgs.values()].sort((a, b) => a.org.localeCompare(b.org)).map((o) => row(o.org, o.home, o.what.join(', '), o.terms)).join('\n')}

## Read when you look, or built in

| Source | What | Terms |
|---|---|---|
${more.map(([org, what, terms, url]) => row(org, url, what, terms)).join('\n')}

Emergency numbers were compared across GOV.UK, the ITU and Wikidata. Where the lists differ, GIOS shows both. The entries for the largest countries were also read by hand on official pages, which are named beside each entry in [\`internal/safety/numbers.json\`](../internal/safety/numbers.json).
`
writeFileSync(join(root, 'docs/sources.md'), out)
console.log(`${orgs.size} organisations, ${feeds.length} feeds, ${more.length} other sources`)
