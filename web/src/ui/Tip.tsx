import { createMemo, For, Match, Show, Switch, type JSX } from 'solid-js'
import type { Airports, Buoys, Ev, Metar, Peak, Sigmet } from '../lib/types'
import { ago, aqi, clock, compass, coords, eruption, measure, num, plural, sky, span, stamp, utcDay } from '../lib/fmt'
import { airportName, CATEGORY, flightLevel, grave, warning, weatherWords } from '../lib/flying'
import { levelAt } from '../lib/spell'
import { countdown, timed } from '../lib/heavens'
import { distance, EARTH_KM } from '../lib/sphere'
import type { Globe, Target } from '../globe/globe'
import { Tide } from '../pages/Closer'
import { activeAll, boot, cityNow, countryName, data, layers, now, stats, theatre, time } from '../state'
import { factOf } from '../lib/facts'
import { Glyph, Key, Out } from './bits'
import { NumberLine } from './safe'

const is = <K extends Target['type']>(t: Target, k: K) => (t.type === k ? (t as Extract<Target, { type: K }>) : false)

/** What lies under the pointer. */
export function Tip(p: { t: Target; globe: Globe | null }) {
  return (
    <Switch>
      <Match when={is(p.t, 'event')}>{(t) => <EventTip e={t().ev} />}</Match>
      <Match when={is(p.t, 'city')}>
        {(t) => {
          const c = () => t().city, n = () => cityNow(c().id)
          return (
            <>
              <b>{c().name}</b> <span class="dim">{clock(now(), c().tz)} local</span>
              <div class="dim">{[n()?.temp != null && `${num(n()!.temp)}°C, ${sky(n()!.code).toLowerCase()}`, n()?.aqi != null && `AQI ${aqi(n()!.aqi)}`, `${num(c().pop / 1e6, 1)}M people`].filter(Boolean).join(', ')}</div>
              <div class="go">Click to open the city display</div>
            </>
          )
        }}
      </Match>
      <Match when={is(p.t, 'country')}>
        {(t) => {
          const iso = () => boot()?.ids[t().id]
          const n = createMemo(() => activeAll().filter((e) => e.iso3 === iso() && e.level >= 1).length)
          const fact = () => { const f = factOf(layers.shade), v = f && stats()?.[iso() ?? '']?.facts[f.key]; return f && (v ? `${f.name} ${f.show(v.v)} (${v.y})` : `${f.name}: no figure`) }
          return (
            <>
              <b>{countryName(iso())}</b>
              <div class="dim">{plural(n(), 'active alert')}</div>
              <Show when={fact()}><div>{fact()}</div></Show>
              <Show when={iso()}><div><NumberLine iso={iso()!} /></div><div class="go">{theatre() === iso() ? 'Click to leave' : 'Click to open'}</div></Show>
            </>
          )
        }}
      </Match>
      <Match when={is(p.t, 'sat')}>
        {(t) => {
          const at = () => p.globe?.sats.below(t().i, time())
          return <><b>{p.globe?.sats.list[t().i]?.name}</b><Show when={at()}>{(a) => <div class="dim">{num(a()[2])} km up, over {coords(a()[0], a()[1])}</div>}</Show><div class="go">Click to draw its path</div></>
        }}
      </Match>
      <Match when={is(p.t, 'plane')}>
        {(t) => {
          const f = () => p.globe?.fleet, i = () => t().i
          return <><b class="mono">{f()?.call[i()] || 'No callsign'}</b><div class="dim">{num((f()?.alt[i()] ?? 0) * 3.281)} ft, {num((f()?.spd[i()] ?? 0) * 1.944)} kt, registered in {f()?.from[i()]}</div></>
        }}
      </Match>
      <Match when={is(p.t, 'port') && p.globe?.metar}>{(m) => <PortTip m={m()} i={(p.t as Extract<Target, { type: 'port' }>).i} ports={p.globe!.ports} />}</Match>
      <Match when={is(p.t, 'buoy') && p.globe?.buoys}>{(b) => { const i = () => (p.t as Extract<Target, { type: 'buoy' }>).i; return <><b>Sea station {b().id[i()]}</b><div class="dim">{sea(b(), i()).slice(0, 3).map(([n, v]) => `${n.toLowerCase()} ${v}`).join(', ') || 'no measurements'}</div><div class="go">Click for all of them</div></> }}</Match>
      <Match when={is(p.t, 'gauge')}>{(t) => <><b>{t().gauge.name}</b><div class="dim">Tide gauge{t().gauge.iso3 ? `, ${countryName(t().gauge.iso3)}` : ''}. Heard {ago(t().gauge.last, now())} ago</div><div class="go">Click for the sea level</div></>}</Match>
      <Match when={is(p.t, 'peak')}>{(t) => <><b>{t().peak.name}</b><div class="dim">{[t().peak.type, t().peak.elev !== null && `${num(t().peak.elev)} m`].filter(Boolean).join(', ')}</div><div>{eruption(t().peak.last)}</div></>}</Match>
      <Match when={is(p.t, 'pad')}>{(t) => <><b>{t().launch.rocket}</b><div>{t().launch.load}</div><div class="dim">{countdown(t().launch, now())}, {t().launch.place}</div></>}</Match>
      <Match when={is(p.t, 'sigmet')}>{(t) => <><b class={grave(t().sigmet) ? 'l2' : ''}>{warning(t().sigmet)}</b> <span class="dim">{t().sigmet.fir}</span><Show when={t().sigmet.later}><div class="calc">where it is forecast to be</div></Show><div class="dim">{heights(t().sigmet)}until {stamp(t().sigmet.to)}</div><div class="go">Click for the message</div></>}</Match>
    </Switch>
  )
}

