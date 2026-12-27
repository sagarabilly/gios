import { createMemo, createResource, createSignal, For, Show } from 'solid-js'
import type { Dsn, Launch, Series } from '../lib/types'
import { ago, clock, compass, localDay, num, plural, span, stamp, utc, utcDay, xrayClass } from '../lib/fmt'
import { moon, moonPath, nextMoon, nextPass, timed, type Pass } from '../lib/heavens'
import { homeCity } from '../lib/home'
import { AMBER, INK, MAGENTA, RED } from '../lib/theme'
import { asleep, beat, binary, chooseEvent, data, dataAt, events, fed, get, none, now, rev, stale } from '../state'
import { BarChart, TimeChart, type Pt } from '../ui/chart'
import { Choice, Out, useWidth } from '../ui/bits'
import { json2satrec } from 'satellite.js'

interface Day { DateStamp: string; R: { Scale: string | null; MinorProb: string | null; MajorProb: string | null }; S: { Scale: string | null; Prob: string | null }; G: { Scale: string | null; Text: string | null } }
interface Region { region: number; latitude: number | null; longitude: number | null; area: number | null; number_spots: number | null; mag_class: string | null; m_flare_probability: number | null; x_flare_probability: number | null }
interface Solar { alerts: { t: number; head: string; body: string }[]; f107: { flux: number; time_tag: string }[]; regions: Region[]; scales: Record<string, Day> }
interface Cme { t: number; source: string; speed: number | null; lon: number | null; half: number | null; arrival?: number }
interface Neo { name: string; t: number; ld: number; kms: number; m: number }

const SCALE: Record<'R' | 'S' | 'G', [string, string[]]> = {
  R: ['Radio blackout', ['none', 'minor', 'moderate', 'strong', 'severe', 'extreme']],
  S: ['Radiation storm', ['none', 'minor', 'moderate', 'strong', 'severe', 'extreme']],
  G: ['Geomagnetic storm', ['none', 'minor', 'moderate', 'strong', 'severe', 'extreme']],
}
const tone = (n: number) => (n >= 4 ? 'l3' : n === 3 ? 'l2' : n ? 'l1' : 'good')

