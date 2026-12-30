// What has to agree before the program is given to others.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { expect, test } from 'vitest'
import { repository } from '../repository.ts'

const read = (f) => readFileSync(new URL(`../../${f}`, import.meta.url), 'utf8')
const version = /Version = "([\d.]+)"/.exec(read('internal/api/more.go'))[1]

test('one version everywhere', () => {
  expect(JSON.parse(read('web/package.json')).version).toBe(version)
  expect(JSON.parse(read('web/package-lock.json')).version).toBe(version)
  expect(/^## ([\d.]+)/m.exec(read('CHANGELOG.md'))[1]).toBe(version)
  expect(version.startsWith(/\['(\d+\.\d+)', /.exec(read('web/src/lib/project.ts'))[1]), 'the About page does not say what is new').toBe(true)
  const b = readFileSync(new URL('../../cmd/gios/rsrc_windows_amd64.syso', import.meta.url))
  const details = b.toString('utf16le') + b.subarray(1).toString('utf16le') // wherever the words begin
  expect(details.includes(version), 'the details of GIOS.exe name another version: run node tools/icon.mjs').toBe(true)
})

test('every package inside the program has its licence in the notices', () => {
  const notices = read('THIRD-PARTY-NOTICES.txt')
  const go = [...read('go.mod').matchAll(/^\s*(?:require )?([\w.-]+\.[\w-]+\/\S+) v/gm)].map((m) => m[1])
  const web = Object.keys(JSON.parse(read('web/package.json')).dependencies)
  expect(go.length).toBeGreaterThan(8)
  for (const name of [...go, ...web]) expect(notices, `${name}: run node tools/notices.mjs`).toContain(`- ${name} `)
})

test('every feed is credited in the source list', () => {
  const list = read('docs/sources.md')
  const code = readdirSync(new URL('../../internal/sources', import.meta.url)).filter((f) => f.endsWith('.go') && !f.endsWith('_test.go')).map((f) => read(`internal/sources/${f}`)).join('\n')
  const orgs = new Set([...code.matchAll(/Org: "([^"]+)"/g)].map((m) => m[1]))
  expect(orgs.size).toBeGreaterThan(60)
  for (const org of orgs) expect(list, `${org}: run node tools/sources.mjs`).toContain(org)
  for (const [org] of JSON.parse(read('web/src/lib/credits.json'))) expect(list).toContain(org)
})

test('the About page links to the copy it was built from', () => {
  const none = () => { throw new Error('no remote') }
  for (const [remote, url] of [
    ['https://github.com/someone/gios.git\n', 'https://github.com/someone/gios'], ['git@github.com:someone/gios.git', 'https://github.com/someone/gios'], ['ssh://git@github.com/some-one/my.gios', 'https://github.com/some-one/my.gios'],
    ['https://name:secret@github.com/someone/gios', 'https://github.com/someone/gios'], ['https://example.com/someone/gios', ''], ['https://github.com/someone/gios/"><script>', ''], ['', ''],
  ]) expect(repository({}, () => remote)).toBe(url)
  expect([repository({}, none), repository({ GITHUB_REPOSITORY: 'someone/gios' }, none)]).toEqual(['', 'https://github.com/someone/gios'])
})

test('links between the documents lead somewhere', () => {
  const docs = ['README.md', 'CONTRIBUTING.md', 'SECURITY.md', 'CHANGELOG.md', ...readdirSync(new URL('../../docs', import.meta.url)).filter((f) => f.endsWith('.md')).map((f) => `docs/${f}`)]
  for (const d of docs) {
    for (const m of read(d).matchAll(/\]\((?!https?:|#|\.\.\/\.\.\/)([^)#\s]+)/g)) {
      expect(existsSync(new URL(m[1], new URL(`../../${d}`, import.meta.url))), `${d} links to ${m[1]}`).toBe(true)
    }
    // GitHub makes the address of a heading from its words.
    const heads = [...read(d).matchAll(/^#+ (.+)$/gm)].map((m) => m[1].toLowerCase().replace(/[^\p{L}\p{N} _-]/gu, '').replaceAll(' ', '-'))
    for (const m of read(d).matchAll(/\]\(#([^)\s]+)\)/g)) expect(heads, `${d} links to a heading that is not there`).toContain(m[1])
  }
})
