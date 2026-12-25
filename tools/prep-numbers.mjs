// Builds internal/safety/numbers.json: emergency numbers for every country.
//
//   node tools/prep-numbers.mjs <cache folder> [--review]
//
// Three independent lists are laid side by side:
//   uk   GOV.UK foreign travel advice (Open Government Licence v3.0), kept current
//   itu  ITU-T E.129 national number tables, reported by each state, often old
//   wd   Wikidata property P2852 (CC0), a third opinion only
// plus tools/numbers-checked.json: entries read and corrected by hand, each with
// the official page it came from. Where the lists disagree, both are kept and
// the interface shows both. Nothing is ever settled by guessing.
//
// Everything downloaded is kept in the cache folder; delete it to start afresh.

import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { existsSync } from 'node:fs'
import { gunzipSync } from 'node:zlib'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const cache = process.argv[2]
const review = process.argv.includes('--review')
if (!cache) {
  console.error('usage: node tools/prep-numbers.mjs <cache folder> [--review]')
  process.exit(2)
}
const AGENT = { 'User-Agent': 'open-data-client/1.0' }
const read = async p => JSON.parse(await readFile(p, 'utf8'))
const pause = ms => new Promise(r => setTimeout(r, ms))

async function kept(name, make) {
  const p = join(cache, name)
  if (existsSync(p)) return read(p)
  await mkdir(dirname(p), { recursive: true })
  const v = await make()
  await writeFile(p, JSON.stringify(v))
  return v
}
async function json(url, headers = {}) {
  const r = await fetch(url, { headers: { ...AGENT, ...headers } })
  if (!r.ok) throw new Error(`${url} answered ${r.status}`)
  return r.json()
}
/** Runs a few at a time, so no server is flooded. */
async function pool(list, n, work) {
  const out = []
  let i = 0
  await Promise.all(
    Array.from({ length: n }, async () => {
      while (i < list.length) {
        const k = i++
        out[k] = await work(list[k])
        await pause(150)
      }
    }),
  )
  return out
}

// ------------------------------------------------------------------ the lists

const govuk = 'https://www.gov.uk/api/content/foreign-travel-advice'
const index = await kept('uk-index.json', () => json(govuk))
const slugs = index.links.children.map(c => c.details.country.slug)
const pages = Object.fromEntries((await pool(slugs, 4, async s => [s, await kept(`uk/${s}.json`, () => json(`${govuk}/${s}`))])).filter(Boolean))

