// Turns web/public/icon.svg into the icon and version details Windows shows for
// GIOS.exe. The Go linker picks up the .syso file by its name.
//
//   node tools/icon.mjs
import { readFileSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const { chromium } = createRequire(join(root, 'web', 'package.json'))('playwright-core')
const svg = readFileSync(join(root, 'web/public/icon.svg'), 'utf8')
const release = /Version = "([\d.]+)"/.exec(readFileSync(join(root, 'internal/api/more.go'), 'utf8'))[1]
const [major, minor, patch] = release.split('.').map(Number)

const u16 = (...n) => { const b = Buffer.alloc(n.length * 2); n.forEach((v, i) => b.writeUInt16LE(v, i * 2)); return b }
const u32 = (...n) => { const b = Buffer.alloc(n.length * 4); n.forEach((v, i) => b.writeUInt32LE(v >>> 0, i * 4)); return b }
const pad = (b, to = 4) => Buffer.concat([b, Buffer.alloc((to - (b.length % to)) % to)])

// ------------------------------------------------------------------ pictures
const sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]
const browser = await chromium.launch({ channel: 'msedge' })
const page = await browser.newPage({ deviceScaleFactor: 1 })
const pngs = []
for (const s of sizes) {
  await page.setViewportSize({ width: s, height: s })
  await page.setContent(`<style>html,body{margin:0;background:transparent}svg{display:block;width:${s}px;height:${s}px}</style>${svg}`)
  pngs.push(await page.screenshot({ omitBackground: true }))
}
await browser.close()

// ----------------------------------------------------------- version details
/** One node of the version tree: length, value length, type, key, value, children. */
function node(key, value, isText, children = []) {
  const name = pad(Buffer.concat([u16(0, 0, 0), Buffer.from(key + '\0', 'utf16le')]))
  const v = value === null ? Buffer.alloc(0) : isText ? Buffer.from(value + '\0', 'utf16le') : value
  let b = Buffer.concat([name, v])
  for (const c of children) b = Buffer.concat([pad(b), c])
  b.writeUInt16LE(b.length, 0)
  b.writeUInt16LE(isText ? v.length / 2 : v.length, 2)
  b.writeUInt16LE(isText ? 1 : 0, 4)
  return b
}
const strings = { FileDescription: 'GIOS', ProductName: 'Global Intelligence Overseer System', FileVersion: release, ProductVersion: release, LegalCopyright: 'MIT licence', OriginalFilename: 'GIOS.exe', InternalName: 'gios' }
const fixed = u32(0xfeef04bd, 0x10000, major << 16 | minor, patch << 16, major << 16 | minor, patch << 16, 0x3f, 0, 0x40004, 1, 0, 0, 0)
const version = node('VS_VERSION_INFO', fixed, false, [
  node('StringFileInfo', null, true, [node('040904B0', null, true, Object.entries(strings).map(([k, v]) => node(k, v, true)))]),
  node('VarFileInfo', null, true, [node('Translation', u16(0x0409, 0x04b0), false)]),
])

// ------------------------------------------------------------ resource table
const group = Buffer.concat([u16(0, 1, sizes.length), ...sizes.map((s, i) => Buffer.concat([Buffer.from([s % 256, s % 256, 0, 0]), u16(1, 32), u32(pngs[i].length), u16(i + 1)]))])
const tree = [[3, pngs.map((data, i) => [i + 1, data])], [14, [[1, group]]], [16, [[1, version]]]] // icons, icon group, version

const leaves = tree.flatMap(([, list]) => list)
const dir = (n) => 16 + 8 * n
const namesAt = dir(tree.length)
const langsAt = namesAt + tree.reduce((a, [, l]) => a + dir(l.length), 0)
const entriesAt = langsAt + leaves.length * dir(1)
const dataAt = entriesAt + leaves.length * 16
const head = (n) => Buffer.concat([u32(0, 0, 0), u16(0, n)])

const types = [head(tree.length)], names = [], langs = [], entries = [], data = [], relocs = []
let nameAt = namesAt, leaf = 0, end = dataAt
for (const [type, list] of tree) {
  types.push(u32(type, (nameAt | 0x80000000) >>> 0))
  names.push(head(list.length))
  nameAt += dir(list.length)
  for (const [id, bytes] of list) {
    names.push(u32(id, ((langsAt + leaf * dir(1)) | 0x80000000) >>> 0))
    langs.push(head(1), u32(0x409, entriesAt + leaf * 16))
    relocs.push(entriesAt + leaf * 16)
    entries.push(u32(end, bytes.length, 0, 0))
    const b = pad(bytes, 8)
    data.push(b)
    end += b.length
    leaf++
  }
}
const section = Buffer.concat([...types, ...names, ...langs, ...entries, ...data])

// --------------------------------------------------- object file around it
const rawAt = 20 + 40
const relocAt = rawAt + section.length
const symbolsAt = relocAt + relocs.length * 10
writeFileSync(join(root, 'cmd/gios/rsrc_windows_amd64.syso'), Buffer.concat([
  u16(0x8664, 1), u32(0, symbolsAt, 1), u16(0, 0),
  Buffer.from('.rsrc\0\0\0'), u32(0, 0, section.length, rawAt, relocAt, 0), u16(relocs.length, 0), u32(0x40000040),
  section,
  ...relocs.map((at) => Buffer.concat([u32(at, 0), u16(3)])), // "address relative to the start of the program"
  Buffer.from('.rsrc\0\0\0'), u32(0), u16(1, 0), Buffer.from([3, 0]),
  u32(4), // an empty string table
]))
console.log(`icon in ${sizes.length} sizes, ${Math.round(section.length / 1024)} KB`)
