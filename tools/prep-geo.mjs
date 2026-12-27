// Builds the compact geographic datasets GIOS ships with.
//
//   node tools/prep-geo.mjs [rawDir]
//
// Inputs (downloaded once into rawDir, both free to use):
//   Natural Earth 1:50m vectors  - public domain
//   GeoNames cities15000/admin1  - CC BY 4.0
//
// Outputs:
//   internal/geo/data/countries.json.gz  polygons + names, for point-in-country lookup
//   internal/geo/data/cities.json        the 144 theatre cities (12 countries x 12)
//   internal/geo/data/towns.json.gz      up to 12 cities of every other country, for those that the reader adds
//   internal/geo/data/spots.json.gz      the largest town of every square degree, to say where something is
//   internal/geo/data/gazetteer.json.gz  place names used to locate headlines
//   web/public/geo/lines.bin             coast / border / province segments
//   web/public/geo/country-id.bin        which country each spot belongs to, 4096 x 2048, gzip
import fs from 'node:fs'
import path from 'node:path'
import zlib from 'node:zlib'
import { fileURLToPath } from 'node:url'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const RAW = path.resolve(process.argv[2] ?? path.join(ROOT, 'runtime', 'raw-geo'))
const NE = 'https://raw.githubusercontent.com/nvkelso/natural-earth-vector/master/geojson'
const GN = 'https://download.geonames.org/export/dump'

async function raw(name, url) {
  const file = path.join(RAW, name)
  if (!fs.existsSync(file)) {
    fs.mkdirSync(path.dirname(file), { recursive: true })
    const res = await fetch(url)
    if (!res.ok) throw new Error(`${url}: HTTP ${res.status}`)
    fs.writeFileSync(file, Buffer.from(await res.arrayBuffer()))
  }
  return fs.readFileSync(file)
}

/** Minimal reader for a single-file zip (all GeoNames dumps are one). */
function unzipSingle(buf) {
  let eocd = buf.length - 22
  while (eocd >= 0 && buf.readUInt32LE(eocd) !== 0x06054b50) eocd--
  const cd = buf.readUInt32LE(eocd + 16)
  const method = buf.readUInt16LE(cd + 10)
  const csize = buf.readUInt32LE(cd + 20)
  const lho = buf.readUInt32LE(cd + 42)
  const start = lho + 30 + buf.readUInt16LE(lho + 26) + buf.readUInt16LE(lho + 28)
  const body = buf.subarray(start, start + csize)
  return method === 0 ? body : zlib.inflateRawSync(body)
}

const [countriesRaw, admin1Raw, citiesZip, admin1Names] = await Promise.all([
  raw('ne50/d.json', `${NE}/ne_50m_admin_0_countries.geojson`),
  raw('adm1l/d.json', `${NE}/ne_50m_admin_1_states_provinces_lines.geojson`),
  raw('cities/d.zip', `${GN}/cities15000.zip`),
  raw('cities/admin1.txt', `${GN}/admin1CodesASCII.txt`),
])

const out = (p, data) => {
  const f = path.join(ROOT, p)
  fs.mkdirSync(path.dirname(f), { recursive: true })
  fs.writeFileSync(f, data)
  console.log(`${p}  ${(data.length / 1024).toFixed(0)} KB`)
}

// ---------------------------------------------------------------- countries
const ISO_FIX = { SDS: 'SSD', SAH: 'ESH', PSX: 'PSE', ALD: 'ALA', KOS: 'XKX' }
const features = JSON.parse(countriesRaw).features
const polysOf = (g) => (g.type === 'Polygon' ? [g.coordinates] : g.coordinates)
const r3 = (n) => Math.round(n * 1000) / 1000

const countries = features
  .map((f) => {
    const p = f.properties
    let iso = p.ISO_A3_EH
    if (!iso || iso === '-99') iso = ISO_FIX[p.ADM0_A3] ?? p.ADM0_A3
    return {
      iso3: iso,
      iso2: p.ISO_A2_EH && p.ISO_A2_EH !== '-99' ? p.ISO_A2_EH : '',
      fips: p.FIPS_10 && p.FIPS_10 !== '-99' ? p.FIPS_10.slice(0, 2) : '',
      name: p.NAME_LONG,
      short: p.NAME,
      region: p.SUBREGION,
      lon: r3(p.LABEL_X),
      lat: r3(p.LABEL_Y),
      rank: p.LABELRANK,
      pop: Math.round(p.POP_EST),
      polys: polysOf(f.geometry).map((poly) => poly.map((ring) => ring.map(([x, y]) => [r3(x), r3(y)]))),
    }
  })
  .sort((a, b) => a.iso3.localeCompare(b.iso3))

