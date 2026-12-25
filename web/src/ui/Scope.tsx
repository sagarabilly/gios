import { createEffect, createMemo, createSignal, For, Match, on, onCleanup, onMount, Show, Switch, untrack } from 'solid-js'
import type { City, Ev, Fleet, Kind, Level, Theatre } from '../lib/types'
import { ago, aqi, clock, coords, isoDay, measure, num, plural, sky, span, stamp, utc, utcDay } from '../lib/fmt'
import { levelAt } from '../lib/spell'
import { distance, EARTH_KM } from '../lib/sphere'
import { KIND_ORDER } from '../lib/glyph'
import { CityMap } from '../city/CityMap'
import { calm } from '../lib/theme'
import { FIELDS, Globe, type Target } from '../globe/globe'
import { Hud } from '../globe/hud'
import {
  beat, activeAll, alerts, binary, boot, chooseCity, chooseEvent, chooseTheatre, city, cityMap, cityNow, countryName, data, dataAt, drawn, event, events, get, hours, inScope, kindInfo, kindOn,
  kinds, layers, live, minLevel, now, playhead, relation, rev, selected, setCityMap, setHours, setKinds, setLayer, setMinLevel, setPlayhead, theatre, theatreInfo, time, toggleKind, wall, WINDOWS, type Layers,
} from '../state'
import { Choice, Glyph, Key, kindName } from './bits'

let globe: Globe | null = null
/** Look at a place from the globe's current view, without changing the selection. */
export const lookAt = (lat: number, lon: number, alt?: number) => globe?.flyTo(lat, lon, alt)

const reach = (e: Ev) => (e.r && e.r > 100 ? Math.max(0.35, Math.min(1.8, (e.r / EARTH_KM) * 5)) : { quake: 0.6, storm: 1.1, space: 3, news: 1.2, outage: 1.2 }[e.kind as string] ?? 0.7)

