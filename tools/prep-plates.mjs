// Packs the boundaries of the tectonic plates for the globe.
//
//   node tools/prep-plates.mjs [PB2002_boundaries.json]
//
// Input, downloaded unless a file is given: Peter Bird's model PB2002 (2003,
// doi 10.1029/2001GC000252) as GeoJSON by Hugo Ahlenius and Nordpil,
// https://github.com/fraxen/tectonicplates, ODC-BY 1.0.
//
// Output: web/public/geo/plates.bin. Two counts of segments (subduction zones,
// then all others), followed by the segments as longitude and latitude pairs
// in 1/32767 of 180 degrees.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const URL = 'https://raw.githubusercontent.com/fraxen/tectonicplates/master/GeoJSON/PB2002_boundaries.json'
const text = process.argv[2] ? fs.readFileSync(process.argv[2], 'utf8') : await (await fetch(URL)).text()
const { features } = JSON.parse(text)
if (features.length < 200) throw new Error(`only ${features.length} boundaries`)

const groups = [[], []]
for (const f of features) {
  const to = groups[f.properties.Type === 'subduction' ? 0 : 1]
  const pts = f.geometry.coordinates
  for (let i = 1; i < pts.length; i++) {
    const [a, b] = [pts[i - 1], pts[i]]
    // Both ends on the same side of the date line. The globe draws straight on.
    const lon = b[0] - a[0] > 180 ? b[0] - 360 : b[0] - a[0] < -180 ? b[0] + 360 : b[0]
    // Long steps are bent along the ground, or they would cut through the Earth.
    const n = Math.max(1, Math.ceil(Math.hypot(lon - a[0], b[1] - a[1]) / 1.5))
    for (let k = 0; k < n; k++) {
      const at = (t) => [a[0] + (lon - a[0]) * t, a[1] + (b[1] - a[1]) * t]
      to.push([...at(k / n), ...at((k + 1) / n)])
    }
  }
}
const pack = (v) => Math.max(-32767, Math.min(32767, Math.round((v / 180) * 32767)))
const wrap = (seg) => (seg[0] > 180 || seg[2] > 180 ? [seg[0] - 360, seg[1], seg[2] - 360, seg[3]] : seg[0] < -180 || seg[2] < -180 ? [seg[0] + 360, seg[1], seg[2] + 360, seg[3]] : seg)
const all = groups.flat().map(wrap)
const out = Buffer.alloc(8 + all.length * 8)
out.writeUInt32LE(groups[0].length, 0)
out.writeUInt32LE(groups[1].length, 4)
all.forEach((seg, i) => seg.forEach((v, k) => out.writeInt16LE(pack(v), 8 + i * 8 + k * 2)))
fs.writeFileSync(path.join(ROOT, 'web/public/geo/plates.bin'), out)
console.log(`plates.bin: ${groups[0].length} segments of subduction, ${groups[1].length} others, ${(out.length / 1024).toFixed(0)} KB`)