countries.forEach((c, i) => (c.id = i + 1)) // 0 is open water in the raster
if (countries.length > 254) throw new Error('country index no longer fits in 8 bits')
out('internal/geo/data/countries.json.gz', zlib.gzipSync(JSON.stringify(countries), { level: 9 }))

// ---------------------------------------------------------------- line work
// Polygons share their land borders, so drawing each outline would paint every
// border twice. Keying segments by endpoint separates coast (seen once) from
// border (seen twice) and leaves each segment drawn exactly once.
const seen = new Map()
for (const c of countries)
  for (const poly of c.polys)
    for (const ring of poly)
      for (let i = 1; i < ring.length; i++) {
        const [a, b] = [ring[i - 1], ring[i]]
        if (a[0] === b[0] && a[1] === b[1]) continue
        const flip = a[0] > b[0] || (a[0] === b[0] && a[1] > b[1])
        const key = flip ? `${b}|${a}` : `${a}|${b}`
        const hit = seen.get(key)
        if (hit) hit.n++
        else seen.set(key, { a, b, n: 1 })
      }
const onSeam = (s) =>
  (Math.abs(s.a[0]) > 179.9 && Math.abs(s.b[0]) > 179.9) || (s.a[1] < -89.5 && s.b[1] < -89.5)
const segs = [...seen.values()].filter((s) => !onSeam(s))
const coast = segs.filter((s) => s.n === 1)
const border = segs.filter((s) => s.n > 1)
const prov = []
for (const f of JSON.parse(admin1Raw).features) {
  const lines = f.geometry.type === 'LineString' ? [f.geometry.coordinates] : f.geometry.coordinates
  for (const l of lines) for (let i = 1; i < l.length; i++) prov.push({ a: l[i - 1], b: l[i] })
}
const Q = 32767 / 180
const packed = new Int16Array(6 + (coast.length + border.length + prov.length) * 4)
new Uint32Array(packed.buffer, 0, 3).set([coast.length, border.length, prov.length])
let o = 6
for (const s of [...coast, ...border, ...prov])
  for (const [x, y] of [s.a, s.b]) {
    packed[o++] = Math.round(x * Q)
    packed[o++] = Math.round(y * Q)
  }
out('web/public/geo/lines.bin', Buffer.from(packed.buffer))
console.log(`  segments: ${coast.length} coast, ${border.length} border, ${prov.length} province`)

// ---------------------------------------------------------------- id raster
const W = 4096
const H = 2048
const grid = new Uint8Array(W * H)
for (const c of countries)
  for (const poly of c.polys) {
    let y0 = 90
    let y1 = -90
    for (const [, y] of poly[0]) (y0 = Math.min(y0, y)), (y1 = Math.max(y1, y))
    const top = Math.max(0, Math.floor(((90 - y1) / 180) * H))
    const bot = Math.min(H - 1, Math.ceil(((90 - y0) / 180) * H))
    for (let row = top; row <= bot; row++) {
      const lat = 90 - ((row + 0.5) / H) * 180
      const xs = []
      for (const ring of poly)
        for (let i = 1; i < ring.length; i++) {
          const [ax, ay] = ring[i - 1]
          const [bx, by] = ring[i]
          if (ay > lat !== by > lat) xs.push(ax + ((lat - ay) / (by - ay)) * (bx - ax))
        }
      xs.sort((a, b) => a - b)
      for (let k = 0; k + 1 < xs.length; k += 2) {
        const from = Math.max(0, Math.ceil(((xs[k] + 180) / 360) * W - 0.5))
        const to = Math.min(W - 1, Math.floor(((xs[k + 1] + 180) / 360) * W - 0.5))
        for (let x = from; x <= to; x++) grid[row * W + x] = c.id
      }
    }
  }
// Plain numbers, from the south up as graphics chips want them. A picture would
// have to be decoded, which takes a browser a second at this size.
const rows = Buffer.alloc(W * H)
for (let y = 0; y < H; y++) rows.set(grid.subarray(y * W, (y + 1) * W), (H - 1 - y) * W)
out('web/public/geo/country-id.bin', zlib.gzipSync(rows, { level: 9 }))