export function Scope() {
  let canvas!: HTMLCanvasElement, glass!: HTMLCanvasElement, box!: HTMLDivElement
  const [tip, setTip] = createSignal<{ t: Target; x: number; y: number } | null>(null)
  const [view, setView] = createSignal({ lat: 0, lon: 0, alt: 3, pictures: 'coming' as Globe['pictures'] })
  const [sheet, setSheet] = createSignal<'' | 'layers' | 'filter'>('')
  const [patrol, setPatrol] = createSignal(false)
  const [plane, setPlane] = createSignal(-1)
  const [up, setUp] = createSignal(false)

  onMount(() => {
    const g = (globe = new Globe(canvas, glass, { ...layers }))
    if (import.meta.env.DEV) (window as any).globe = g
    const o = new ResizeObserver(() => g.resize(box.clientWidth, box.clientHeight))
    o.observe(box)
    g.onHover = (t, x, y) => setTip(t ? { t, x, y } : null)
    g.onView = () => setPatrol(false)
    g.onReady = () => setUp(true)
    g.onPick = (t) => {
      if (!t) return void chooseEvent(null)
      if (t.type === 'event') chooseEvent(t.ev.id)
      else if (t.type === 'city') chooseCity(t.city)
      else if (t.type === 'plane') {
        const i = plane() === t.i ? -1 : t.i
        setPlane(i)
        g.choosePlane(i)
      } else if (t.type === 'country') {
        const iso = boot()?.ids[t.id]
        if (boot()?.theatres.some((x) => x.iso3 === iso)) chooseTheatre(theatre() === iso ? null : iso!)
        else chooseEvent(null)
      }
    }
    const pulse = setInterval(() => setView({ ...g.view, pictures: g.pictures }), 250)
    onCleanup(() => {
      clearInterval(pulse)
      o.disconnect()
      g.dispose()
      globe = null
    })

    createEffect(() => {
      const b = boot()
      if (!b) return
      Hud.theatres = b.theatres
      g.cities = b.theatres.flatMap((t) => t.cities)
    })
    createEffect(() => {
      const day = playhead() === null ? '' : isoDay(Math.min(playhead()!, now() - 86400))
      g.apply({ ...layers }, day)
    })
    // Live, only the longest window matters. Replay needs the whole record.
    const floor = () => (live() ? beat() - 7.2 * 86400 : 0)
    const recent = (e: Ev) => e.open || Math.max(e.t0, e.t1) >= floor()
    /** What is being looked at stays on the globe, however old it is. */
    const old = createMemo(() => {
      const r = drawn().find((x) => x.id === relation())
      return [selected(), r?.a, r?.b].filter((id, i, l) => l.indexOf(id) === i && event(id) && !recent(event(id)!)).join('\n')
    })
    createEffect(() => {
      rev()
      theatre()
      city()
      const from = floor(), kept = new Set(old().split('\n'))
      const pool: Ev[] = []
      for (const e of events.values()) if (e.open || Math.max(e.t0, e.t1) >= from || kept.has(e.id)) pool.push(e)
      untrack(() => g.setEvents(pool, inScope))
    }, { defer: true })
    createEffect(() => g.setFilter({ hours: hours(), minLevel: minLevel(), kinds: kinds() }))
    createEffect(() => g.setTime(time(), live()))
    createEffect(() => g.setLinks(drawn(), (id) => events.get(id), relation()))
    createEffect(on(() => event(selected()), (e, old) => {
      g.choose(e ?? null)
      if (e?.geo && e.id !== old?.id) g.flyTo(e.lat, e.lon, Math.min(g.view.alt, reach(e)))
    }))
    createEffect(on(relation, (id) => {
      const r = id && drawn().find((x) => x.id === id)
      const a = r && events.get(r.a), b = r && events.get(r.b)
      if (!a || !b || !a.geo || !b.geo) return
      const d = distance(a.lat, a.lon, b.lat, b.lon) / EARTH_KM
      g.flyTo((a.lat + b.lat) / 2, Math.abs(a.lon - b.lon) > 180 ? (a.lon + b.lon + 360) / 2 : (a.lon + b.lon) / 2, Math.max(0.4, Math.min(3.2, d * 2.4)))
    }))
    /** Centred on where a country's cities are, which is not where atlases put its name. */
    const frame = (t: Theatre) => {
      const mid = (v: number[]) => (Math.min(...v) + Math.max(...v)) / 2
      const lat = mid(t.cities.map((c) => c.lat)), lon = mid(t.cities.map((c) => c.lon))
      const far = Math.max(...t.cities.map((c) => distance(lat, lon, c.lat, c.lon))) / EARTH_KM
      g.flyTo(lat, lon, Math.max(0.16, Math.min(1.9, far * 4.6)))
    }
    createEffect(on(theatreInfo, async (t, before) => {
      Hud.focus = t?.iso3 ?? null
      if (!t) {
        g.outline(0, null)
        if (before) g.flyTo(g.view.lat * 0.4, g.view.lon, g.fit())
        return
      }
      if (!city() && !selected()) frame(t)
      g.outline(t.id, null)
      const c = await get<{ polys: [number, number][][][] }>(`/api/country/${t.iso3}`).catch(() => null)
      if (c && theatre() === t.iso3) g.outline(t.id, c.polys)
    }))
    // Fly down to a city, then hand over to its street map.
    createEffect(on(city, (c, before) => {
      if (!c) {
        const t = untrack(theatreInfo)
        if (before && t && !untrack(selected)) frame(t) // back up to the country
        return
      }
      g.flyTo(c.lat, c.lon, 0.05, 1500)
      const t = setTimeout(() => setCityMap(true), calm.matches ? 100 : 1450)
      onCleanup(() => clearTimeout(t))
    }))
    createEffect(() => g.rest(cityMap() && !!city()))
    createEffect(() => { const b = layers.clouds && binary('clouds')(); if (b) void g.setClouds(b) })
    createEffect(() => { const b = layers.aurora && binary('aurora')(); if (b) g.setAurora(b) })
    createEffect(() => { const b = binary('gfs')(); if (b) g.setGrid(b) })
    createEffect(() => { const b = layers.fires && binary('fires')(); if (b) g.setFires(b) })
    createEffect(() => {
      const f = layers.flights && data<Fleet>('flights')()
      if (f) (setPlane(-1), g.setFleet(f))
    })
    createEffect(() => { const s = layers.sats && data<Record<string, any>[]>('satellites')(); if (s) g.sats.set(s) })
    // Arrive facing home, or at least the reader's side of the planet.
    const home = untrack(homeCity)
    g.view.lat = home ? home.lat * 0.6 : 10
    g.view.lon = home ? home.lon : -new Date().getTimezoneOffset() / 4
  })

  /** Patrol visits the most serious events in turn, for a screen on the wall. */
  createEffect(() => {
    if (!patrol()) return
    let i = 0
    const visit = () => {
      const list = alerts().filter((e) => e.geo && e.level >= 2)
      if (list.length) chooseEvent(list[i++ % Math.min(list.length, 20)].id)
    }
    untrack(visit)
    const t = setInterval(visit, 12000)
    onCleanup(() => clearInterval(t))
  })

  const field = createMemo(() => (layers.field === 'none' ? null : FIELDS[layers.field]))
  return (
    <div class="scope" ref={box}>
      <canvas ref={canvas} classList={{ rising: !up() }} aria-hidden="true" />
      <canvas ref={glass} class="hud" classList={{ rising: !up() }} tabindex="0" role="application" aria-label="Globe. Drag or use the arrow keys to turn it, plus and minus to zoom, Enter to select what is in the middle." />

      <Show when={!(cityMap() && city())}>
      <div class="dock">
        <Choice label="Base map" value={layers.base} onPick={(v) => setLayer('base', v)} options={[['tactical', 'Tactical'], ['satellite', 'Satellite'], ['relief', 'Relief']] as const} />
        <div class="keys">
          <Show when={city()}><Key onPress={() => setCityMap(true)}>City map</Key></Show>
          <Key on={sheet() === 'layers'} onPress={() => setSheet(sheet() === 'layers' ? '' : 'layers')}>Layers</Key>
          <Key on={sheet() === 'filter' || kinds() !== null || minLevel() > 0} onPress={() => setSheet(sheet() === 'filter' ? '' : 'filter')}>
            {kinds() ? `Filter: ${plural(kinds()!.size, 'kind')}` : minLevel() ? 'Filter: on' : 'Filter'}
          </Key>
        </div>
        <Switch>
          <Match when={sheet() === 'layers'}><LayerSheet /></Match>
          <Match when={sheet() === 'filter'}><FilterSheet /></Match>
        </Switch>
      </div>

      <div class="readout corner">
        <div><b>{coords(view().lat, view().lon)}</b></div>
        <div>from <b>{num(view().alt * EARTH_KM)}</b> km up</div>
        <Show when={layers.base === 'satellite'}>
          <Show when={view().pictures !== 'missing'} fallback={<div class="l2">The satellite pictures<br />did not arrive. This is<br />a general map.</div>}>
            <div>{view().pictures === 'here' ? 'imagery' : 'loading imagery'} <b>{utcDay(live() ? now() - 86400 : Math.min(playhead()!, now() - 86400), true)}</b></div>
            <div>NASA GIBS, VIIRS</div>
          </Show>
        </Show>
      </div>

      <Show when={field() && live()}>
        <div class="readout" style={{ left: sheet() ? '290px' : '12px', bottom: '10px', width: '230px' }}>
          <div>{field()!.name}, <b>{field()!.unit}</b>, GFS model</div>
          <div class="ramp" style={{ background: `linear-gradient(90deg, ${field()!.stops.map((s) => s[1]).join(', ')})` }} />
          <div style={{ display: 'flex', 'justify-content': 'space-between' }}><For each={field()!.stops.filter((_, i, l) => l.length < 6 || i % 2 === 0)}>{(s) => <b>{s[0]}</b>}</For></div>
        </div>
      </Show>

      <div class="keys" style={{ position: 'absolute', right: '10px', bottom: '10px' }}>
        <Key on={patrol()} onPress={() => setPatrol(!patrol())} title="Visit the most serious events one after another">Patrol</Key>
        <Key onPress={() => { chooseTheatre(null); chooseEvent(null); globe?.flyTo(globe.view.lat * 0.4, globe.view.lon, globe.fit()) }}>Whole Earth</Key>
        <Key class="icon" label="Zoom in" onPress={() => globe?.zoom(0.7)}>+</Key>
        <Key class="icon" label="Zoom out" onPress={() => globe?.zoom(1.4)}>−</Key>
      </div>
      </Show>

      <Show when={cityMap() && city()}>{(c) => <CityMap c={c()} />}</Show>

      <Show when={!live()}>
        <div class="sheet" style={{ top: '10px', left: '50%', transform: 'translateX(-50%)', padding: '7px 10px', display: 'flex', gap: '10px', 'align-items': 'center' }}>
          <span>Replaying <b class="mono">{stamp(playhead()!, true)}</b></span>
          <Key onPress={() => setPlayhead(null)}>Return to live</Key>
        </div>
      </Show>

      <Show when={tip()}>
        {(t) => (
          <div class="sheet tip" role="status" style={{ left: `${Math.min(t().x + 16, box.clientWidth - 312)}px`, top: `${t().y > box.clientHeight - 130 ? t().y - 96 : t().y + 14}px` }}>
            <Tip t={t().t} />
          </div>
        )}
      </Show>
    </div>
  )
}