/** The sun, the wind it sends, how Earth's field responds, and passing asteroids. */
export function Space() {
  const [days, setDays] = createSignal<number>(3)
  const solar = data<Solar>('solar')
  const forecast = data<{ t: number; v: number }[]>('kp-forecast')
  const cme = data<Cme[]>('cme')
  const neo = data<Neo[]>('neo')
  const sun = binary('sun')
  const [s] = createResource(() => [days(), fed('swpc-kp', 'swpc-wind', 'swpc-xray', 'swpc-context', 'kp-year')] as const, ([d]) => get<Series>(`/api/series?names=kp,dst,sw.speed,sw.density,sw.bt,sw.bz,xray,proton&from=${now() - d * 86400}&max=420`))
  const pts = (k: string): Pt[] => s.latest?.[k] ?? []
  const last = (k: string) => pts(k).at(-1)?.[1]
  /** Says since when nothing newer has come, once that is longer than so many hours. Kp covers three hours at a time. */
  const age = (k: string, h: number) => { const p = pts(k).at(-1); return p && now() - p[0] > h * 3600 ? `${span(now() - p[0])} ago` : '' }
  const from = () => now() - days() * 86400
  const kp = createMemo(() => {
    const seen = pts('kp').filter((p) => p[0] > now() - Math.min(days(), 3) * 86400)
    const end = (seen.at(-1)?.[0] ?? now()) + 1
    const ink = (v: number) => (v >= 7.5 ? RED : v >= 6.5 ? AMBER : v >= 4.5 ? INK : 'var(--dim)')
    return [
      ...seen.map(([t, v]) => ({ name: `${stamp(t)}, measured`, label: utcDay(t).split(' ')[0] + ' ' + utc(t).slice(0, 2) + 'h', v, ink: ink(v) })),
      ...(forecast() ?? []).filter((x) => x.t >= end).slice(0, 24).map((x) => ({ name: `${stamp(x.t)}, forecast`, label: utcDay(x.t).split(' ')[0] + ' ' + utc(x.t).slice(0, 2) + 'h', v: x.v, ink: MAGENTA, hollow: true })),
    ]
  })
  const flares = createMemo(() => {
    rev()
    return [...events.values()].filter((e) => e.kind === 'space' && e.t0 > beat() - 30 * 86400).sort((a, b) => b.t0 - a.t0).slice(0, 14)
  })
  const flux = () => solar()?.f107?.at(-1)?.flux
  return (
    <>
      <div class="head"><h2>Space weather</h2><span class="fill" /><Choice<number> label="Time range" value={days()} onPick={setDays} options={[[1, '24 h'], [3, '3 d'], [7, '7 d'], [30, '30 d']]} /></div>
      <div class="scroll"><div class="page">
        <div class="sun-row">
          <Sun regions={solar()?.regions ?? []} at={sun() ? dataAt('sun') : 0} />
          <div style={{ 'min-width': 0 }}>
            <h3>NOAA scales, 0 to 5</h3>
            <table class="rows" style={{ 'margin-top': '3px' }}>
              <thead><tr><th>Now and next</th><For each={['0', '1', '2', '3']}>{(d) => <th class="n fit">{d === '0' ? (stale('swpc-context') ? `${stale('swpc-context')} ago` : 'Now') : solar()?.scales?.[d] ? utcDay(Date.parse(solar()!.scales[d].DateStamp + 'T00:00Z') / 1000) : '–'}</th>}</For></tr></thead>
              <tbody><For each={['R', 'S', 'G'] as const}>{(k) => (
                <tr><td class="cut" title={SCALE[k][0]}>{SCALE[k][0]}</td><For each={['0', '1', '2', '3']}>{(d) => {
                  const x = () => solar()?.scales?.[d]?.[k]
                  const n = () => (x()?.Scale == null ? null : Number(x()!.Scale))
                  const odds = () => (k === 'R' ? (x() as Day['R'])?.MinorProb : k === 'S' ? (x() as Day['S'])?.Prob : null)
                  return <td class={`n fit ${n() === null || d !== '0' ? 'calc' : stale('swpc-context') ? 'dim' : tone(n()!)}`} title={n() !== null ? SCALE[k][1][n()!] : `chance of level 1 or more`}>{n() !== null ? `${k}${n()}` : odds() ? `${odds()}%` : '–'}</td>
                }}</For></tr>
              )}</For></tbody>
            </table>
            <dl class="pairs" style={{ 'margin-top': '8px' }}>
              <dt>X-ray level</dt><dd class="mono">{xrayClass(last('xray') ?? 0)} <span class="l2">{age('xray', 2)}</span></dd>
              <dt>Protons over 10 MeV</dt><dd class="mono">{last('proton') === undefined ? '–' : last('proton')!.toFixed(last('proton')! < 10 ? 2 : 0)} pfu <span class="l2">{age('proton', 2)}</span></dd>
              <dt>Radio flux, 10.7 cm</dt><dd class="mono">{num(flux())} sfu{flux() ? `, ${flux()! < 90 ? 'low' : flux()! < 150 ? 'moderate' : 'high'} activity` : ''}</dd>
              <dt>Sunspot groups</dt><dd class="mono">{solar()?.regions?.length ?? '–'}</dd>
            </dl>
          </div>
        </div>
        <BarChart title="Planetary index Kp" height={112} max={9} bars={kp()} refs={[{ v: 5, label: 'storm', ink: 'var(--dim)' }]} fmt={(v) => v.toFixed(1)} read={`${age('kp', 9) || 'now'} ${last('kp')?.toFixed(1) ?? '–'}`}>
          <span class="legend"><span><i style={{ color: INK }} />measured</span><span><i style={{ color: MAGENTA }} />NOAA forecast</span></span>
        </BarChart>
        <div class="two">
          <TimeChart title="Solar wind speed" unit="km/s" from={from()} to={now()} tracks={[{ name: 'Speed', pts: pts('sw.speed') }]} fmt={(v) => num(v)} refs={[{ v: 500, label: 'fast' }]} />
          <TimeChart title="Solar wind density" unit="per cm³" from={from()} to={now()} min={0} tracks={[{ name: 'Density', pts: pts('sw.density') }]} fmt={(v) => v.toFixed(1)} />
          <TimeChart title="Magnetic field" unit="nT" from={from()} to={now()} tracks={[{ name: 'Bz', pts: pts('sw.bz') }, { name: 'Total', pts: pts('sw.bt'), ink: 'var(--faint)' }]} fmt={(v) => v.toFixed(1).replace('-', '−')} refs={[{ v: 0, label: '' }]} />
          <TimeChart title="Storm strength Dst" unit="nT" from={from()} to={now()} tracks={[{ name: 'Dst', pts: pts('dst') }]} fmt={(v) => num(v)} refs={[{ v: -50, label: 'moderate storm' }]} />
          <TimeChart title="Solar X-rays" from={from()} to={now()} log min={1e-8} max={1e-3} tracks={[{ name: 'X-rays', pts: pts('xray') }]} fmt={xrayClass} yfmt={(v) => 'ABCMX'[Math.round(Math.log10(v)) + 8] ?? ''} />
          <TimeChart title="Protons over 10 MeV" unit="pfu" from={from()} to={now()} log min={0.1} max={100} tracks={[{ name: 'Protons', pts: pts('proton') }]} fmt={(v) => v.toFixed(2)} yfmt={(v) => String(v)} refs={[{ v: 10, label: 'S1' }]} />
        </div>
        <div class="two">
          <section>
            <h3>Flares and storms, 30 days</h3>
            <ul style={{ 'margin-top': '3px' }}><For each={flares()} fallback={<li class="note">{none('None recorded.', 'space')}</li>}>{(e) => <li><button style={{ display: 'flex', width: '100%', gap: '8px', height: '18.5px', 'align-items': 'center' }} onClick={() => chooseEvent(e.id)}><span class={`cut l${Math.max(1, e.level)}`} style={{ flex: 1 }}>{e.title}</span><span class="dim mono">{ago(e.t0, now())}</span></button></li>}</For></ul>
            <h3 style={{ 'margin-top': '12px' }}>Ejections from the sun</h3>
            <Show when={cme()?.length} fallback={<p class="note" style={{ 'margin-top': '3px' }}>{cme() ? 'NASA lists none in the past days.' : 'NASA has not answered yet. Its free key allows few requests a day, so this can take a while.'}</p>}>
              <table class="rows" style={{ 'margin-top': '3px' }}><thead><tr><th>Left the sun</th><th class="n fit">km/s</th><th class="n fit">Reaches Earth</th></tr></thead><tbody>
                <For each={[...cme()!].sort((a, b) => b.t - a.t).slice(0, 8)}>{(c) => <tr><td class="cut mono">{stamp(c.t).replace(' UTC', '')}</td><td class="n fit">{num(c.speed)}</td><td class={`n fit ${c.arrival ? 'calc' : 'dim'}`}>{c.arrival ? stamp(c.arrival).replace(' UTC', '') : 'not expected'}</td></tr>}</For>
              </tbody></table>
            </Show>
          </section>
          <section>
            <h3>Notices from NOAA</h3>
            <ul style={{ 'margin-top': '3px' }}><For each={solar()?.alerts?.slice(0, 9)} fallback={<li class="note">{none('None.', 'space')}</li>}>{(a) => (
              <li><details><summary style={{ display: 'flex', gap: '8px', height: '18.5px', 'align-items': 'center', cursor: 'pointer' }}><span class="cut" style={{ flex: 1 }}>{sentence(a.head)}</span><span class="dim mono">{ago(a.t, now())}</span></summary><p class="note" style={{ padding: '2px 0 8px' }}>{a.body}</p></details></li>
            )}</For></ul>
            <p class="note" style={{ 'margin-top': '6px' }}>Storms can disturb power grids, satellites and radio, and push the aurora toward the equator. <Out url="https://www.swpc.noaa.gov/phenomena/geomagnetic-storms">How NOAA explains them</Out></p>
          </section>
        </div>
        <Ahead />
        <div class="two"><Launches /><Above /></div>
        <Dishes />
        <Show when={solar()?.regions?.length}>
          <section>
            <h3>Sunspot groups facing Earth</h3>
            <table class="rows" style={{ 'margin-top': '2px' }}>
              <thead><tr><th>Group</th><th class="n fit">Place on the disc</th><th class="n fit" title="Millionths of the visible half of the sun. Earth would cover about 170">Area</th><th class="n fit">Spots</th><th class="fit">Magnetic type</th><th class="n fit">M flare</th><th class="n fit">X flare</th></tr></thead>
              <tbody><For each={[...solar()!.regions].sort((a, b) => (b.m_flare_probability ?? 0) - (a.m_flare_probability ?? 0) || (b.area ?? 0) - (a.area ?? 0))}>{(r) => (
                <tr><td class="cut mono">AR {r.region}</td><td class="n fit">{r.latitude === null ? '–' : `${Math.abs(r.latitude)}°${r.latitude < 0 ? 'S' : 'N'} ${Math.abs(r.longitude ?? 0)}°${(r.longitude ?? 0) < 0 ? 'E' : 'W'}`}</td><td class="n fit">{num(r.area)}</td><td class="n fit">{num(r.number_spots)}</td><td class="fit dim">{MAGNETIC[r.mag_class ?? ''] ?? r.mag_class ?? '–'}</td><td class={`n fit calc`}>{r.m_flare_probability == null ? '–' : `${r.m_flare_probability}%`}</td><td class="n fit calc">{r.x_flare_probability == null ? '–' : `${r.x_flare_probability}%`}</td></tr>
              )}</For></tbody>
            </table>
            <p class="note" style={{ 'margin-top': '3px' }}>Chances are NOAA’s forecast for one day. The more tangled the magnetic type, the more likely a flare.</p>
          </section>
        </Show>
        <Asteroids list={neo() ?? []} />
      </div></div>
    </>
  )
}
const MAGNETIC: Record<string, string> = { A: 'simple', B: 'paired', BG: 'mixed', G: 'mixed', BD: 'tangled', BGD: 'very tangled', D: 'tangled', GD: 'tangled' }

