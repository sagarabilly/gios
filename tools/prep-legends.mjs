// Builds web/src/lib/legends.json: the colour scales of NASA's satellite
// overlays, condensed from the colour maps that NASA publishes with them.
//
//   node tools/prep-legends.mjs <cache folder>

import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { existsSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const cache = process.argv[2]
if (!cache) {
  console.error('usage: node tools/prep-legends.mjs <cache folder>')
  process.exit(2)
}

const MAPS = {
  sst: 'GHRSST_Sea_Surface_Temperature_Anomalies',
  seaice: 'GHRSST_Sea_Ice_Concentration',
  rain: 'GPM_Precipitation_Rate',
  haze: 'MODIS_Combined_Value_Added_AOD',
  smoke: 'OMPS_Aerosol_Index',
  so2: 'OMPS_SO2_Middle_Troposphere',
  snow: 'MODIS_NDSI_Snow_Cover',
  green: 'MODIS_NDVI',
  soil: 'SMAP_Analyzed_Soil_Moisture',
  land: 'MODIS_Land_Surface_Temp',
  flood: 'MODIS_Flood',
  people: 'GPW_Population_Density_2020',
}

const attr = (s, name) => s.match(new RegExp(`\\b${name}="([^"]*)"`))?.[1].replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&').replace(/&#(\d+);/g, (_, n) => String.fromCodePoint(+n))
// "0.500 – 0.525" is a step of the scale; a reader needs only "0.5".
const short = s => (s.match(/^(\D*?)(-?[\d.]+)/) ? RegExp.$1 + String(+RegExp.$2) : s)
const kelvin = s => s.replace(/-?[\d.]+/, n => String(Math.round(+n - 273.15)))
const hex = rgb => '#' + rgb.split(',').map(x => (+x).toString(16).padStart(2, '0')).join('')

await mkdir(cache, { recursive: true })
const out = {}
for (const [key, file] of Object.entries(MAPS)) {
  const path = join(cache, file + '.xml')
  if (!existsSync(path)) {
    const r = await fetch(`https://gibs.earthdata.nasa.gov/colormaps/v1.3/${file}.xml`, { headers: { 'User-Agent': 'open-data-client/1.0' } })
    if (!r.ok) throw new Error(`${file}: ${r.status}`)
    await writeFile(path, await r.text())
  }
  const xml = await readFile(path, 'utf8')
  // The scale with the most steps is the measurement; the others mark "no data".
  const maps = [...xml.matchAll(/<ColorMap\b([^>]*)>([\s\S]*?)<\/ColorMap>/g)].map(m => {
    const legend = m[2].match(/<Legend\b([^>]*)>([\s\S]*?)<\/Legend>/)
    const steps = [...(legend?.[2] ?? '').matchAll(/<LegendEntry\b([^>]*)\/>/g)].map(e => ({ c: hex(attr(e[1], 'rgb')), l: attr(e[1], 'tooltip') ?? '', tick: attr(e[1], 'showTick') === 'true', label: attr(e[1], 'showLabel') === 'true' }))
    return { type: attr(legend?.[1] ?? '', 'type'), min: attr(legend?.[1] ?? '', 'minLabel'), max: attr(legend?.[1] ?? '', 'maxLabel'), units: attr(m[1], 'units') ?? '', steps }
  })
  if (key === 'flood') {
    out[key] = { kind: 'classes', steps: maps.flatMap(m => m.steps).map(s => [s.c, s.l]) }
    continue
  }
  const main = maps.sort((a, b) => b.steps.length - a.steps.length)[0]
  const n = Math.min(28, main.steps.length)
  const colors = Array.from({ length: n }, (_, i) => main.steps[Math.round((i * (main.steps.length - 1)) / (n - 1))].c)
  const labelled = main.steps.map((s, i) => ({ ...s, at: i / (main.steps.length - 1) })).filter(s => s.label || s.tick)
  out[key] = { kind: main.type === 'classification' ? 'classes' : 'ramp', units: main.units, min: short(main.min ?? main.steps[0].l), max: short(main.max ?? main.steps.at(-1).l), colors, ticks: labelled.filter((_, i, l) => l.length < 8 || i % Math.ceil(l.length / 7) === 0).map(s => [Math.round(s.at * 1000) / 1000, short(s.l)]) }
  if (out[key].units === 'K') Object.assign(out[key], { units: '°C', min: kelvin(out[key].min), max: kelvin(out[key].max), ticks: out[key].ticks.map(([a, l]) => [a, kelvin(l)]) })
}
await writeFile(join(root, 'web/src/lib/legends.json'), JSON.stringify(out, null, 1) + '\n')
for (const [k, v] of Object.entries(out)) console.log(k, v.kind, v.units ?? '', v.min ?? '', '…', v.max ?? '', (v.colors ?? v.steps).length, JSON.stringify(v.ticks ?? v.steps).slice(0, 170))