/**
 * The likeliest monitored city near the reader: same time zone, or failing
 * that the same clock, preferring the country in the browser's language
 * setting. Nothing is looked up and nothing leaves this computer.
 */
export function homeCity(): City | undefined {
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone
  const here = clock(wall())
  const lands = new Set(navigator.languages.map((l) => l.split('-')[1]))
  const score = (c: City) => (c.tz === tz ? 4 : 0) + (lands.has(boot()!.theatres.find((t) => t.iso3 === c.iso3)!.iso2) ? 2 : 0)
  return boot()?.theatres.flatMap((t) => t.cities).filter((c) => clock(wall(), c.tz) === here).sort((a, b) => score(b) - score(a) || b.pop - a.pop)[0]
}

function Tip(p: { t: Target }) {
  const t = () => p.t
  return (
    <Switch>
      <Match when={t().type === 'event' && (t() as Extract<Target, { type: 'event' }>).ev}>
        {(e) => (
          <>
            <div style={{ display: 'flex', gap: '7px', 'align-items': 'center' }}><span class={`l${levelAt(e(), time())}`}><Glyph kind={e().kind} size={15} /></span><b>{e().title}</b></div>
            <div class="dim">{[measure(e()), e().open && e().kind !== 'quake' ? `for ${span(now() - e().t0)}` : `${ago(e().t0, now())} ago`.replace('now ago', 'just now'), e().n ? `${e().n} reports` : ''].filter(Boolean).join(', ')}</div>
            <Show when={e().why}><div>{e().why}</div></Show>
          </>
        )}
      </Match>
      <Match when={t().type === 'city' && (t() as Extract<Target, { type: 'city' }>).city}>
        {(c) => {
          const n = () => cityNow(c().id)
          return (
            <>
              <b>{c().name}</b> <span class="dim">{clock(now(), c().tz)} local</span>
              <div class="dim">{[n()?.temp != null && `${num(n()!.temp)}°C, ${sky(n()!.code).toLowerCase()}`, n()?.aqi != null && `AQI ${aqi(n()!.aqi)}`, `${num(c().pop / 1e6, 1)}M people`].filter(Boolean).join(', ')}</div>
              <div>Click to open the city display</div>
            </>
          )
        }}
      </Match>
      <Match when={t().type === 'country' && (t() as Extract<Target, { type: 'country' }>).id}>
        {(id) => {
          const iso = () => boot()?.ids[id()]
          const n = createMemo(() => activeAll().filter((e) => e.iso3 === iso() && e.level >= 1).length)
          return (
            <>
              <b>{countryName(iso())}</b>
              <div class="dim">{plural(n(), 'active alert')}</div>
              <Show when={boot()?.theatres.some((x) => x.iso3 === iso())}><div>{theatre() === iso() ? 'Click to leave' : 'Click to open'}</div></Show>
            </>
          )
        }}
      </Match>
      <Match when={t().type === 'sat'}>
        {(() => {
          const i = () => (t() as Extract<Target, { type: 'sat' }>).i
          const at = () => globe?.sats.below(i(), time())
          return <><b>{globe?.sats.list[i()]?.name}</b><Show when={at()}>{(a) => <div class="dim">{num(a()[2])} km up, over {coords(a()[0], a()[1])}</div>}</Show></>
        })()}
      </Match>
      <Match when={t().type === 'plane'}>
        {(() => {
          const i = () => (t() as Extract<Target, { type: 'plane' }>).i
          const f = () => globe?.fleet
          return <><b class="mono">{f()?.call[i()] || 'No callsign'}</b><div class="dim">{num((f()?.alt[i()] ?? 0) * 3.281)} ft, {num((f()?.spd[i()] ?? 0) * 1.944)} kt, registered in {f()?.from[i()]}</div></>
        })()}
      </Match>
    </Switch>
  )
}