/** NOAA's outlook for one turn of the sun. */
function Ahead() {
  const out = data<{ t: number; flux: number; a: number; kp: number }[]>('outlook27')
  const list = createMemo(() => (out() ?? []).filter((d) => d.t > beat() - 86400))
  const storm = () => list().filter((d) => d.kp >= 5)
  return (
    <Show when={list().length}>
      <BarChart title="The next 27 days, one turn of the sun" height={92} max={9} fmt={(v) => v.toFixed(0)} refs={[{ v: 5, label: 'storm', ink: 'var(--dim)' }]} read={storm().length ? `storm possible ${storm().slice(0, 3).map((d) => utcDay(d.t)).join(', ')}` : 'no storm expected'}
        bars={list().map((d) => ({ name: `${utcDay(d.t)}, radio flux ${d.flux}`, label: utcDay(d.t).split(' ')[0], v: d.kp, ink: MAGENTA, hollow: true }))}>
        <span class="dim" style={{ 'font-size': '10px' }}>Largest Kp of each day, forecast by NOAA</span>
      </BarChart>
    </Show>
  )
}

const STATUS: Record<string, string> = { Go: 'good', Success: 'good', TBC: 'dim', TBD: 'dim', Hold: 'l2', Failure: 'l3', 'Partial Failure': 'l2', 'In Flight': 'calc' }
/** Rockets about to leave, and how the last ones went. */
function Launches() {
  const all = data<Launch[]>('launches')
  const list = createMemo(() => [...(all() ?? [])].sort((a, b) => a.t - b.t))
  const near = () => { const l = list(), i = l.findIndex((x) => x.t > beat()); return l.slice(Math.max(0, (i < 0 ? l.length : i) - 3), (i < 0 ? l.length : i) + 9) }
  return (
    <section>
      <h3>Rocket launches</h3>
      <table class="rows" style={{ 'margin-top': '2px' }}><tbody><For each={near()} fallback={<tr><td class="dim">{all() ? 'None listed.' : 'Not received yet.'}</td></tr>}>{(l) => (
        <tr title={[l.load, l.who, l.place, l.orbit && `orbit: ${l.orbit}`].filter(Boolean).join('\n')}><td class="fit mono dim">{timed(l) ? stamp(l.t).replace(' UTC', '') : utcDay(l.t)}</td><td class="cut">{l.rocket} <span class="dim">{l.load}</span></td><td class={`n fit ${STATUS[l.status] ?? 'dim'}`}>{l.t > now() && timed(l) && l.t < now() + 2 * 86400 ? `T−${span(l.t - now())}` : l.status}</td></tr>
      )}</For></tbody></table>
      <p class="note" style={{ 'margin-top': '3px' }}>From <Out url="https://thespacedevs.com/llapi">Launch Library</Out>, kept by volunteers. Go means cleared to launch.</p>
    </section>
  )
}

