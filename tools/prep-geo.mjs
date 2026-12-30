// Builds the compact geographic datasets GIOS ships with.
//
//   node tools/prep-geo.mjs [rawDir]
//
// Inputs (downloaded once into rawDir, both free to use):
//   Natural Earth 1:50m vectors  - public domain
//   GeoNames cities15000/admin1/admin2 - CC BY 4.0
//
// Outputs:
//   internal/geo/data/countries.json.gz  polygons + names, for point-in-country lookup
//   internal/geo/data/cities.json        the 276 theatre cities (23 countries x 12)
//   internal/geo/data/towns.json.gz      up to 12 cities of every other country, for those that the reader adds
//   internal/geo/data/spots.json.gz      the largest town of every square degree, to say where something is
//   internal/geo/data/gazetteer.json.gz  names of places, to locate headlines and weather warnings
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

const [countriesRaw, admin1Raw, citiesZip, admin1Names, admin2Names] = await Promise.all([
  raw('ne50/d.json', `${NE}/ne_50m_admin_0_countries.geojson`),
  raw('adm1l/d.json', `${NE}/ne_50m_admin_1_states_provinces_lines.geojson`),
  raw('cities/d.zip', `${GN}/cities15000.zip`),
  raw('cities/admin1.txt', `${GN}/admin1CodesASCII.txt`),
  raw('cities/admin2.txt', `${GN}/admin2Codes.txt`),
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
// GeoNames writes how a name sounds; newspapers leave that out: Najrān, Ōsaka.
const plain = (s, cc) => s.replace('–', '-').normalize('NFD').replace(['TR', 'AZ', 'TM', 'CY'].includes(cc) ? /[\u0304\u0323\u0331]/g : /[\u0304\u0323\u0331]|(?<=[hstdz])\u0327/gi, '').normalize('NFC')
const lines = (buf) => buf.toString('utf8').split('\n').filter(Boolean).map((l) => l.trimEnd().split('\t'))
// Provinces by the names that English uses, where GeoNames has others.
const PROVINCE = {
  'AR.Buenos Aires F.D.': 'Buenos Aires', 'AR.Cordoba': 'Córdoba', 'AR.Entre Rios': 'Entre Ríos', 'AR.Neuquen': 'Neuquén', 'AR.Rio Negro': 'Río Negro', 'AR.Tucuman': 'Tucumán',
  'BA.Federation of B&H': 'Federation of Bosnia and Herzegovina', 'BA.Srpska': 'Republika Srpska', 'BD.Barisal Division': 'Barishal Division', 'BD.Chittagong': 'Chattogram',
  'DE.Baden-Wurttemberg': 'Baden-Württemberg', 'DE.Rheinland-Pfalz': 'Rhineland-Palatinate', 'DE.State of Berlin': 'Berlin',
  'ET.Bīnshangul Gumuz': 'Benishangul-Gumuz', 'ET.Central Ethiopia Regional State': 'Central Ethiopia', 'ET.Oromiya': 'Oromia', 'ET.South Ethiopia Regional State': 'South Ethiopia', "ET.South West Ethiopia Peoples' Region": 'South West Ethiopia',
  'FR.New Aquitaine': 'Nouvelle-Aquitaine', 'IT.Basilicate': 'Basilicata', 'IT.The Marches': 'Marche',
  'KR.Chungcheongnam-do': 'South Chungcheong', 'KR.Gangwon-do': 'Gangwon', 'KR.Gyeonggi-do': 'Gyeonggi', 'KR.Gyeongsangbuk-do': 'North Gyeongsang', 'KR.Gyeongsangnam-do': 'South Gyeongsang', 'KR.Jeju-do': 'Jeju',
  'KR.Jeollabuk-do': 'North Jeolla', 'KR.Jeollanam-do': 'South Jeolla', 'KR.Sejong-si': 'Sejong', 'MX.México': 'State of Mexico', 'NG.FCT': 'Federal Capital Territory',
  'RU.Adygeya Republic': 'Adygea', 'RU.Altai': 'Altai Republic', 'RU.Arkhangelskaya': 'Arkhangelsk', 'RU.Buryatiya Republic': 'Buryatia', 'RU.Chuvash Republic': 'Chuvashia', 'RU.Ingushetiya Republic': 'Ingushetia',
  'RU.Kabardino-Balkariya Republic': 'Kabardino-Balkaria', 'RU.Kalmykiya Republic': 'Kalmykia', 'RU.Karachayevo-Cherkesiya Republic': 'Karachay-Cherkessia', 'RU.Khakasiya Republic': 'Khakassia', 'RU.Kuzbass': 'Kemerovo',
  "RU.Leningradskaya Oblast'": 'Leningrad Oblast', 'RU.Mariy-El Republic': 'Mari El', 'RU.Mordoviya Republic': 'Mordovia', 'RU.Republic of Tyva': 'Tuva', 'RU.Udmurtiya Republic': 'Udmurtia', 'RU.Zabaykalskiy (Transbaikal) Kray': 'Zabaykalsky',
  "SA.'Asir Region": 'Asir', 'SA.Al-Qassim Region': 'Qassim', 'TR.Canakkale': 'Çanakkale',
}
const theirs = new Map(lines(admin1Names).map((c) => [c[0], plain(c[1], c[0].slice(0, 2))]))
const adm = new Map(lines(admin1Names).map((c) => [c[0], PROVINCE[`${c[0].slice(0, 2)}.${c[1]}`] ?? PROVINCE[`${c[0].slice(0, 2)}.${c[2]}`] ?? theirs.get(c[0])]))
const cities = lines(unzipSingle(citiesZip))
  .map((c) => ({
    id: +c[0],
    name: plain(c[1], c[8]),
    ascii: c[2],
    alt: c[3],
    lat: +c[4],
    lon: +c[5],
    code: c[7],
    cc: c[8],
    a1: c[10],
    a2: c[11],
    pop: +c[14],
    dem: +c[16],
    tz: c[17],
  }))

// The ten countries with the most people and the rest of the G20, twelve cities
// each: the capital, the largest metros, then places chosen so every hazard
// zone has a sensor.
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
  TR: ['Ankara', 'Istanbul', 'Izmir', 'Bursa', 'Antalya', 'Adana', 'Gaziantep', 'Konya', 'Diyarbakir', 'Erzurum', 'Trabzon', 'Van'],
  DE: ['Berlin', 'Hamburg', 'Munich', 'Cologne', 'Frankfurt am Main', 'Stuttgart', 'Dortmund', 'Leipzig', 'Dresden', 'Nuremberg', 'Hanover', 'Rostock'],
  GB: ['London', 'Birmingham', 'Manchester', 'Leeds', 'Glasgow', 'Edinburgh', 'Cardiff', 'Belfast', 'Newcastle upon Tyne', 'Norwich', 'Plymouth', 'Aberdeen'],
  FR: ['Paris', 'Marseille', 'Lyon', 'Toulouse', 'Nice', 'Nantes', 'Strasbourg', 'Bordeaux', 'Lille', 'Brest', 'Clermont-Ferrand', 'Ajaccio'],
  ZA: ['Pretoria', 'Johannesburg', 'Cape Town', 'Durban', 'Gqeberha', 'Bloemfontein', 'East London', 'Polokwane', 'Mbombela', 'Rustenburg', 'Kimberley', 'Upington'],
  IT: ['Rome', 'Milan', 'Naples', 'Turin', 'Palermo', 'Genoa', 'Bologna', 'Florence', 'Bari', 'Catania', 'Venice', 'Cagliari'],
  KR: ['Seoul', 'Busan', 'Incheon', 'Daegu', 'Daejeon', 'Gwangju', 'Suwon', 'Ulsan', 'Jeonju', 'Pohang', 'Gangneung', 'Jeju City'],
  AR: ['Buenos Aires', 'Cordoba', 'Rosario', 'Mar del Plata', 'San Miguel de Tucuman', 'Salta', 'Mendoza', 'Corrientes', 'Bahia Blanca', 'Neuquen', 'Comodoro Rivadavia', 'Ushuaia'],
  CA: ['Ottawa', 'Toronto', 'Montreal', 'Vancouver', 'Calgary', 'Edmonton', 'Winnipeg', 'Quebec', 'Halifax', 'Saskatoon', "St. John's", 'Yellowknife'],
  SA: ['Riyadh', 'Jeddah', 'Mecca', 'Medina', 'Dammam', 'Buraydah', 'Tabuk', "Ha'il", 'Najran', 'Abha', 'Arar', 'Jizan'],
  AU: ['Canberra', 'Sydney', 'Melbourne', 'Brisbane', 'Perth', 'Adelaide', 'Hobart', 'Townsville', 'Cairns', 'Darwin', 'Alice Springs', 'Karratha'],
}
const SHOW = {
  'New York City': 'New York', 'Rostov-na-Donu': 'Rostov-on-Don', "Mek'ele": 'Mekelle', Nazret: 'Adama', 'Leon de los Aldama': 'León',
  'Acapulco de Juarez': 'Acapulco', Comilla: 'Cumilla', Jessore: 'Jashore', Bogra: 'Bogura', Brasilia: 'Brasília', 'Sao Paulo': 'São Paulo',
  Belem: 'Belém', Cuiaba: 'Cuiabá', Merida: 'Mérida', Cancun: 'Cancún', 'New Delhi': 'Delhi', 'Petropavlovsk-Kamchatsky': 'Petropavlovsk-K.',
  'Frankfurt am Main': 'Frankfurt', 'Newcastle upon Tyne': 'Newcastle', 'Jeju City': 'Jeju', Cordoba: 'Córdoba', 'San Miguel de Tucuman': 'Tucumán',
  'Bahia Blanca': 'Bahía Blanca', Neuquen: 'Neuquén', Quebec: 'Quebec City', Jizan: 'Jazan',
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
  'Köln': 'Cologne', 'München': 'Munich', 'Nürnberg': 'Nuremberg', 'Zürich': 'Zurich', 'Genève': 'Geneva', 'Göteborg': 'Gothenburg', Sevilla: 'Seville', 'Kraków': 'Krakow', 'Al Basrah al Qadimah': 'Basra', Dnipro: 'Dnipro',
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
// A name can belong to several places, or be a word, a person or a company as
// well. So every name carries how far it can be trusted:
//   0  anywhere: a headline that has it means this place
//   1  at home: only where a newsroom of that country writes it
//   2  in a list of areas, as weather services add them to their warnings
// The largest place of a name has it for the world, the others keep it at home.

/** The same folding as geo.Fold: small letters without accents or apostrophes. */
const LETTERS = { ı: 'i', ø: 'o', ł: 'l', đ: 'd', ß: 'ss', æ: 'ae', œ: 'oe' }
const fold = (s) => s.toLowerCase().replace(/[ıøłđßæœ]/g, (x) => LETTERS[x]).normalize('NFD').replace(/[\u0300-\u036f\u2018\u2019\u02bb'`]/g, '')
const words = (s) => new Set(s.split(/\s*,\s*/).map((x) => x.trim()))

// Only in lists of areas: everyday words, names of people and companies.
const WORDS = words(`nice, reading, mobile, orange, bath, most, police, split, man, same, van, batman, ota, sale, bar, of, and, the, call, central, western, eastern, northern, southern,
  north, south, east, west, north west, island, islands, province, region, capital, district, union, santiago, george, nelson, hamilton, york, leon, salem, troy, florence, buy, date, fuel, china,
  lake, march, may, male, deal, surprise, bay, santa, san, los, las, el, la, best, imperial, independence, aurora, richmond, lincoln, jackson, carson, franklin, cary, temple, providence,
  concord, commerce, peoria, gary, hope, progress, liberty, university, enterprise, normal, rugby, derby, lancaster, chester, sunrise, plantation, miramar, weston, davie, roman, home,
  delta, star, savage, battle, creek, king, queen, prince, hue, tula, orel, mary, regular, golden, summit, opportunity, mission, pharr, tracy, vista, clinton, warren, sterling, heights, grant,
  logan, marion, macon, marina, peace, river, free, federal, national, national capital, nacional, centre, littoral, maritime, metropolitan, coast, golfe, oral, pest, buda, samba, bimbo, the valley, high point,
  brandon, chandler, charlotte, clovis, corona, cypress, downey, durham, edison, elgin, elizabeth, eugene, everett, garland, gilbert, gravesend, hampton, hayward, henderson, hollywood, irving, kent,
  klein, koreatown, chinatown, centennial, madison, mckinney, meads, montgomery, norman, paradise, queens, richardson, savannah, thornton, tyler, worcester,
  anand, hassan, banda, chanda, mango, puri, kalyan, loni, metro, negara, pare, batu, moro, americana, assis, franca, gama, guara, leme, mage, santana, santos, serra, salto, timon,
  hidalgo, salamanca, toyota, hitachi, fuji, honcho, saga, sakura, noda, ueda, fukuyama, kawasaki, ikeda, izumi, koga, handa, taito, sano, kani, matsumoto, vladimir, marino, artem,
  roma, napoli, torino, sevilla, dali, hangu, nada, bole, jian, shangri-la, adama, arabi, hail, al jawf, northern borders, agri, fatih, konak, halle, hagen, hamm, trier, archway, barking, bedford, blackburn, bolton, brent,
  chesterfield, dudley, harrow, hull, mansfield, newport, poole, preston, slough, surrey, sutton, wakefield, saint peters, st helens, angers, tours, nancy, brittany, orleans, brest, alexandra, athlone,
  brits, centurion, kimberley, motherwell, nigel, orkney, queenstown, springs, belgrano, concordia, formosa, la rioja, merlo, moreno, rawson, san luis, san miguel, san rafael, rio negro, chaco,
  ajax, burlington, dartmouth, gloucester, langley, levis, milton, newton, red deer, regina, richmond hill, terrebonne, thornhill, vaughan, waterloo, whalley, whitby, st. johns,
  acre, lara, para, afar, baki, hub, douglas, stanley, kennedy, bello, soledad, santander, pereira, bolivar, miranda, valenzuela, carrefour, armenia, jamestown`)
// A newsroom of the country means the place, others may not.
const AT_HOME = words(`rivers, plateau, victoria, darwin, newcastle, georgia, windsor, mendoza, cordoba, santa fe, brittany, central coast, east london, kimberley, durham, kent, surrey, hull,
  newport, brest, regina, st. johns, bolton, preston, gloucester, worcester, para, acre`)
// Better known than a larger place of the same name.
const KNOWN = { valencia: 'ES', 'san juan': 'PR' }
// Where the province of that name is meant far more often.
const NOT_THE_TOWN = words('ZA mpumalanga, CA quebec')
// More names, as people or weather services write them.
const ALSO = {
  Bengaluru: 'Bangalore', Kyiv: 'Kiev', Gqeberha: 'Port Elizabeth', Mbombela: 'Nelspruit', Hanover: 'Hannover', Mecca: 'Makkah', Medina: 'Madinah', Yangon: 'Rangoon', Busan: 'Pusan',
  'Kingston upon Hull': 'Hull', 'Halle (Saale)': 'Halle', Hanoi: 'Ha Noi', Munich: 'München', Cologne: 'Köln', Nuremberg: 'Nürnberg', Rome: 'Roma', Milan: 'Milano', Naples: 'Napoli', Turin: 'Torino',
  Genoa: 'Genova', Florence: 'Firenze', Venice: 'Venezia', Seville: 'Sevilla', Geneva: 'Genève', Gothenburg: 'Göteborg',
}
const PROVINCE_ALSO = {
  'IT.Piedmont': 'Piemonte', 'IT.Sicily': 'Sicilia', 'IT.Tuscany': 'Toscana', 'IT.Lombardy': 'Lombardia', 'IT.Apulia': 'Puglia', 'IT.Sardinia': 'Sardegna', 'IT.Aosta Valley': "Valle d'Aosta", 'IT.Emilia-Romagna': 'Emilia e Romagna',
  'IT.Trentino-Alto Adige': 'Trentino|Alto Adige|South Tyrol', 'DE.Bavaria': 'Bayern', 'DE.Saxony': 'Sachsen', 'DE.Lower Saxony': 'Niedersachsen', 'DE.Hesse': 'Hessen', 'DE.Thuringia': 'Thüringen',
  'DE.North Rhine-Westphalia': 'Nordrhein-Westfalen', 'DE.Saxony-Anhalt': 'Sachsen-Anhalt', 'CA.Prince Edward Island': 'P.E.I.', 'CA.Newfoundland and Labrador': 'Newfoundland|Labrador',
  'CA.British Columbia': 'Vancouver Island|Metro Vancouver', 'SA.Al Jawf': 'Jowf', 'SA.Al Bahah': 'Bahah|Baha', 'SA.Eastern Province': 'Eastern region', 'SA.Northern Borders Region': 'Northern Borders',
  'RU.Chechnya': 'Chechen', 'RU.Kabardino-Balkaria': 'Kabardino-Balkar', 'RU.Karachay-Cherkessia': 'Karachay-Cherkess', 'RU.North Ossetia-Alania': 'North Ossetia', 'RU.Primorye': 'Primorsky', 'RU.Sakha': 'Yakutia', 'RU.Udmurtia': 'Udmurt',
  'RU.Zabaykalsky': 'Transbaikal|Trans-Baikal|Zabaikalsky', 'RU.Khanty-Mansia': 'Khanty-Mansi|Khanty-Mansiysk', 'US.Washington': 'Washington State',
}
const KIND = / (province|region|state|oblast|krai|kray|governorate|department|district|prefecture|division|county|republic)$/i
// Without that word, these say nothing.
const VAGUE = words('central, western, eastern, northern, southern, north, south, east, west, north west, free, federal, national, national capital, northern borders, capital, delta, altai, moscow, leningrad, jewish autonomous')

const provinces = [''] // by their names in English
const provinceAt = new Map()
/** The number of a province, by GeoNames' code. */
function province(code) {
  if (!provinceAt.has(code)) {
    const full = (adm.get(code) ?? '').replace(/^Republic of /, ''), short = full.replace(KIND, '')
    provinceAt.set(code, full ? provinces.push(VAGUE.has(fold(short)) ? full : short) - 1 : 0)
  }
  return provinceAt.get(code)
}
const names = new Map() // by country and name: the city if there is one, else the province
const RANK = { city: 0, province: 1, area: 2, town: 3 }
function name(cc, text, x) {
  const key = fold(text), id = `${cc} ${key}`, old = names.get(id)
  if (key.length < 3 || (NOT_THE_TOWN.has(id) && x.kind === 'city')) return
  const w = Math.max(x.w, old && old.kind !== 'town' ? old.w : 0)
  if (old && (RANK[old.kind] < RANK[x.kind] || (old.kind === x.kind && old.w >= x.w))) old.w = x.kind === 'town' ? old.w : w
  else names.set(id, { ...x, cc, key, w })
}
const ours = new Set(theatreCities.map((t) => t.id))
for (const t of theatreCities) {
  const c = cities.find((x) => x.id === t.id)
  for (const n of [t.name, c.name, c.ascii, ...(ALSO[t.name]?.split('|') ?? [])]) name(c.cc, n, { kind: 'city', show: t.name, lat: t.lat, lon: t.lon, w: t.pop, a: province(`${c.cc}.${c.a1}`) })
}
// Every town of 15,000 is worth knowing where a weather service lists them.
const LISTS = ['CN', 'RU', 'DE', 'IT', 'KR', 'SA', 'CA', 'TR', 'ZA', 'AR', 'GB', 'MX', 'BR', 'JP', 'IN']
for (const c of cities) {
  if (['PPLH', 'PPLW', 'PPLQ'].includes(c.code) || ours.has(c.id)) continue
  const big = c.pop >= (THEATRES[c.cc] ? 100_000 : 300_000) || c.code === 'PPLC'
  if (!big && (!LISTS.includes(c.cc) || c.code === 'PPLX')) continue
  let show = (ENGLISH[c.name] ?? c.name).replace(/^City of /, '')
  if (c.cc === 'KR') show = show.replace(/(-si| City)$/, '')
  for (const n of [show, c.name, c.ascii, ...((ALSO[show] ?? ALSO[c.name])?.split('|') ?? [])]) name(c.cc, n, { kind: big ? 'city' : 'town', show, lat: c.lat, lon: c.lon, w: c.pop, a: province(`${c.cc}.${c.a1}`) })
}
/** Where most people of an area live: the middle of its towns, by their size. */
function middles(codeOf) {
  const m = new Map()
  for (const c of cities) {
    const code = codeOf(c), x = m.get(code) ?? { w: 0, lat: 0, lon: 0 }
    m.set(code, { w: x.w + c.pop + 1, lat: x.lat + c.lat * (c.pop + 1), lon: x.lon + c.lon * (c.pop + 1) })
  }
  return new Map([...m].map(([k, x]) => [k, { w: x.w, lat: x.lat / x.w, lon: x.lon / x.w }]))
}
const middle = middles((c) => `${c.cc}.${c.a1}`)
middle.set('CA.14', { w: 1, lat: 63.75, lon: -68.52 }) // Nunavut, for its capital is smaller than any town here
for (const code of adm.keys()) {
  const m = middle.get(code), cc = code.slice(0, 2)
  if (!m) continue
  const a = province(code)
  const small = !THEATRES[cc] && m.w < 1_500_000 // of these, only the lists of areas speak
  for (const n of [provinces[a], adm.get(code), theirs.get(code), ...(PROVINCE_ALSO[`${cc}.${provinces[a]}`]?.split('|') ?? [])]) name(cc, n, { kind: 'province', show: provinces[a], ...m, a, ...(small && { reach: 2 }) })
}
// The smaller areas that weather services and newsrooms of these countries name.
const AREAS = { FR: 2, ZA: 2, GB: 1 }
const AREA = { 'Upper Garonne': 'Haute-Garonne', 'Upper Corsica': 'Haute-Corse', 'South Corsica': 'Corse-du-Sud', "Cote d'Or": "Côte-d'Or" }
// The regions of the British and the Russian weather service.
const REGIONS = {
  'GB.SCT': { Highlands: [57.5, -5], Grampian: [57.3, -2.7], Tayside: [56.6, -3.6], Strathclyde: [55.9, -4.9], Lothian: [55.9, -3.1], Orkney: [59, -3], Shetland: [60.3, -1.3], 'SW Scotland': [55, -4], 'Dumfries': [55.1, -3.6] },
  'GB.ENG': { 'North East England': [55, -1.7], 'North West England': [54, -2.8], Yorkshire: [53.9, -1.3], Humber: [53.7, -0.3], 'East Midlands': [52.9, -0.9], 'East of England': [52.3, 0.5], 'South East England': [51.3, -0.4], 'South West England': [50.9, -3.4] },
  'RU.91': { Taymyrskiy: [72, 95], Turukhanskiy: [65.8, 88] }, 'RU.64': { Kuril: [47, 152] }, 'RU.06': { 'Novaya Zemlya': [74, 57], 'Novay Zemly': [74, 57] },
}
const within = middles((c) => `${c.cc}.${c.a1}.${c.a2}`)
for (const [code, text] of lines(admin2Names)) {
  const cc = code.slice(0, 2), up = code.slice(0, code.lastIndexOf('.')), m = within.get(code) ?? middle.get(up)
  if (!AREAS[cc] || !m) continue
  const show = AREA[text] ?? text.replace(/^(Département (de la |de l'|du |des |de )|City of |Borough of |Royal Borough of |District of |Sir )/, '').replace(/( District| Metropolitan)? Municipality$| District$/, '')
  name(cc, show, { kind: 'area', show, ...m, a: province(up), reach: AREAS[cc] })
}
for (const [code, l] of Object.entries(REGIONS)) for (const [show, [lat, lon]] of Object.entries(l)) name(code.slice(0, 2), show, { kind: 'area', show, lat, lon, w: 1, a: province(code), reach: code.startsWith('GB') ? 1 : 2 })

const first = new Map() // who has a name for the world
for (const p of names.values())
  if (p.kind !== 'town' && p.kind !== 'area' && (KNOWN[p.key] ?? p.cc) === p.cc && p.w > (first.get(p.key)?.w ?? 0)) first.set(p.key, p)
const reach = (p) => {
  if (p.kind === 'town') return 2
  if (AT_HOME.has(p.key)) return 1
  return p.reach ?? (WORDS.has(p.key) ? 2 : p.key.length > 3 && first.get(p.key) === p ? 0 : 1)
}
const gazetteer = [...names.values()]
  .map((p) => [p.show, +p.lat.toFixed(3), +p.lon.toFixed(3), byIso2.get(p.cc)?.iso3 ?? '', reach(p), p.a, ...(fold(p.show) === p.key ? [] : [p.key])])
  .sort((a, b) => (a[3] < b[3] ? -1 : a[3] > b[3] ? 1 : a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0))
out('internal/geo/data/gazetteer.json.gz', zlib.gzipSync(JSON.stringify({ provinces, places: gazetteer }), { level: 9 }))
console.log(`  ${gazetteer.length} names: ${[0, 1, 2].map((r) => `${gazetteer.filter((p) => p[4] === r).length} of reach ${r}`).join(', ')}; ${provinces.length - 1} provinces`)
for (const cc of Object.keys(THEATRES)) {
  const iso = byIso2.get(cc).iso3
  console.log(' ', iso, theatreCities.filter((c) => c.iso3 === iso).map((c) => `${c.name}(${Math.round(c.pop / 1000)}k)`).join(' '))
}
if (process.argv[3] === '-v') // the names that several countries share, to look over
  for (const p of first.values()) {
    const rest = [...names.values()].filter((q) => q.key === p.key && q !== p && q.kind !== 'town' && q.kind !== 'area')
    if (rest.length) console.log(`  ${p.show}: ${p.cc} ${Math.round(p.w / 1000)}k rather than ${rest.map((q) => `${q.cc} ${Math.round(q.w / 1000)}k`).join(', ')}`)
  }