function Toggle(p: { k: keyof Layers; name: string; info?: string }) {
  return (
    <button class="check" aria-pressed={layers[p.k] as boolean} onClick={() => setLayer(p.k, !layers[p.k] as never)}>
      <i /><span style={{ flex: 1 }}>{p.name}</span><span class="mono" style={{ 'font-size': '10.5px', color: 'var(--faint)' }}>{p.info}</span>
    </button>
  )
}

function LayerSheet() {
  const at = (name: string) => (dataAt(name) ? utc(dataAt(name)) : '')
  const fleet = data<Fleet>('flights')
  return (
    <div class="sheet">
      <h3>Sky and surface</h3>
      <Toggle k="clouds" name="Clouds, infrared" info={at('clouds')} />
      <Toggle k="wind" name="Wind at 10 m" info={at('gfs')} />
      <Toggle k="isobars" name="Pressure lines" info={at('gfs')} />
      <Toggle k="aurora" name="Aurora forecast" info={at('aurora')} />
      <Toggle k="night" name="City lights" />
      <h3>Traffic and detections</h3>
      <Toggle k="fires" name="Fire detections, 24 h" info={at('fires')} />
      <Toggle k="flights" name="Aircraft" info={fleet() ? `${num(fleet()!.lat.length)} at ${utc(fleet()!.t)}` : ''} />
      <Toggle k="sats" name="Satellites" />
      <Toggle k="links" name="Linked events" />
      <h3>Reference</h3>
      <Toggle k="borders" name="Coasts and borders" />
      <Toggle k="graticule" name="Latitude and longitude" />
      <Toggle k="labels" name="Labels" />
      <h3>Forecast field</h3>
      <Choice label="Forecast field" value={layers.field} onPick={(v) => setLayer('field', v)} options={[['none', 'None'], ['temp', 'Temp'], ['rain', 'Rain'], ['wind', 'Wind'], ['press', 'Pressure']] as const} />
      <Show when={layers.flights}><p class="note" style={{ 'font-size': '11px', 'margin-top': '8px' }}>Aircraft are moved forward from their last report, so positions are estimates.</p></Show>
    </div>
  )
}