const rate = (b?: number) => (!b ? '' : b >= 1e6 ? `${num(b / 1e6, b < 1e7 ? 1 : 0)} Mbit/s` : b >= 1e3 ? `${num(b / 1e3, b < 1e4 ? 1 : 0)} kbit/s` : `${num(b)} bit/s`)
/** Which spacecraft NASA is talking to, through its large dishes on three continents. */
function Dishes() {
  const dsn = data<Dsn>('dsn')
  const talks = createMemo(() => (dsn()?.dishes ?? []).flatMap((d) => (d.with ?? []).filter((c) => c.up || c.down).map((c) => ({ d, c }))).sort((a, b) => (b.c.down ? (b.c.rate ?? 0) : -1) - (a.c.down ? (a.c.rate ?? 0) : -1)))
  const busy = () => new Set(talks().map((x) => x.d.name)).size
  return (
    <section>
      <div class="row"><h3>Talking to spacecraft now</h3><span class="fill" /><span class="dim">{dsn() ? `${busy()} of ${dsn()!.dishes.length} dishes, ${span(Math.max(0, now() - dsn()!.t))} ago` : ''}</span></div>
      <Show when={dsn()} fallback={<p class="note" style={{ 'margin-top': '3px' }}>{asleep('dsn') ? 'NASA has not answered lately.' : 'Asking NASA.'}</p>}>
        <table class="rows" style={{ 'margin-top': '2px' }}>
          <thead><tr><th>Spacecraft</th><th>Dish</th><th class="n fit">Points</th><th class="fit">Signal</th><th class="n fit">Comes down at</th></tr></thead>
          <tbody><For each={talks()} fallback={<tr><td colspan="5" class="dim all">No contact at this moment.</td></tr>}>{(x) => (
            <tr><td class="cut">{x.c.name}</td><td class="cut dim">{x.d.name}, {x.d.site}</td><td class="n fit dim">{num(x.d.el)}° up, {compass(x.d.az)}</td><td class="fit">{x.c.up && x.c.down ? 'both ways' : x.c.up ? 'sending' : 'receiving'}<span class="dim">{x.c.band ? `, ${x.c.band} band` : ''}</span></td><td class="n fit">{x.c.down ? rate(x.c.rate) || '–' : '–'}</td></tr>
          )}</For></tbody>
        </table>
        <p class="note" style={{ 'margin-top': '3px' }}>The Deep Space Network has its dishes in California, Spain and Australia, so that a spacecraft is always in view of one of them while Earth turns. <Out url="https://eyes.nasa.gov/apps/dsn-now/dsn.html">Watch them at NASA</Out></p>
      </Show>
    </section>
  )
}