function EventTip(p: { e: Ev }) {
  return (
    <>
      <div style={{ display: 'flex', gap: '7px', 'align-items': 'center' }}><span class={`l${levelAt(p.e, time())}`}><Glyph kind={p.e.kind} size={15} /></span><b>{p.e.title}</b></div>
      <div class="dim">{[measure(p.e), p.e.open && p.e.kind !== 'quake' ? `for ${span(now() - p.e.t0)}` : `${ago(p.e.t0, now())} ago`.replace('now ago', 'just now'), p.e.n ? `${p.e.n} reports` : ''].filter(Boolean).join(', ')}</div>
      <Show when={p.e.why}><div>{p.e.why}</div></Show>
    </>
  )
}

function PortTip(p: { m: Metar; i: number; ports: Airports }) {
  const id = () => p.m.id[p.i], c = () => CATEGORY[p.m.cat[p.i]]
  return (
    <>
      <b>{airportName(p.ports, id())}</b> <span class="dim">{p.ports[id()]?.[1] || id()}</span>
      <div class="dim">{[p.m.temp[p.i] !== null && `${num(p.m.temp[p.i])}°C`, p.m.spd[p.i] ? `wind ${num(p.m.spd[p.i])} kt ${p.m.dir[p.i] === null ? '' : compass(p.m.dir[p.i]!)}`.trim() : p.m.spd[p.i] === 0 && 'calm', weatherWords(p.m.wx[p.i])].filter(Boolean).join(', ')}</div>
      <Show when={c()}><div style={{ color: c()!.ink }}>{c()!.about}</div></Show>
      <div class="go">Measured {ago(p.m.at[p.i], now())} ago. Click for the full report</div>
    </>
  )
}

const heights = (s: Sigmet) => { const l = [flightLevel(s.base), flightLevel(s.top)].filter(Boolean); return l.length ? `${l.length > 1 ? `between ${l.join(' and ')}` : `up to ${l[0]}`}, ` : '' }
/** What a buoy or ship measured, in words. */
function sea(b: Buoys, i: number): [string, string][] {
  const out: [string, string | false][] = [
    ['Waves', b.wave[i] !== null && `${num(b.wave[i], 1)} m${b.per[i] ? ` every ${num(b.per[i])} s` : ''}`],
    ['Wind', b.wind[i] !== null && `${num(b.wind[i]! * 1.944)} kt${b.dir[i] === null ? '' : ` ${compass(b.dir[i]!)}`}${b.gust[i] ? `, gusts ${num(b.gust[i]! * 1.944)}` : ''}`],
    ['Sea', b.sea[i] !== null && `${num(b.sea[i], 1)}°C`],
    ['Air', b.air[i] !== null && `${num(b.air[i], 1)}°C`],
    ['Pressure', b.pres[i] !== null && `${num(b.pres[i])} hPa`],
  ]
  return out.filter((x): x is [string, string] => !!x[1])
}