function FilterSheet() {
  const all = KIND_ORDER
  const n = createMemo(() => {
    const m = new Map<Kind, number>()
    for (const e of activeAll()) if (inScope(e)) m.set(e.kind, (m.get(e.kind) ?? 0) + 1)
    return m
  })
  return (
    <div class="sheet">
      <h3>Kinds of event</h3>
      <div style={{ columns: 2, 'column-gap': '8px' }}>
        <For each={all}>{(k) => (
          <button class="check" aria-pressed={kindOn(k)} onClick={() => toggleKind(k, all)} title={kindInfo(k)?.about}>
            <Glyph kind={k} size={14} /><span class="cut" style={{ flex: 1 }}>{kindName(k).split(' ')[0]}</span><span class="mono" style={{ 'font-size': '10.5px' }}>{n().get(k) ?? 0}</span>
          </button>
        )}</For>
      </div>
      <div class="keys" style={{ 'margin-top': '6px' }}><Key onPress={() => setKinds(null)}>All</Key><Key onPress={() => setKinds(new Set<Kind>(['quake', 'tsunami', 'volcano', 'storm', 'flood', 'weather', 'fire', 'drought']))}>Natural hazards</Key></div>
      <h3>At least this serious</h3>
      <Choice<Level> label="Minimum level" value={minLevel()} onPick={setMinLevel} options={[[0, 'All'], [1, 'Advisory'], [2, 'Caution'], [3, 'Warning']]} />
      <h3>Keep on the globe for</h3>
      <Choice<number> label="Time window" value={hours()} onPick={setHours} options={WINDOWS.map((h) => [h, h < 72 ? `${h} h` : `${h / 24} d`] as const)} />
    </div>
  )
}
