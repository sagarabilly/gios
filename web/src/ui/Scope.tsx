import { createEffect, createMemo, createSignal, Match, on, onCleanup, onMount, Show, Switch, untrack } from 'solid-js'
import type { Advice, Airport, Airports, Buoys, Ev, Gauge, Land, Launch, Metar, Peak, Sigmet, Straits, Theatre, WxShips } from '../lib/types'
import { coords, isoDay, num, plural, stamp, utcDay } from '../lib/fmt'
import { pictureDate } from '../lib/overlays'
import { shading, table } from '../lib/shading'
import { distance, EARTH_KM, latlon, RAD, vec, wrap } from '../lib/sphere'
import { CityMap } from '../city/CityMap'
import { calm, theme } from '../lib/theme'
import { homeCity } from '../lib/home'
import { Globe, type Target } from '../globe/globe'
import { Hud } from '../globe/hud'
import {
  beat, alerts, binary, boot, chooseCity, chooseEvent, chooseTheatre, city, cityMap, data, drawn, event, events, hours, inScope,
  kinds, land, layerList, layers, live, minLevel, now, page, playhead, relation, rev, selected, setCityMap, setLayer, setPage, setPlayhead, living, stats, theatre, theatreInfo, time,
} from '../state'
import { heritage, plants } from '../lib/nations'
import { chosenPlant, chosenSite, setChosenPlant, setChosenSite, trade, exchange, harbour, marketView, plane, seaView, setExchange, setGrid, setHarbour, setMarketView, setPlane, setPort, setSeaView, setShip, setStrait, ship, strait } from '../lib/chosen'
import { exchanges, openNow } from '../lib/market'
import { grids } from '../lib/power'
import { goalOf, ports, ships } from '../lib/sea'
import { closeUp, code, course, HOLE, setCloseUp, setTailing, sky, tailing, trail } from '../lib/sky'
import { stretches } from '../lib/ticks'
import { Choice, Key } from './bits'
import { FilterSheet, Legends, LayerSheet } from './Layers'
import { Pinned, Tip } from './Tip'

let globe: Globe | null = null
/** Look at a place from the globe's current view, without changing the selection. */
export const lookAt = (lat: number, lon: number, alt?: number) => { setTailing(false); globe?.flyTo(lat, lon, alt) }
/** Go back far enough to see all of these places at once. */
export function fitAll(of: { lat: number; lon: number }[]) {
  if (!of.length) return
  setTailing(false)
  const [lat, lon] = latlon(of.map((p) => vec(p.lat, p.lon)).reduce((a, b) => [a[0] + b[0], a[1] + b[1], a[2] + b[2]]))
  const far = Math.max(...of.map((p) => distance(lat, lon, p.lat, p.lon))) / EARTH_KM
  globe?.flyTo(lat, lon, Math.max(0.1, Math.min(2.8, far * 3.4)))
}

const reach = (e: Ev) => (e.r && e.r > 100 ? Math.max(0.35, Math.min(1.8, (e.r / EARTH_KM) * 5)) : { quake: 0.6, storm: 1.1, space: 3, news: 1.2, outage: 1.2 }[e.kind as string] ?? 0.7)