/** What can be seen from home with the naked eye. */
function Above() {
  const orbits = data<Record<string, any>[]>('satellites')
  const h = createMemo(() => homeCity())
  const hour = createMemo(() => Math.floor(beat() / 3600) * 3600)
  const seen = createMemo(() => {
    const at = h()
    if (!at || !orbits()) return []
    const out: { name: string; p: Pass }[] = []
    for (const [name, like] of [['Space station', /^ISS \(ZARYA\)/], ['Tiangong', /^CSS \(TIANHE\)/], ['Hubble', /^HST$/]] as const) {
      const row = orbits()!.find((r) => like.test(r.OBJECT_NAME))
      if (!row) continue
      const rec = json2satrec(row as any)
      let t = hour()
      for (let i = 0; i < (name === 'Space station' ? 3 : 2); i++) {
        const p = nextPass(rec, at.lat, at.lon, t, 96 - (t - hour()) / 3600)
        if (!p) break
        out.push({ name, p })
        t = p.to + 600
      }
    }
    return out.sort((a, b) => a.p.from - b.p.from)
  })
  const m = createMemo(() => moon(beat()))
  return (
    <section>
      <h3>Above {h()?.name ?? 'your city'}</h3>
      <div class="row" style={{ gap: '10px', margin: '5px 0' }}>
        <svg width="34" height="34" viewBox="-17 -17 34 34" aria-hidden="true"><circle r="16" fill="var(--moon-night)" stroke="var(--edge)" /><path d={moonPath(m().angle, 16)} fill="var(--moon)" transform={(h()?.lat ?? 1) < 0 ? 'scale(-1,1)' : undefined} /></svg>
        <div><div>{m().name}, {num(m().lit * 100)}% lit</div><div class="dim">Full {utcDay(nextMoon(180, beat()))}, new {utcDay(nextMoon(0, beat()))}</div></div>
      </div>
      <table class="rows"><thead><tr><th>Seen from</th><th class="n fit">Local time</th><th class="n fit">For</th><th class="n fit">Up to</th><th class="n fit">From, to</th></tr></thead>
        <tbody><For each={seen()} fallback={<tr><td colspan="5" class="dim all">{orbits() ? 'Nothing passes in the dark while lit by the sun in the next four days.' : 'Orbits have not arrived yet.'}</td></tr>}>{({ name, p }) => <tr><td class="cut">{name}</td><td class="n fit calc">{localDay(p.from, h()!.tz)} {clock(p.from, h()!.tz)}</td><td class="n fit calc">{span(p.to - p.from)}</td><td class="n fit calc">{num(p.high)}°</td><td class="n fit dim">{compass(p.rise)}, {compass(p.set)}</td></tr>}</For></tbody></table>
      <p class="note" style={{ 'margin-top': '3px' }}>Worked out here from orbits by CelesTrak. It needs a clear sky. The home city is set under System.</p>
    </section>
  )
}
const sentence = (s: string) => {
  const [a, ...b] = s.split(': ')
  return b.length ? `${a[0]}${a.slice(1).toLowerCase()}: ${b.join(': ')}` : s
}