/** A place on the globe that was clicked, kept open beside it. */
export function Pinned(p: { t: Target; globe: Globe | null; onClose: () => void }) {
  const Card = (c: { name: JSX.Element; sub?: JSX.Element; children: JSX.Element }) => (
    <aside class="sheet pinned" aria-label="Details">
      <div class="row"><b class="cut fill">{c.name}</b><Key class="icon" label="Close" onPress={p.onClose}>×</Key></div>
      <Show when={c.sub}><div class="dim">{c.sub}</div></Show>
      {c.children}
    </aside>
  )
  const Rows = (r: { of: (readonly [string, JSX.Element])[] }) => <dl class="pairs"><For each={r.of}>{([n, v]) => <><dt>{n}</dt><dd>{v}</dd></>}</For></dl>
  const peaks = data<Peak[]>('volcanoes')
  return (
    <Switch>
      <Match when={is(p.t, 'buoy') && p.globe?.buoys}>{(b) => {
        const i = () => (p.t as Extract<Target, { type: 'buoy' }>).i
        return <Card name={`Sea station ${b().id[i()]}`} sub={`${coords(b().lat[i()], b().lon[i()])}, measured ${ago(b().at[i()], now())} ago`}><Rows of={sea(b(), i())} /><p class="note">Buoys, ships and coastal stations, shared through the <Out url="https://www.ndbc.noaa.gov/">National Data Buoy Center</Out>.</p></Card>
      }}</Match>
      <Match when={is(p.t, 'gauge')}>{(t) => <Card name={t().gauge.name} sub={`Tide gauge${t().gauge.iso3 ? `, ${countryName(t().gauge.iso3)}` : ''}`}><Tide g={t().gauge} /><p class="note">Raw readings, not checked by anyone yet. VLIZ and UNESCO/IOC, DOI 10.14284/482.</p></Card>}</Match>
      <Match when={is(p.t, 'peak')}>{(t) => (
        <Card name={t().peak.name} sub={countryName(t().peak.iso3)}>
          <Rows of={[['Type', t().peak.type ?? '–'], ['Height', t().peak.elev === null ? '–' : `${num(t().peak.elev)} m`], ['Last eruption', eruption(t().peak.last).replace('last erupted ', '')], ['Others within 200 km', num((peaks() ?? []).filter((v) => v.id !== t().peak.id && distance(v.lat, v.lon, t().peak.lat, t().peak.lon) < 200).length)]]} />
          <p class="note"><Out url={`https://volcano.si.edu/volcano.cfm?vn=${t().peak.id}`}>Smithsonian Global Volcanism Program</Out></p>
        </Card>
      )}</Match>
      <Match when={is(p.t, 'pad')}>{(t) => {
        const l = () => t().launch
        return (
          <Card name={l().rocket} sub={l().place}>
            <Rows of={[['Carries', l().load ?? '–'], ['Time left', timed(l()) ? countdown(l(), now()) : 'no exact time yet'], ['Planned for', timed(l()) ? stamp(l().t) : `about ${utcDay(l().t, true)}`], ['State', l().status], ['By', l().who ?? '–'], ['Orbit', l().orbit ?? '–']]} />
            <Show when={l().about}><p style={{ 'line-height': 1.45, 'margin-top': '4px' }}>{l().about}</p></Show>
            <p class="note"><Out url="https://thespacedevs.com/llapi">Launch Library 2</Out></p>
          </Card>
        )
      }}</Match>
      <Match when={is(p.t, 'sigmet')}>{(t) => (
        <Card name={<span class={grave(t().sigmet) ? 'l2' : ''}>{warning(t().sigmet)}</span>} sub={`${t().sigmet.fir} airspace${t().sigmet.later ? ', where it is forecast to be' : ''}`}>
          <Rows of={[['Height', heights(t().sigmet).replace(/, $/, '') || 'not told'], ['From', stamp(t().sigmet.from)], ['Until', stamp(t().sigmet.to)]]} />
          <p class="code wrap" style={{ 'margin-top': '4px', 'font-size': '10px' }}>{t().sigmet.raw}</p>
          <p class="note">A message to pilots, as it was sent.</p>
        </Card>
      )}</Match>
      <Match when={is(p.t, 'sat')}>{(t) => {
        const s = () => p.globe?.sats.list[t().i], at = () => p.globe?.sats.below(t().i, time())
        return (
          <Card name={s()?.name ?? 'Satellite'} sub={`Launched ${s()?.id.slice(0, 4)}, number ${s()?.id}`}>
            <Rows of={[['Height', at() ? `${num(at()![2])} km` : '–'], ['Over', at() ? coords(at()![0], at()![1]) : '–'], ['One orbit', s() ? span(p.globe!.sats.lap(t().i)) : '–'], ['Speed', at() && s() ? `${num((2 * Math.PI * (EARTH_KM + at()![2])) / p.globe!.sats.lap(t().i), 1)} km/s` : '–']]} />
            <p class="note">Magenta is where it goes in its next orbit, worked out here from <Out url="https://celestrak.org/">CelesTrak</Out> elements.</p>
          </Card>
        )
      }}</Match>
    </Switch>
  )
}