// ---------------------------------------------------------------- cities
const adm = new Map(
  admin1Names
    .toString('utf8')
    .split('\n')
    .map((l) => l.split('\t'))
    .map((c) => [c[0], c[2]]),
)
const cities = unzipSingle(citiesZip)
  .toString('utf8')
  .split('\n')
  .filter(Boolean)
  .map((l) => l.split('\t'))
  .map((c) => ({
    id: +c[0],
    name: c[1],
    ascii: c[2],
    alt: c[3],
    lat: +c[4],
    lon: +c[5],
    code: c[7],
    cc: c[8],
    a1: c[10],
    pop: +c[14],
    dem: +c[16],
    tz: c[17],
  }))

// The twelve most populous countries, twelve cities each: the capital, the
// largest metros, then places chosen so every hazard zone has a sensor.
const THEATRES = {
  IN: ['New Delhi', 'Mumbai', 'Bengaluru', 'Hyderabad', 'Ahmedabad', 'Chennai', 'Kolkata', 'Pune', 'Jaipur', 'Lucknow', 'Guwahati', 'Srinagar'],
  CN: ['Beijing', 'Shanghai', 'Guangzhou', 'Shenzhen', 'Chengdu', 'Chongqing', 'Wuhan', "Xi'an", 'Tianjin', 'Harbin', 'Urumqi', 'Kunming'],
  US: ['Washington', 'New York City', 'Los Angeles', 'Chicago', 'Houston', 'Phoenix', 'Miami', 'Seattle', 'Denver', 'San Francisco', 'Anchorage', 'Honolulu'],
  ID: ['Jakarta', 'Surabaya', 'Bandung', 'Medan', 'Semarang', 'Makassar', 'Palembang', 'Denpasar', 'Manado', 'Padang', 'Banda Aceh', 'Jayapura'],
  PK: ['Islamabad', 'Karachi', 'Lahore', 'Faisalabad', 'Multan', 'Peshawar', 'Quetta', 'Hyderabad', 'Sukkur', 'Gwadar', 'Gilgit', 'Bahawalpur'],
  NG: ['Abuja', 'Lagos', 'Kano', 'Ibadan', 'Port Harcourt', 'Benin City', 'Kaduna', 'Maiduguri', 'Enugu', 'Jos', 'Sokoto', 'Calabar'],
  BR: ['Brasilia', 'Sao Paulo', 'Rio de Janeiro', 'Salvador', 'Fortaleza', 'Belo Horizonte', 'Manaus', 'Curitiba', 'Recife', 'Porto Alegre', 'Belem', 'Cuiaba'],
  BD: ['Dhaka', 'Chattogram', 'Khulna', 'Rajshahi', 'Sylhet', 'Barishal', 'Rangpur', 'Mymensingh', 'Comilla', "Cox's Bazar", 'Jessore', 'Bogra'],
  RU: ['Moscow', 'Saint Petersburg', 'Novosibirsk', 'Yekaterinburg', 'Kazan', 'Rostov-na-Donu', 'Krasnoyarsk', 'Vladivostok', 'Irkutsk', 'Yakutsk', 'Murmansk', 'Petropavlovsk-Kamchatsky'],
  ET: ['Addis Ababa', 'Dire Dawa', "Mek'ele", 'Gondar', 'Hawassa', 'Bahir Dar', 'Jimma', 'Nazret', 'Jijiga', 'Dessie', 'Semera', 'Arba Minch'],
  MX: ['Mexico City', 'Guadalajara', 'Monterrey', 'Puebla', 'Tijuana', 'Leon de los Aldama', 'Merida', 'Acapulco de Juarez', 'Cancun', 'Oaxaca', 'Chihuahua', 'Veracruz'],
  JP: ['Tokyo', 'Osaka', 'Nagoya', 'Sapporo', 'Fukuoka', 'Sendai', 'Hiroshima', 'Kanazawa', 'Naha', 'Kagoshima', 'Niigata', 'Kochi'],
}
const SHOW = {
  'New York City': 'New York', 'Rostov-na-Donu': 'Rostov-on-Don', "Mek'ele": 'Mekelle', Nazret: 'Adama', 'Leon de los Aldama': 'León',
  'Acapulco de Juarez': 'Acapulco', Comilla: 'Cumilla', Jessore: 'Jashore', Bogra: 'Bogura', Brasilia: 'Brasília', 'Sao Paulo': 'São Paulo',
  Belem: 'Belém', Cuiaba: 'Cuiabá', Merida: 'Mérida', Cancun: 'Cancún', 'New Delhi': 'Delhi', 'Petropavlovsk-Kamchatsky': 'Petropavlovsk-K.',
}
const norm = (s) => s.normalize('NFD').replace(/[\u0300-\u036f\u2018\u2019\u02bb'`]/g, '').toLowerCase()
const byIso2 = new Map(countries.filter((c) => c.iso2).map((c) => [c.iso2, c]))
const missing = []
const theatreCities = []
for (const [cc, names] of Object.entries(THEATRES)) {
  names.forEach((n, i) => {
    const key = norm(n)
    const pool = cities.filter((c) => c.cc === cc)
    const pick =
      pool.filter((c) => norm(c.ascii) === key || norm(c.name) === key).sort((a, b) => b.pop - a.pop)[0] ??
      pool.filter((c) => c.alt.split(',').some((x) => norm(x) === key)).sort((a, b) => b.pop - a.pop)[0]
    if (!pick) return missing.push(`${cc}:${n}`)
    // Delhi's metro population sits on the "Delhi" record, not the capital district.
    const metro = n === 'New Delhi' ? pool.find((c) => c.ascii === 'Delhi') : null
    theatreCities.push({
      id: pick.id, name: SHOW[n] ?? n, iso3: byIso2.get(cc).iso3, admin: adm.get(`${cc}.${pick.a1}`) ?? '',
      lat: +pick.lat.toFixed(4), lon: +pick.lon.toFixed(4), pop: metro?.pop ?? pick.pop, elev: pick.dem, tz: pick.tz, capital: i === 0,
    })
  })
}
if (missing.length) throw new Error(`cities not found: ${missing.join(', ')}`)
out('internal/geo/data/cities.json', Buffer.from(JSON.stringify(theatreCities)))

// Every other country can be added to the watched ones: its capital, then the
// largest cities that are not suburbs of one already chosen.
const area = new Map()
for (let y = 0; y < H; y++) {
  const cell = ((40075 / W) * (20004 / H)) * Math.cos(((90 - ((y + 0.5) / H) * 180) * Math.PI) / 180)
  for (let x = 0; x < W; x++) if (grid[y * W + x]) area.set(grid[y * W + x], (area.get(grid[y * W + x]) ?? 0) + cell)
}
const apart = (a, b) => {
  const r = Math.PI / 180, s = Math.sin(((b.lat - a.lat) * r) / 2) ** 2 + Math.cos(a.lat * r) * Math.cos(b.lat * r) * Math.sin(((b.lon - a.lon) * r) / 2) ** 2
  return 12742 * Math.asin(Math.sqrt(s))
}
// Where GeoNames writes a name in the language of the country but English has its own.
const ENGLISH = {
  'Köln': 'Cologne', 'München': 'Munich', 'Nürnberg': 'Nuremberg', 'Zürich': 'Zurich', 'Genève': 'Geneva', 'Göteborg': 'Gothenburg', Sevilla: 'Seville', 'Kraków': 'Krakow', 'Al Başrah al Qadīmah': 'Basra', Dnipro: 'Dnipro',
}
const towns = []
for (const c of countries) {
  if (!c.iso2 || THEATRES[c.iso2] || byIso2.get(c.iso2) !== c) continue
  const least = Math.min(60, Math.max(20, 0.045 * Math.sqrt(area.get(c.id) ?? 0)))
  const pool = cities.filter((x) => x.cc === c.iso2 && !['PPLX', 'PPLH', 'PPLW', 'PPLQ'].includes(x.code)).sort((a, b) => (b.code === 'PPLC') - (a.code === 'PPLC') || b.pop - a.pop)
  const chosen = []
  for (const x of pool) if (chosen.length < 12 && chosen.every((y) => y.name !== x.name && apart(x, y) >= least)) chosen.push(x)
  for (const x of chosen)
    towns.push({ id: x.id, name: ENGLISH[x.name] ?? x.name, iso3: c.iso3, admin: adm.get(`${c.iso2}.${x.a1}`) ?? '', lat: +x.lat.toFixed(4), lon: +x.lon.toFixed(4), pop: x.pop, elev: x.dem, tz: x.tz, capital: x.code === 'PPLC' })
}
out('internal/geo/data/towns.json.gz', zlib.gzipSync(JSON.stringify(towns), { level: 9 }))
console.log(`  ${towns.length} towns in ${new Set(towns.map((t) => t.iso3)).size} other countries`)

// To say where a fire or a storm is: the largest town in each square degree.
// A finer net would name villages that nobody has heard of.
const nearby = new Map()
for (const c of [...cities].sort((a, b) => (b.code === 'PPLC') - (a.code === 'PPLC') || b.pop - a.pop)) {
  const key = `${c.cc} ${Math.floor(c.lat)} ${Math.floor(c.lon)}`
  if (!nearby.has(key) && byIso2.has(c.cc) && !['PPLX', 'PPLH', 'PPLW', 'PPLQ'].includes(c.code)) nearby.set(key, c)
}
const shown = new Map(theatreCities.map((c) => [c.id, c.name]))
const spots = [...nearby.values()]
  .map((c) => [shown.get(c.id) ?? ENGLISH[c.name] ?? c.name, +c.lat.toFixed(2), +c.lon.toFixed(2), byIso2.get(c.cc).iso3])
  .sort((a, b) => (a[3] < b[3] ? -1 : a[3] > b[3] ? 1 : a[1] - b[1] || a[2] - b[2]))
out('internal/geo/data/spots.json.gz', zlib.gzipSync(JSON.stringify(spots), { level: 9 }))
console.log(`  ${spots.length} towns to describe a place by`)

// ---------------------------------------------------------------- gazetteer
// Names that are also everyday English words would geolocate half the news.
const AMBIGUOUS = new Set(
  ('nice reading mobile orange bath most police split man same van batman sale bar of and the call central western eastern northern southern ' +
    'north south east west island islands province region capital district union victoria santiago george nelson hamilton george town york ' +
    'lima leon salem troy florence paris texas buy date fuel china lake march may male deal surprise bay santa san los las el la best ' +
    'imperial independence aurora richmond lincoln jackson carson franklin cary temple providence concord commerce peoria gary hope ' +
    'progress liberty university enterprise normal rugby derby lancaster chester sunrise plantation miramar weston davie roman ' +
    'home delta star savage battle creek king queen prince hue bo ho po ube tula orel mary regular golden summit opportunity mission ' +
    'pharr tracy vista clinton warren sterling heights troy grant logan marion florence salem macon marina peace central river').split(' '),
)
const theatre2 = new Set(Object.keys(THEATRES))
const places = []
const taken = new Map()
for (const c of [...cities].sort((a, b) => b.pop - a.pop)) {
  const min = theatre2.has(c.cc) ? 100_000 : 300_000
  if (c.pop < min && c.code !== 'PPLC') continue
  const key = norm(c.ascii)
  if (key.length < 4 || AMBIGUOUS.has(key) || taken.has(key)) continue
  taken.set(key, 1)
  places.push([key, +c.lat.toFixed(3), +c.lon.toFixed(3), byIso2.get(c.cc)?.iso3 ?? '', 'c'])
}
for (const t of theatreCities) {
  const key = norm(t.name)
  if (!taken.has(key) && key.length >= 4) taken.set(key, 1), places.push([key, t.lat, t.lon, t.iso3, 'c'])
}
// Provinces and states, placed at the population-weighted centre of their towns.
const centres = new Map()
for (const c of cities) {
  const k = `${c.cc}.${c.a1}`
  const m = centres.get(k) ?? { w: 0, lat: 0, lon: 0 }
  m.w += c.pop + 1
  m.lat += c.lat * (c.pop + 1)
  m.lon += c.lon * (c.pop + 1)
  centres.set(k, m)
}
for (const [code, name] of adm) {
  const m = centres.get(code)
  if (!m || !name) continue
  const key = norm(name).replace(/ (province|region|state|oblast|krai|governorate|department|district|prefecture)$/, '')
  if (key.length < 5 || AMBIGUOUS.has(key) || taken.has(key)) continue
  const cc = code.slice(0, 2)
  if (!theatre2.has(cc) && m.w < 1_500_000) continue
  taken.set(key, 1)
  places.push([key, +(m.lat / m.w).toFixed(3), +(m.lon / m.w).toFixed(3), byIso2.get(cc)?.iso3 ?? '', 'a'])
}
out('internal/geo/data/gazetteer.json.gz', zlib.gzipSync(JSON.stringify(places), { level: 9 }))
console.log(`  ${countries.length} countries, ${theatreCities.length} theatre cities, ${places.length} gazetteer names`)
for (const cc of Object.keys(THEATRES)) {
  const iso = byIso2.get(cc).iso3
  console.log(' ', iso, theatreCities.filter((c) => c.iso3 === iso).map((c) => `${c.name}(${Math.round(c.pop / 1000)}k)`).join(' '))
}
