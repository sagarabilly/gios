import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// A stand-in for the local server: what it answers, and the line it pushes on.
const server = { seq: 0, events: [] as unknown[], up: true, asked: 0, build: 'a', during: null as null | (() => void) }
let line: Record<string, (m: { data: string }) => void>
const push = (kind: string, d: unknown) => line[kind]({ data: JSON.stringify(d) })
const ev = (id: string) => ({ id, kind: 'quake', level: 0, title: id, t0: 1, t1: 1, src: 'usgs', lat: 0, lon: 0 })
const settle = () => vi.advanceTimersByTimeAsync(5)

let s: typeof import('../src/state')
beforeEach(async () => {
  vi.useFakeTimers({ now: 1_798_000_000_000 })
  Object.assign(server, { seq: 0, events: [], up: true, asked: 0, build: 'a', during: null })
  line = {}
  vi.stubGlobal('localStorage', { getItem: () => null, setItem: () => {} })
  vi.stubGlobal('EventSource', class { addEventListener(kind: string, f: (m: { data: string }) => void) { line[kind] = f } })
  vi.stubGlobal('fetch', async (path: string) => {
    await null // a real answer never comes within the call itself
    if (path.startsWith('/api/blob/')) return { ok: true, status: 204, headers: new Headers() } // nothing yet
    if (path === '/api/snapshot') server.asked++
    const body = { '/api/boot': { build: server.build, theatres: [], kinds: [] }, '/api/snapshot': { seq: server.seq, events: [...server.events] }, '/api/sources': { feeds: [{ id: 'usgs', every: 60, last: 0, state: 'failing' }] }, '/api/analysis': null, '/api/reports': { days: null, desk: { busy: false } } }[path]
    if (path === '/api/snapshot') server.during?.()
    return { ok: server.up, status: server.up ? 200 : 500, json: async () => (server.up ? body : null) }
  })
  vi.resetModules()
  s = await import('../src/state')
  await s.connect()
})
afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals() })

describe('connecting', () => {
  it('starts with an empty record, as on a first launch without internet', async () => {
    push('hello', { seq: 0 })
    await settle()
    expect([s.link(), s.rev() > 0, s.events.size, s.feeds.length]).toEqual(['live', true, 0, 1])
  })
  it('misses nothing that arrives while the record loads', async () => {
    server.during = () => { // the server moves on right after it has answered
      server.during = null
      server.seq = 1
      server.events = [ev('a')]
      push('delta', { seq: 1, up: [ev('a')] })
    }
    push('hello', { seq: 0 })
    await settle()
    expect([server.asked, [...s.events.keys()]]).toEqual([2, ['a']])
    push('delta', { seq: 2, up: [ev('b')], gone: ['a'] })
    expect([server.asked, [...s.events.keys()]]).toEqual([2, ['b']])
  })
  it('loads everything again after a missed change', async () => {
    push('hello', { seq: 0 })
    await settle()
    Object.assign(server, { seq: 5, events: [ev('x'), ev('y')] })
    push('delta', { seq: 5, up: [ev('y')] })
    await settle()
    expect([server.asked, [...s.events.keys()]]).toEqual([2, ['x', 'y']])
  })
  it('keeps the newest version of a data set when an older answer comes in last', async () => {
    const answers: ((v: number) => void)[] = []
    vi.stubGlobal('fetch', (path: string) => new Promise((done) => {
      if (path === '/api/blob/power') answers.push((v) => done({ ok: true, status: 200, headers: new Headers({ 'X-At': '' + v }), json: async () => v }))
    }))
    const read = s.data<number>('power') // asks for the first time
    push('blob', { name: 'power' })
    push('blob', { name: 'power' })
    const seen: unknown[] = []
    for (const [nth, v] of [[1, 2], [0, 1], [2, 3]]) {
      answers[nth](v)
      await settle()
      seen.push(read())
    }
    expect([seen, s.dataAt('power')]).toEqual([[2, 2, 3], 3])
  })
  it('keeps asking when the line is open but the server does not answer', async () => {
    server.up = false
    push('hello', { seq: 0 })
    await settle()
    expect([s.link(), s.rev()]).toEqual(['lost', 0])
    server.up = true
    await vi.advanceTimersByTimeAsync(2100)
    expect([s.link(), s.rev() > 0, s.feeds.length]).toEqual(['live', true, 1])
  })
  it('loads its own pages anew when another build of the program answers', async () => {
    const reload = vi.fn()
    vi.stubGlobal('location', { reload })
    const away = async (build: string) => { // for a moment
      server.up = false
      push('hello', { seq: 0 })
      await settle()
      Object.assign(server, { up: true, build })
      await vi.advanceTimersByTimeAsync(2100)
      return [s.link(), reload.mock.calls.length]
    }
    expect(await away('a')).toEqual(['live', 0])
    expect(await away('b')).toEqual(['lost', 1])
  })
})