export function Scope() {
  let canvas!: HTMLCanvasElement, glass!: HTMLCanvasElement, box!: HTMLDivElement
  const [tip, setTip] = createSignal<{ t: Target; x: number; y: number } | null>(null)
  const [view, setView] = createSignal({ lat: 0, lon: 0, alt: 3, pictures: 'coming' as Globe['pictures'], overlaid: 'coming' as Globe['pictures'] })
  const [pinned, setPinned] = createSignal<Target | null>(null)
  const [sheet, setSheet] = createSignal<'' | 'layers' | 'filter'>('')
  const [patrol, setPatrol] = createSignal(false)
  const [up, setUp] = createSignal(false)

  // Values that change once a day, not once a second as the clock does.
  const day = createMemo(() => (playhead() === null ? '' : isoDay(Math.min(playhead()!, beat() - 86400))))
  const picture = createMemo(() => { const p = boot()?.layers[layers.overlay]; return pictureDate(p, live() ? beat() : Math.min(beat(), playhead()! + (p?.lag ?? 0) * 3600)) })
  const shade = createMemo(() => (layers.shade ? shading(layers.shade, stats(), layers.shade === 'advice' ? data<Record<string, Advice>>('advice')() : undefined, living()) : null))

  onMount(() => {
    // Ships that measure the weather are in the way where ports or straits are looked at.
    const shown = () => ({ ...layerList(), wxships: layers.sea || (layers.ships && (page() !== 'shipping' || seaView() === 'ships')) })
    const g = (globe = new Globe(canvas, glass, untrack(shown)))
    if (import.meta.env.DEV) (window as any).globe = g
    const o = new ResizeObserver(() => g.resize(box.clientWidth, box.clientHeight))
    o.observe(box)
    g.onHover = (t, x, y) => setTip(t ? { t, x, y } : null)
    g.onView = () => setPatrol(false)
    g.onDrag = () => setTailing(false)
    g.onReady = () => setUp(true)
    g.onPick = (t) => {
      const same = pinned() && t && JSON.stringify(pinned()) === JSON.stringify(t)
      setPinned(t && !same && ['buoy', 'gauge', 'peak', 'pad', 'sigmet', 'sat', 'wxship'].includes(t.type) ? t : null)
      g.chooseSat(t?.type === 'sat' && !same ? t.i : -1)
      if (!t) return void chooseEvent(null)
      if (t.type === 'event') chooseEvent(t.ev.id)
      else if (t.type === 'city') chooseCity(t.city)
      else if (t.type === 'plane') {
        setPlane(plane() === t.hex ? null : t.hex)
        if (plane()) setPage('flights')
      } else if (t.type === 'ship') {
        setShip(ship() === t.id ? null : t.id)
        if (ship()) (setSeaView('ships'), setPage('shipping'))
      } else if (t.type === 'harbour') {
        setHarbour(g.harbours!.id[t.i])
        setSeaView('ports')
        setPage('shipping')
      } else if (t.type === 'strait') {
        setStrait(t.strait.id)
        setSeaView('straits')
        setPage('shipping')
      } else if (t.type === 'exchange') {
        setExchange(t.exchange.code)
        setMarketView('hours')
        setPage('markets')
      } else if (t.type === 'works') {
        setChosenPlant(t.i)
        setPage('industry')
      } else if (t.type === 'site') {
        setChosenSite(t.site.id)
        setPage('culture')
      } else if (t.type === 'grid') {
        setGrid(t.grid.id)
        setPage('power')
      } else if (t.type === 'port') {
        setPort(g.metar!.id[t.i])
        setPage('flying')
      } else if (t.type === 'country') {
        const iso = boot()?.ids[t.id]
        if (iso) chooseTheatre(theatre() === iso ? null : iso)
        else chooseEvent(null)
      }
    }
    const pulse = setInterval(() => setView({ ...g.view, pictures: g.pictures, overlaid: g.overlaid }), 250)
    onCleanup(() => {
      clearInterval(pulse)
      o.disconnect()
      g.dispose()
      globe = null
    })

    createEffect(() => {
      const b = boot()
      if (!b) return
      const own = new Map(b.theatres.map((t) => [t.iso3, t]))
      Hud.lands = b.spots.map(([iso, lat, lon, rank]) => {
        const t = own.get(iso)
        return { iso, name: t?.short ?? b.countries[iso], at: vec(t?.lat ?? lat, t?.lon ?? lon), rank: t ? 0 : Math.max(1, rank) }
      }).sort((x, y) => x.rank - y.rank)
      g.cities = b.theatres.flatMap((t) => t.cities)
      g.poke()
    })
    createEffect(() => {
      const o = layers.overlay
      g.apply(shown(), day(), o && boot() ? { source: `${o}/${picture()}`, max: boot()!.layers[o]?.max ?? 5 } : null)
    })
    createEffect(on(theme, () => g.dye(), { defer: true }))
    createEffect(() => { const s = shade(), b = boot(); if (b) g.setShade(s && table(s, b.ids)) })
    createEffect(() => { const l = layers.volcanoes && data<Peak[]>('volcanoes')(); if (l) g.setPeaks(l) })
    createEffect(() => {
      if (!layers.sea) return
      const b = data<Buoys>('buoys')(), t = data<Gauge[]>('gauges')()
      setPinned((p) => (p?.type === 'buoy' ? null : p)) // rows move when new reports come in
      g.setSea(b, t)
    })
    createEffect(() => { const m = layers.airports && data<Metar>('metar')(), a = data<Airports>('airports')(); if (m) g.setPorts(m, a ?? {}) })
    createEffect(() => { const l = layers.sigmets && data<Sigmet[]>('sigmet')(); if (l) g.setSigmets(l.filter((s) => s.to > untrack(now))) })
    createEffect(() => { const l = layers.sats && data<Launch[]>('launches')(); if (l) g.setPads(l) })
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
    const idOf = (iso: string) => Number(Object.entries(boot()?.ids ?? {}).find(([, x]) => x === iso)?.[0] ?? 0)
    /** High enough to see a country's largest piece, but never so low that nothing around it helps. */
    const spread = (l: Land) => {
      const ring = l.polys.map((p) => p[0]).sort((a, b) => b.length - a.length)[0] ?? []
      const far = ring.reduce((m, [lo, la]) => Math.max(m, distance(l.lat, l.lon, la, lo)), 0) / EARTH_KM
      return Math.max(0.12, Math.min(1.6, far * 2.7))
    }
    /** Centred on where a country's cities are, which is not where atlases put its name. */
    const frame = (t: Theatre) => {
      const mid = (v: number[]) => (Math.min(...v) + Math.max(...v)) / 2
      const lat = mid(t.cities.map((c) => c.lat)), lon = mid(t.cities.map((c) => c.lon))
      const far = Math.max(...t.cities.map((c) => distance(lat, lon, c.lat, c.lon))) / EARTH_KM
      g.flyTo(lat, lon, Math.max(0.16, Math.min(1.9, far * 4.6)))
    }
    createEffect(on(theatre, (iso, before) => {
      Hud.focus = iso
      g.outline(iso ? idOf(iso) : 0, null)
      if (!iso) return void (before && g.flyTo(g.view.lat * 0.4, g.view.lon, g.fit()))
      const t = untrack(theatreInfo)
      if (t && !untrack(city) && !untrack(selected)) frame(t)
    }))
    createEffect(on(land, (l) => {
      if (!l) return
      g.outline(idOf(l.iso3), l.polys)
      if (!untrack(theatreInfo) && !untrack(selected)) g.flyTo(l.lat, l.lon, spread(l))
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
    createEffect(() => { const f = layers.flights && sky(); if (f) g.setFleet(f) })
    createEffect(() => g.choosePlane(plane()))
    createEffect(() => {
      if (!plane() || !live()) return g.setRoute(null)
      const w = course(), end = (a: Airport | null) => a && { lat: a.lat, lon: a.lon, name: `${code(a)} ${a.city || a.name}` }
      const flown: (readonly [t: number, lat: number, lon: number])[] = trail().filter((p) => !p[4]).map((p) => [p[0], p[1], p[2]])
      if (w.at) flown.push([Date.now() / 1000, ...w.at])
      g.setRoute({ at: w.at, from: end(w.from), to: end(w.to), heard: stretches(flown, HOLE).map((run) => run.map((p) => [p[1], p[2]])) })
    })
    createEffect(() => (g.tail = tailing() ? () => { const i = g.fleet?.hex.indexOf(plane()!) ?? -1; return i >= 0 ? g.planeAt(i) : course().at } : null))
    // From near, the aircraft in view are asked for again and again. The view has to rest first.
    createEffect(() => {
      const v = view()
      if (!layers.flights || !live() || v.alt > 0.34 || (cityMap() && city())) return void setCloseUp(null)
      const old = untrack(closeUp)?.split(' ').map(Number)
      if (old && Math.hypot(old[0] - v.lat, wrap(old[1] - v.lon) * Math.cos(v.lat * RAD)) < 0.9) return
      const t = setTimeout(() => setCloseUp(`${Math.round(g.view.lat)} ${Math.round(g.view.lon)}`), 600)
      onCleanup(() => clearTimeout(t))
    })
    createEffect(() => { const s = layers.ships && ships(); if (s) g.setShips(s) })
    createEffect(() => g.chooseShip(ship()))
    createEffect(() => {
      const s = ships(), i = s && ship() !== null && layers.ships ? s.id.indexOf(ship()!) : -1, to = i >= 0 ? goalOf(s!, i) : null
      g.goal = to?.at ? { lat: to.at[0], lon: to.at[1], name: to.name } : null
      g.poke()
    })
    createEffect(() => { const w = (layers.ships || layers.sea) && data<WxShips>('wxships')(); if (w) g.setWxShips(w) })
    createEffect(() => { const p = layers.harbours && ports(); if (p) g.setHarbours(p) })
    createEffect(() => { const s = layers.harbours && data<Straits>('straits')(); if (s) g.setStraits(s.of) })
    createEffect(() => { const x = layers.exchanges && exchanges(); if (x) (openNow(), g.setExchanges(x)) })
    createEffect(() => { const l = layers.grids && grids(); if (l) g.setPower(l) })
    createEffect(() => { const w = layers.works && plants(); if (w) g.setWorks(w, page() === 'industry' ? trade() : null) })
    createEffect(() => { const h = layers.heritage && heritage(); if (h) g.setSites(h.sites) })
    // What the open page shows in detail is ringed.
    createEffect(() => {
      const p = page(), s = strait() && data<Straits>('straits')()?.of.find((x) => x.id === strait()), h = harbour() ? (ports()?.id.indexOf(harbour()!) ?? -1) : -1, w = chosenPlant(), u = chosenSite() && heritage()?.sites.find((x) => x.id === chosenSite()), x = exchange() && exchanges()?.find((e) => e.code === exchange())
      g.ringed = p === 'shipping' && seaView() === 'straits' && s ? { lat: s.lat, lon: s.lon, r: 13 } : p === 'shipping' && seaView() === 'ports' && h >= 0 ? { lat: ports()!.lat[h], lon: ports()!.lon[h], r: 8 + Math.sqrt(ports()!.year[h]) * 0.05 } : p === 'markets' && marketView() === 'hours' && x ? { lat: x.lat, lon: x.lon, r: 9 } : p === 'industry' && w !== null && plants() ? { lat: plants()!.lat[w], lon: plants()!.lon[w], r: 11 } : p === 'culture' && u ? { lat: u.lat, lon: u.lon, r: 11 } : null
      g.poke()
    })
    createEffect(() => { const s = layers.sats && data<Record<string, any>[]>('satellites')(); if (s) g.sats.set(s) })
    // Arrive facing home, or at least the reader's side of the planet.
    const home = untrack(homeCity)
    g.view.lat = home ? home.lat * 0.6 : 10
    g.view.lon = home ? home.lon : -new Date().getTimezoneOffset() / 4
  })

  // What was pinned belongs to the page's layers, which may be gone on the next one.
  createEffect(on(page, () => { setTip(null); setPinned(null); globe?.chooseSat(-1) }, { defer: true }))
  // An aircraft is followed until something else is looked at.
  createEffect(on([page, theatre, city, selected, relation], () => setTailing(false), { defer: true }))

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

      <div class="under" classList={{ aside: !!sheet() }}><Legends date={picture()} state={view().overlaid} shade={shade()} alt={view().alt} /></div>
      <Show when={pinned()}>{(t) => <Pinned t={t()} globe={globe} onClose={() => { setPinned(null); globe?.chooseSat(-1) }} />}</Show>

      <div class="keys" style={{ position: 'absolute', right: '10px', bottom: '10px' }}>
        <Key on={patrol()} onPress={() => setPatrol(!patrol())} title="Visit the most serious events one after another">Patrol</Key>
        <Key onPress={() => { chooseTheatre(null); chooseEvent(null); setTailing(false); globe?.flyTo(globe.view.lat * 0.4, globe.view.lon, globe.fit()) }}>Whole Earth</Key>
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
            <Tip t={t().t} globe={globe} />
          </div>
        )}
      </Show>
    </div>
  )
}
