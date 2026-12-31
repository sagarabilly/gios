// Writes THIRD-PARTY-NOTICES.txt: the licence of everything that ends up inside
// the program. Run it after changing a dependency; a test fails until you do.
//
//   node tools/notices.mjs
//
// Go modules are taken from what the compiler really links, on all three systems,
// and web packages from the lock file without the development tools.
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const go = (args, env = {}) => execFileSync('go', args, { cwd: root, encoding: 'utf8', env: { ...process.env, CGO_ENABLED: '0', ...env } }).trim()
const parts = [] // { name, version, home, text }

/** Every file in a folder that holds terms, put one after the other. */
function terms(dir) {
  const files = readdirSync(dir).filter((f) => /^(licen[cs]e|copying|copyright|notice|unlicense|patents)/i.test(f) && !/\.(go|js|ts)$/i.test(f)).sort()
  return files.map((f) => (files.length > 1 ? `[${f}]\n` : '') + readFileSync(join(dir, f), 'utf8').replace(/\r\n/g, '\n').replace(/[ \t]+$/gm, '').trim()).join('\n\n')
}

const goroot = go(['env', 'GOROOT'])
parts.push({ name: 'Go standard library and runtime', version: go(['env', 'GOVERSION']).replace('go', ''), home: 'https://go.dev/', text: terms(goroot) })

const mods = new Map()
for (const os of ['windows', 'linux', 'darwin']) {
  const out = go(['list', '-deps', '-f', '{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}', './cmd/gios'], { GOOS: os, GOARCH: 'amd64' })
  for (const l of out.split(/\r?\n/).filter(Boolean)) {
    const [name, version, dir] = l.split('\t')
    mods.set(name, { name, version, home: `https://pkg.go.dev/${name}`, text: terms(dir) })
  }
}
parts.push(...[...mods.values()].sort((a, b) => a.name.localeCompare(b.name)))

const lock = JSON.parse(readFileSync(join(root, 'web/package-lock.json'), 'utf8'))
for (const [path, p] of Object.entries(lock.packages).sort()) {
  if (!path || p.dev || p.optional || p.devOptional) continue
  const dir = join(root, 'web', path), name = path.replace(/^.*node_modules\//, '')
  if (!existsSync(dir)) throw new Error(`${name} is not installed. Run npm ci in web first.`)
  const own = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))
  parts.push({ name, version: p.version, home: `https://www.npmjs.com/package/${name}`, text: terms(dir) || `Licence: ${own.license}. The package carries no licence file.` })
}

const missing = parts.filter((p) => !p.text)
if (missing.length) throw new Error(`no licence found for ${missing.map((p) => p.name).join(', ')}`)

const line = '='.repeat(78)
const data = `Data inside the program

- Coasts, borders and country shapes: Natural Earth, public domain.
  https://www.naturalearthdata.com/
- Cities and place names: GeoNames, CC BY 4.0, shortened and repacked.
  https://www.geonames.org/  https://creativecommons.org/licenses/by/4.0/
- Plate boundaries: Peter Bird (2003), "An updated digital model of plate
  boundaries", Geochemistry Geophysics Geosystems 4(3), 1027. Converted by Hugo
  Ahlenius, Nordpil. Open Data Commons Attribution License, repacked.
  https://github.com/fraxen/tectonicplates  https://opendatacommons.org/licenses/by/1-0/
- Pictures of the Earth by day and by night, Blue Marble and Black Marble, and the
  colour scales of the satellite layers: NASA Global Imagery Browse Services.
  NASA does not stand behind this program.
- Airlines, airports and the routes behind call signs: standing data of the Virtual
  Radar Server community, CC0, repacked.
  https://github.com/vradarserver/standing-data
- Trading hours and holidays of stock exchanges: exchange_calendars, Copyright 2018
  Quantopian, Inc., under the Apache License 2.0, whose text is among the licences
  below. Turned into JSON, with corrections and more exchanges added.
  https://github.com/gerrymanoim/exchange_calendars
- Emergency numbers: GOV.UK travel advice (contains public sector information
  licensed under the Open Government Licence v3.0), ITU national number tables,
  Wikidata (CC0), and the official pages named beside each checked entry in
  internal/safety/numbers.json.

What the program fetches while it runs belongs to its sources. They and their
terms are listed in docs/sources.md and on the page About, Sources and thanks.
Several allow their free service only for personal, non-commercial use, so GIOS as
it stands must not be used commercially.`

// Packages with word-for-word the same terms share one copy of them.
const groups = new Map()
for (const p of parts) groups.set(p.text, [...(groups.get(p.text) ?? []), p])
const body = [...groups].map(([text, l]) => `${line}\n${l.map((p) => `${p.name} ${p.version}\n${p.home}`).join('\n')}\n${line}\n\n${text}\n`)
const out = `Third-party notices

GIOS itself is under the MIT licence, see LICENSE. It contains the software and
data below, each under its own terms. This file is written by tools/notices.mjs.

${data}

Software inside the program

${parts.map((p) => `- ${p.name} ${p.version}`).join('\n')}

${body.join('\n')}`
writeFileSync(join(root, 'THIRD-PARTY-NOTICES.txt'), out)
console.log(`${parts.length} parts, ${groups.size} different texts, ${Math.round(out.length / 1024)} KB`)