const ituURL = 'https://www.itu.int/net/itu-t/inrdb/e129_important_numbers.aspx'
const itu = await kept('itu.json', async () => {
  const P = 'ctl00$ContentPlaceHolder1$'
  const text = s => s.replace(/<[^>]+>/g, ' ').replace(/&amp;/g, '&').replace(/&#39;|&rsquo;/g, '’').replace(/&nbsp;/g, ' ').replace(/\s+/g, ' ').trim()
  const open = async () => {
    const r = await fetch(ituURL, { headers: AGENT })
    const t = await r.text()
    const hidden = Object.fromEntries([...t.matchAll(/<input[^>]*type="hidden"[^>]*>/g)].map(m => [m[0].match(/name="([^"]+)"/)?.[1], m[0].match(/value="([^"]*)"/)?.[1] ?? '']).filter(([n]) => n?.startsWith('__')))
    return { t, hidden, cookie: r.headers.getSetCookie().map(c => c.split(';')[0]).join('; ') }
  }
  const { t, hidden, cookie } = await open()
  const options = [...t.match(/<select[^>]*DDL_countries[^>]*>([\s\S]*?)<\/select>/)[1].matchAll(/<option[^>]*value="(\d+)"[^>]*>([^<]*)/g)].slice(1)
  const got = await pool(options, 6, async ([, id]) => {
    const body = new URLSearchParams({ ...hidden, [P + 'DDL_countries']: id, [P + 'ddl_page_size']: '100', [P + 'Search']: 'Search' })
    const r = await fetch(ituURL, { method: 'POST', body, headers: { ...AGENT, cookie } })
    return [...(await r.text()).matchAll(/<tr[^>]*>([\s\S]*?)<\/tr>/g)]
      .map(m => [...m[1].matchAll(/<t[dh][^>]*>([\s\S]*?)<\/t[dh]>/g)].map(c => text(c[1])))
      .filter(c => c.length === 7 && /^\d{4}-\d\d-\d\d$/.test(c[6]))
  })
  return got.flat()
})

const wikidata = await kept('wikidata.json', () =>
  json(
    'https://query.wikidata.org/sparql?format=json&query=' +
      encodeURIComponent(`SELECT ?iso3 ?iso2 ?num ?numLabel ?useLabel WHERE { ?c wdt:P298 ?iso3; wdt:P297 ?iso2; p:P2852 ?s. ?s ps:P2852 ?num. OPTIONAL { ?s pq:P366 ?use. }
        MINUS { ?s pq:P582 ?end. } SERVICE wikibase:label { bd:serviceParam wikibase:language "en". } }`),
  ),
)

const countries = JSON.parse(gunzipSync(await readFile(join(root, 'internal/geo/data/countries.json.gz'))).toString())
const checked = await read(join(root, 'tools/numbers-checked.json'))

// -------------------------------------------------------------- country names

const fold = s =>
  s
    .replace(/ʻ/g, '')
    .normalize('NFKD')
    .replace(/[^\x00-\x7f]/g, '')
    .toLowerCase()
    .replace(/-/g, ' ')
    .replace(/&/g, 'and')
    .replace(/[^a-z ]/g, '')
    .replace(/\s+/g, ' ')
    .trim()
const byName = new Map()
for (const c of countries) for (const n of [c.name, c.short]) if (!byName.has(fold(n))) byName.set(fold(n), c.iso3)
const known = new Set(countries.map(c => c.iso3))
const isos = name => [checked.names[fold(name)] ?? byName.get(fold(name)) ?? []].flat()
const iso = name => isos(name)[0]

// ---------------------------------------------------------------- GOV.UK text

const entity = { amp: '&', nbsp: ' ', lsquo: '‘', rsquo: '’', ldquo: '“', rdquo: '”', ndash: '–', mdash: '—', hellip: '…', quot: '"', lt: '<', gt: '>' }
const unhtml = s => s.replace(/&(#x[\da-f]+|#\d+|\w+);/gi, (m, e) => (e[0] === '#' ? String.fromCodePoint(e[1] === 'x' ? parseInt(e.slice(2), 16) : +e.slice(1)) : (entity[e] ?? m)))

/** The lines under "Emergency services in …", as GOV.UK words them. */
function section(page) {
  const part = page.details.parts.find(p => p.slug.includes('help'))
  const html = Array.isArray(part?.body) ? part.body.find(b => b.content_type === 'text/html')?.content : part?.body
  if (!html) return []
  const text = unhtml(html.replace(/<\/?(p|li|h\d|br)\b[^>]*>/g, '\n').replace(/<[^>]+>/g, ''))
  const m = text.match(/Emergency services[^\n]*\n([\s\S]*?)(?:Contact your travel provider|Refunds and changes|Support from FCDO)/)
  return (m?.[1] ?? '').split('\n').map(l => l.replace(/\s+/g, ' ').trim()).filter(Boolean)
}

const NUMBER = String.raw`\+?\d[\d -]*\d|\d`
const numbers = s => {
  const list = s.split(/\s+or\s+|,\s*|\/|\s+and\s+/).map(x => x.trim()).filter(Boolean)
  return list.length && list.every(x => new RegExp(`^(?:${NUMBER})$`).test(x)) ? list.map(x => x.replace(/\s+/g, ' ')) : null
}
const services = s => {
  const out = []
  if (/ambulance|medical/i.test(s)) out.push('ambulance')
  if (/\bfire|firefight/i.test(s)) out.push('fire')
  if (/police/i.test(s)) out.push('police')
  return out
}
const special = /tour|military|gendarm|traffic|municipal|coast|sea|marine|maritime|mountain|rescue|deaf|text|english|from outside|help ?line/i

function parse(lines) {
  const core = { any: [], police: [], ambulance: [], fire: [] }
  const more = []
  const left = []
  let head = '' // the heading a bare "Telephone:" stands under
  const add = (k, ns) => ns.forEach(n => core[k].includes(n) || core[k].push(n))
  const put = (sv, ns) => (sv.length === 3 ? add('any', ns) : sv.forEach(k => add(k, ns)))
  for (const raw of lines) {
    const l = raw.replace(/\.$/, '')
    let m
    if ((m = l.match(/^(?:Telephone|Call)?:?\s*([\d\s/or,+-]+?)\s*\((.+)\)$/i)) && numbers(m[1]) && services(m[2]).length) put(services(m[2]), numbers(m[1]))
    else if ((m = l.match(/^(?:All )?emergenc(?:y|ies)(?: services| number)?(?: from mobiles)?:\s*([\d\s/or,+-]+?)(?:\s*\(.*\))?$/i)) && numbers(m[1])) add('any', numbers(m[1]))
    else if ((m = l.match(/^(?:Telephone|Mobile):?\s*([\d\s/or,+-]+)$/i)) && numbers(m[1])) {
      const sv = services(head)
      if (!head) add('any', numbers(m[1]))
      else if (sv.length && !special.test(head)) put(sv, numbers(m[1]))
      else numbers(m[1]).forEach(n => more.push({ n, for: head, src: 'uk' }))
    } else if ((m = l.match(/^European emergency number:\s*(112)$/i))) add('any', [m[1]])
    else if ((m = l.match(/^([^:]{3,90}):\s*([\d\s/or,+-]+?)(?:\s*\(([^)]*)\))?$/)) && numbers(m[2])) {
      const sv = services(m[1])
      if (sv.length && !special.test(m[1])) put(sv, numbers(m[2]))
      else numbers(m[2]).forEach(n => more.push({ n, for: m[1] + (m[3] ? ` (${m[3]})` : ''), src: 'uk' }))
    } else {
      left.push(raw)
      if (!/\d|\.$/.test(raw) && raw.length < 70 && raw !== 'or' && !/^telephone/i.test(raw)) head = raw
    }
  }
  return { core, more, left }
}

// -------------------------------------------------------------------- the ITU

const ituService = { Emergency: 'any', Police: 'police', Medical: 'ambulance', Fire: 'fire' }
// Special services worth knowing, by what the state wrote beside the number.
const wanted = [
  [/coast ?guard|cost guard/i, 'Coast guard'],
  [/sea|maritime|marine/i, 'Emergency at sea'],
  [/mountain/i, 'Mountain rescue'],
  [/air rescue|helicopter/i, 'Air rescue'],
  [/search (?:and|&) rescue/i, 'Search and rescue'],
  [/missing child/i, 'Missing children'],
  [/gender|women|woman|domestic violence|rape|femme/i, 'Violence against women'],
  [/emotional|psycholog|distress/i, 'Emotional support'],
  [/poison/i, 'Poison centre'],
  [/hearing/i, 'Deaf and hard of hearing'],
  [/forest fire|wildfire|fire emergency service \(forest/i, 'Forest fire'],
  [/red cross|red crescent/i, 'Red Cross or Red Crescent'],
  [/civil (?:defen[cs]e|protection)|protection civile|s[ée]curit[ée] civile/i, 'Civil protection'],
  [/disaster|hurricane/i, 'Disaster agency'],
  [/traffick/i, 'Human trafficking'],
]
const utility = [[/electri|power/i, 'Electricity fault'], [/gas/i, 'Gas leak'], [/water/i, 'Water fault']]

const ituBy = new Map()
for (const [name, n, cat, info, , note, date] of itu) {
  if (/commercial/i.test(note)) continue // private ambulance companies
  const id = iso(name)
  if (!id) {
    if (review) console.log('ITU name not matched:', name)
    continue
  }
  if (!ituBy.has(id)) ituBy.set(id, [])
  for (const one of (numbers(n.replace(/;/g, ',')) ?? []).filter(x => x.length > 1)) ituBy.get(id).push({ n: one, cat, info, year: +date.slice(0, 4) })
}

const wdBy = new Map()
for (const b of wikidata.results.bindings) {
  const id = b.iso3.value
  const use = b.useLabel?.value ?? ''
  const k = { police: 'police', 'fire department': 'fire', 'fire service': 'fire', 'emergency medical services': 'ambulance', ambulance: 'ambulance' }[use] ?? (use === '' || /emergency/.test(use) ? 'any' : null)
  if (!k || !/^\d{2,5}$/.test(b.numLabel.value)) continue
  if (!wdBy.has(id)) wdBy.set(id, { any: [], police: [], ambulance: [], fire: [] })
  const l = wdBy.get(id)[k]
  if (!l.includes(b.numLabel.value)) l.push(b.numLabel.value)
}

// ---------------------------------------------------------------- side by side

const KEYS = ['any', 'police', 'ambulance', 'fire']
const has = (list, k, n) => (k === 'any' ? list.any.includes(n) || KEYS.slice(1).every(s => list[s].includes(n)) : list[k].includes(n) || list.any.includes(n))
const out = {}
const slugOf = {}
const loose = []
for (const [slug, page] of Object.entries(pages)) {
  const ids = isos(slug.replace(/-/g, ' ')).filter(id => known.has(id))
  if (!ids.length && review) console.log('GOV.UK page not used:', slug)
  const p = parse(section(page))
  for (const id of ids) {
    slugOf[id] = slug
    out[id] = { slug, ...p }
    if (p.left.length) loose.push([id, p.left])
  }
}
const NOTE = /unreliab|unlikely|limited|there (?:is|are) no|there’s no|no general|full coverage|do not speak|only speak|vietnamese only|may not answer|severely|be unable|not guaranteed|local advice|does not connect/i

const result = {}
for (const c of countries) {
  const id = c.iso3
  const hand = checked.countries[id] ?? {}
  const uk = out[id]
  const core = { any: [], police: [], ambulance: [], fire: [], ...(hand.core ?? uk?.core) }
  const il = { any: [], police: [], ambulance: [], fire: [] }
  const rows = ituBy.get(id) ?? []
  for (const r of rows) {
    const k = ituService[r.cat]
    if (k && !il[k].includes(r.n)) il[k].push(r.n)
  }
  const wl = wdBy.get(id) ?? { any: [], police: [], ambulance: [], fire: [] }
  if (!KEYS.some(k => core[k].length)) {
    // Not on GOV.UK: take what the ITU has, and say so.
    if (KEYS.some(k => il[k].length)) for (const k of KEYS) core[k] = il[k].slice(0, 3).map(n => ({ n, by: ['itu', ...(has(wl, k, n) ? ['wd'] : [])] }))
    else if (KEYS.some(k => wl[k].length)) for (const k of KEYS) core[k] = wl[k].slice(0, 3).map(n => ({ n, by: ['wd'] }))
  } else
    for (const k of KEYS) core[k] = core[k].map(n => (typeof n === 'object' ? n : { n, by: ['uk', ...(has(il, k, n) ? ['itu'] : []), ...(has(wl, k, n) ? ['wd'] : [])] }))

  const said = new Set(KEYS.flatMap(k => core[k].map(x => x.n)))
  const more = [...(hand.more ?? []), ...(uk && !hand.core ? uk.more : [])]
  const seen = new Set(more.map(m => m.n))
  const differ = []
  const year = Math.max(0, ...rows.map(r => r.year))
  for (const k of KEYS)
    for (const n of il[k])
      if (n.length < 6 && !core[k].some(x => x.n === n) && !core.any.some(x => x.n === n) && !more.some(m => m.n === n)) differ.push({ n, for: k, src: 'itu', year: rows.find(r => r.n === n).year })
  if (!hand.only)
    for (const r of rows) {
      if (said.has(r.n) || seen.has(r.n) || r.n.length > 7) continue
      const label =
        r.cat === 'Child help-line' ? 'Children’s helpline' : r.cat === 'Traffic' ? (/\w/.test(r.info) ? r.info.replace(/\s+/g, ' ').trim() : 'Traffic line') : r.cat === 'Hazards' ? utility.find(([re]) => re.test(r.info))?.[1] : r.cat === 'Other' ? wanted.find(([re]) => re.test(r.info))?.[1] : null
      if (!label) continue
      seen.add(r.n)
      more.push({ n: r.n, for: label, src: 'itu', year: r.year })
    }
  const notes = [...(hand.notes ?? []), ...(hand.core ? [] : (uk?.left ?? []).filter(l => NOTE.test(l) && l.length < 320).slice(0, 2))]
  if (!KEYS.some(k => core[k].length) && !more.length && !notes.length) continue
  const e = { slug: slugOf[id], core: Object.fromEntries(KEYS.filter(k => core[k].length).map(k => [k, core[k]])) }
  if (more.length) e.more = more
  if (differ.length) e.differ = differ
  if (notes.length) e.notes = notes
  if (year) e.itu = year
  result[id] = e
}

const file = {
  checked: checked.checked,
  sources: checked.sources,
  countries: result,
}
await writeFile(join(root, 'internal/safety/numbers.json'), JSON.stringify(file) + '\n')

const n = Object.values(result)
console.log(`${n.length} countries, ${n.filter(e => Object.keys(e.core).length).length} with numbers, ${n.reduce((s, e) => s + (e.more?.length ?? 0), 0)} special lines, ${n.filter(e => e.differ).length} where the lists differ`)
if (review) {
  const short = countries.map(c => c.iso3).filter(id => !result[id])
  console.log('nothing at all for:', short.join(' '))
  const f = e => KEYS.map(k => (e.core[k] ? (k === 'any' ? 'E' : k[0].toUpperCase()) + ':' + e.core[k].map(x => x.n + '(' + x.by.map(b => b[0]).join('') + ')').join('/') : '')).filter(Boolean).join(' ')
  for (const [id, e] of Object.entries(result)) console.log(id, f(e), e.differ ? '| differ ' + e.differ.map(d => (d.for === 'any' ? 'e' : d.for[0]) + d.n + "'" + (d.year % 100)).join(' ') : '', checked.countries[id] ? '| HAND' : '')
  console.log('--- lines not understood')
  for (const [id, l] of loose) if (!checked.countries[id]) console.log(id, '|', l.join(' ¶ ').slice(0, 420))
}