/** The sun right now, with its active regions numbered. */
function Sun(p: { regions: Region[]; at: number }) {
  // The solar disc fills 0.8 of the picture's half-width in these images.
  const R = 92 * 0.795
  return (
    <figure style={{ position: 'relative', width: '184px' }}>
      <div style={{ position: 'relative', width: '184px', height: '184px' }}>
        <Show when={p.at} fallback={<div style={{ width: '184px', height: '184px', 'border-radius': '50%', border: '1px solid var(--line)' }} />}>
          <img src={`/api/blob/sun?at=${p.at}`} width="184" height="184" alt="The sun in extreme ultraviolet light" style={{ display: 'block', 'border-radius': '3px' }} />
        </Show>
        <svg width="184" height="184" style={{ position: 'absolute', inset: 0 }} aria-hidden="true">
          <For each={p.regions.filter((r) => r.latitude != null && r.longitude != null && Math.abs(r.longitude) < 80)}>{(r) => {
            const la = (r.latitude! * Math.PI) / 180, lo = (r.longitude! * Math.PI) / 180
            const x = 92 + R * Math.cos(la) * Math.sin(lo), y = 92 - R * Math.sin(la)
            return <g><circle cx={x} cy={y} r="9" fill="none" stroke="#4fdcff" stroke-width="1.3" /><text x={x} y={y - 13} text-anchor="middle" style={{ font: '10px var(--num)', fill: '#e9eff3', 'paint-order': 'stroke', stroke: '#000', 'stroke-width': '3px' }}>{r.region}</text></g>
          }}</For>
        </svg>
      </div>
      <figcaption class="note" style={{ 'font-size': '11px' }}>NASA SDO, {p.at ? `${stamp(p.at)}` : 'waiting'}</figcaption>
    </figure>
  )
}

