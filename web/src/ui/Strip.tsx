import { createEffect, createMemo, createResource, createSignal, For, onCleanup, Show } from 'solid-js'
import type { Ev, Fleet, Series } from '../lib/types'
import { num, short, xrayClass } from '../lib/fmt'
import { calm } from '../lib/theme'
import { worldPopulation } from '../lib/people'
import { beat, data, events, feeds, get, live, now, rev, setPage } from '../state'
import { Spark, type Pt } from './chart'
import { Out } from './bits'

const NAMES = 'kp,sw.speed,sw.bz,xray,dst'

/** The row of small instruments along the bottom, always in view. */
export function Strip() {
  const [s] = createResource(() => Math.floor(beat() / 120), () => get<Series>(`/api/series?names=${NAMES}&max=140&from=${now() - 86400}`))
  const fleet = data<Fleet>('flights')
  const pts = (k: string): Pt[] => s.latest?.[k] ?? []
  const last = (k: string) => pts(k).at(-1)?.[1]
  const quakes = createMemo(() => {
    rev()
    const t = beat()
    let today = 0, year = 0, first = t
    for (const e of events.values()) {
      if (e.kind !== 'quake' || (e.mag ?? 0) < 4.5) continue
      year++
      first = Math.min(first, e.t0)
      if (e.t0 > t - 86400) today++
    }
    const days = (t - first) / 86400
    return { today, usual: days > 60 ? year / days : null }
  })
  const fires = () => feeds.find((f) => f.id === 'firms')?.count || null
  const nowadays = () => (live() ? '' : ', now') // these stay live while the globe replays
  const scale = (kp?: number) => (kp === undefined ? '' : kp >= 9 ? 'G5' : kp >= 8 ? 'G4' : kp >= 7 ? 'G3' : kp >= 6 ? 'G2' : kp >= 5 ? 'G1' : 'quiet')
  return (
    <footer class="strip">
      <button class="gauge" onClick={() => setPage('space')} title="Planetary geomagnetic index, 0 to 9">
        <span>Geomagnetic Kp{nowadays()}</span>
        <b classList={{ l2: (last('kp') ?? 0) >= 6.5 }}>{last('kp')?.toFixed(1) ?? '–'}<small>{scale(last('kp'))}</small></b>
        <KpBars pts={pts('kp').slice(-8)} />
      </button>
      <button class="gauge" onClick={() => setPage('space')} title="Speed of the solar wind reaching Earth">
        <span>Solar wind{nowadays()}</span><b>{num(last('sw.speed'))}<small>km/s</small></b><Spark pts={pts('sw.speed')} width={96} height={16} />
      </button>
      <button class="gauge" onClick={() => setPage('space')} title="North-south part of the solar wind's magnetic field. Strongly negative values feed geomagnetic storms.">
        <span>Magnetic field Bz{nowadays()}</span><b>{last('sw.bz') === undefined ? '–' : `${last('sw.bz')! < 0 ? '−' : ''}${Math.abs(last('sw.bz')!).toFixed(1)}`}<small>nT</small></b><Spark pts={pts('sw.bz')} width={96} height={16} zero />
      </button>
      <button class="gauge" onClick={() => setPage('space')} title="Solar X-ray brightness, given as a flare class">
        <span>Solar X-rays{nowadays()}</span><b>{xrayClass(last('xray') ?? 0)}<small>class</small></b><Spark pts={pts('xray')} width={96} height={16} log />
      </button>
      <button class="gauge" onClick={() => setPage('seismic')} title="Earthquakes of magnitude 4.5 or more in the past 24 hours, and the usual number">
        <span>Quakes, M 4.5+{nowadays()}</span><b>{quakes().today}</b><span>in 24 h{quakes().usual ? `, usually ${quakes().usual!.toFixed(0)}` : ''}</span>
      </button>
      <button class="gauge" onClick={() => setPage('fire')} title="Satellite fire detections in the past 24 hours">
        <span>Fire detections{nowadays()}</span><b>{short(fires())}</b><span>in 24 h, NASA</span>
      </button>
      <div class="gauge" title="Aircraft whose position was received by OpenSky volunteers">
        <span>Aircraft tracked{nowadays()}</span><b>{fleet() ? num(fleet()!.lat.length) : '–'}</b><span>OpenSky network</span>
      </div>
      <div class="gauge" style={{ 'flex-basis': '150px' }} title="World Bank counts carried forward at current growth rates">
        <span>World population, estimated</span><b class="calc">{num(worldPopulation(now()))}</b><span>from World Bank figures</span>
      </div>
      <Wire />
    </footer>
  )
}

function KpBars(p: { pts: Pt[] }) {
  return (
    <svg width="96" height="16" aria-hidden="true">
      <For each={p.pts}>{([, v], i) => <rect x={i() * 12} width="10" y={16 - Math.max(1.5, (v / 9) * 16)} height={Math.max(1.5, (v / 9) * 16)} fill={v >= 7.5 ? '#ff4a3d' : v >= 6.5 ? '#ffb020' : v >= 4.5 ? '#e9eff3' : '#8ba0b0'} />}</For>
    </svg>
  )
}

/** Headlines, one at a time. It waits while the pointer rests on it. */
function Wire() {
  const [i, setI] = createSignal(0)
  const [hold, setHold] = createSignal(false)
  const list = createMemo<Ev[]>(() => {
    rev()
    return [...events.values()].filter((e) => e.kind === 'news' && e.t0 > beat() - 86400).sort((a, b) => b.t0 - a.t0).slice(0, 30)
  })
  const at = () => list()[i() % Math.max(1, list().length)]
  createEffect(() => {
    if (hold() || calm.matches) return
    const t = setInterval(() => setI((x) => x + 1), 9000)
    onCleanup(() => clearInterval(t))
  })
  const [full] = createResource(() => at()?.id, (id) => get<{ event: { url?: string } }>(`/api/event?id=${encodeURIComponent(id)}`).catch(() => null))
  return (
    <div class="wire" onPointerEnter={() => setHold(true)} onPointerLeave={() => setHold(false)}>
      <Show when={at()} fallback={<span class="dim">Waiting for headlines</span>}>
        {(e) => (
          <>
            <span class="dim" style={{ 'font-size': '10.5px' }}>{e().tag ?? 'Headline'}, {num((now() - e().t0) / 60)} min ago</span>
            <Out url={full.latest?.event.url} class="cut">{e().title}</Out>
          </>
        )}
      </Show>
    </div>
  )
}
