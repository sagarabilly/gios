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

## Not for commercial use

The MIT licence covers the code of GIOS, not the data. The sources in this table allow their free service only for personal, non-commercial purposes, or reserve their rights. So GIOS as it stands must not be sold, offered as a paid service or used by a business, and neither must a clone, a fork or another program that asks them. For anything commercial, get their permission or a paid plan first, or take them out.

| Source | What it gives to GIOS | Its terms, as read in December 2026 |
|---|---|---|
| Open-Meteo | Weather and air quality of every city | [Free service for non-commercial use only](https://open-meteo.com/en/terms). Paid plans include a commercial licence |
| OpenSky Network | Aircraft around the world | [Non-profit research and education](https://opensky-network.org/about/terms-of-use). A company needs a written licence, whatever the purpose |
| adsb.fi | Aircraft near a city, the one you follow, alarm codes, military aircraft | [Personal, non-commercial use only](https://github.com/adsbfi/opendata) |
| CoinGecko | Share tokens and currencies | [Free for personal use](https://www.coingecko.com/en/api/pricing). Paid plans include a commercial licence |
| Finnhub | US share prices, only with a key of your own | [Personal use, and no passing on of the data](https://finnhub.io/terms-of-service) |
| RainViewer | Rain radar over cities | [Personal and educational use only](https://www.rainviewer.com/api.html) |
| IODA, Georgia Tech | Internet disruptions | [All rights reserved](https://github.com/InetIntel/ioda-api). Made for research and education |
| Inter-Parliamentary Union | Parliaments and elections | [CC BY-NC-SA 4.0, non-commercial](https://www.ipu.org/terms-use) |
| World Health Organization | Outbreak notices | [CC BY-NC-SA 3.0 IGO, non-commercial](https://www.who.int/about/policies/publishing/copyright) |
| Newsrooms | Headlines | Personal, non-commercial use at [The Guardian](https://www.theguardian.com/help/terms-of-service), [NPR](https://www.npr.org/about-npr/179876898/terms-of-use), [Al Jazeera](https://www.aljazeera.com/terms-and-conditions/) and others |

This is a help, not legal advice, and it may miss something. Terms change, so read those of every source that you keep. Many others ask to be named, which GIOS does here and in the program.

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