/** Close approaches on a distance scale where 1 is the moon. */
function Asteroids(p: { list: Neo[] }) {
  const [w, ref] = useWidth()
  const [at, setAt] = createSignal<Neo | null>(null)
  const H = 138, L = 34, B = 18, T = 8
  const from = () => now() - 7 * 86400, to = () => now() + 30 * 86400
  const list = createMemo(() => p.list.filter((n) => n.t > from() && n.t < to()))
  const x = (t: number) => L + ((t - from()) / (to() - from())) * (w() - L - 8)
  const y = (ld: number) => T + (1 - (Math.log10(Math.max(ld, 0.1)) + 1) / (Math.log10(20) + 1)) * (H - T - B)
  const next = createMemo(() => list().filter((n) => n.t > now()).sort((a, b) => a.t - b.t))
  return (
    <figure class="chart" ref={ref}>
      <figcaption class="cap"><h3>Asteroids passing within 20 lunar distances</h3><span class="read">{at() ? `${at()!.name}, ${at()!.ld} LD, about ${num(at()!.m)} m, ${utcDay(at()!.t)}` : next().length ? `${plural(next().length, 'pass', 'passes')} ahead` : ''}</span></figcaption>
      <svg height={H} role="img" aria-label={`${list().length} asteroid passes by date and distance`} onPointerLeave={() => setAt(null)} onPointerMove={(e) => {
        const b = e.currentTarget.getBoundingClientRect(), X = e.clientX - b.left, Y = e.clientY - b.top
        let best: Neo | null = null, d = 260
        for (const n of list()) {
          const k = (x(n.t) - X) ** 2 + (y(n.ld) - Y) ** 2
          if (k < d) (d = k), (best = n)
        }
        setAt(best)
      }}>
        <For each={[0.1, 1, 10]}>{(v) => <g><line x1={L} x2={w() - 4} y1={y(v)} y2={y(v)} stroke={v === 1 ? 'var(--faint)' : 'var(--grid)'} stroke-dasharray={v === 1 ? '3 3' : undefined} /><text x={L - 5} y={y(v) + 3} text-anchor="end">{v}</text></g>}</For>
        <text x={w() - 6} y={y(1) - 4} text-anchor="end">the moon</text>
        <line x1={x(now())} x2={x(now())} y1={T} y2={H - B} stroke="var(--dim)" /><text x={x(now()) + 4} y={T + 8}>now</text>
        <For each={[-5, 5, 10, 15, 20, 25]}>{(d) => <text x={x(now() + d * 86400)} y={H - 4} text-anchor="middle">{utcDay(now() + d * 86400)}</text>}</For>
        <For each={list()}>{(n) => <circle cx={x(n.t)} cy={y(n.ld)} r={Math.max(2.5, Math.min(11, Math.sqrt(n.m) * 0.75))} fill={n.t > now() ? MAGENTA : INK} opacity={at() === n ? 1 : 0.62} stroke="var(--glass)" stroke-width="1" />}</For>
      </svg>
      <p class="note" style={{ 'font-size': '11px' }}>Larger circles are larger rocks. None of these is on a course to hit Earth. Sizes are estimated from brightness.</p>
    </figure>
  )
}
