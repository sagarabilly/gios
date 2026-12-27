import { createEffect, createMemo, createResource, createSignal, For, onCleanup, Show } from 'solid-js'
import type { Ev, Series, Station } from '../lib/types'
import { num, short, stormScale } from '../lib/fmt'
import { calm, pen } from '../lib/theme'
import { worldPopulation } from '../lib/people'
import { bands, isOn, nowOn, setVolume, station, toggle, trouble, tuned, where } from '../lib/tuner'
import { beat, blind, boot, events, fed, feeds, get, live, now, rev, setPage, settings, silent, theatre } from '../state'
import { Spark, type Pt } from './chart'
import { Icon, Live, Out } from './bits'
import { homeIso } from '../lib/home'
import { ownLand, pairOf } from '../lib/market'
import { setSeaView } from '../lib/chosen'
import { hush, ships } from '../lib/sea'
import { sky as aircraft } from '../lib/sky'
import { MoneyGauge, PriceGauge } from './quote'

const NAMES = 'kp,sw.speed'

/** The row of small instruments along the bottom, always in view. */
export function Strip() {
  const [s] = createResource(() => fed('swpc-kp', 'swpc-wind', 'swpc-context', 'kp-year'), () => get<Series>(`/api/series?names=${NAMES}&max=140&from=${now() - 86400}`))
  const pts = (k: string): Pt[] => s.latest?.[k] ?? []
  /** The latest value, if it is recent enough to be called the present one. Kp covers three hours at a time. */
  const last = (k: string) => {
    const p = pts(k).at(-1)
    return p && beat() - p[0] < (k === 'kp' ? 9 : 3) * 3600 ? p[1] : undefined
  }
  const awake = (id: string) => !silent().some((f) => f.id === id)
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
  const fires = () => (awake('firms') && feeds.find((f) => f.id === 'firms')?.count) || null
  const craft = () => { const f = aircraft(); return f && beat() - f.t < 3600 ? f.lat.length : null }
  const nowadays = () => (live() ? '' : ', now') // these stay live while the globe replays
  return (
    <footer class="strip">
      <button class="gauge" onClick={() => setPage('space')} title="Planetary geomagnetic index, 0 to 9">
        <span>Kp index{nowadays()}</span>
        <b classList={{ l2: (last('kp') ?? 0) >= 6.5 }}><Live v={last('kp')?.toFixed(1) ?? '–'} /><small>{last('kp') === undefined ? '' : stormScale(last('kp')!) ? `G${stormScale(last('kp')!)}` : 'quiet'}</small></b>
        <KpBars pts={pts('kp').slice(-8)} />
      </button>
      <button class="gauge" onClick={() => setPage('space')} title="Speed of the solar wind reaching Earth">
        <span>Solar wind{nowadays()}</span><b><Live v={num(last('sw.speed'))} /><small>km/s</small></b><Spark pts={pts('sw.speed')} width={84} height={12} />
      </button>
      <button class="gauge" onClick={() => setPage('seismic')} title="Earthquakes of magnitude 4.5 or more in the past 24 hours, and the usual number">
        <span>Quakes M 4.5+{nowadays()}</span><b><Live v={blind().has('quake') ? '–' : quakes().today} /></b><span>{quakes().usual ? `usual ${quakes().usual!.toFixed(0)} a day` : 'in 24 h'}</span>
      </button>
      <button class="gauge" onClick={() => setPage('fire')} title="Satellite fire detections in the past 24 hours, NASA FIRMS">
        <span>Fires seen{nowadays()}</span><b><Live v={short(fires())} /></b><span>in 24 h, NASA</span>
      </button>
      <button class="gauge" onClick={() => setPage('flights')} title="Aircraft in the air whose position was received by OpenSky volunteers">
        <span>Aircraft{nowadays()}</span><b><Live v={num(craft())} /></b><span>in the air</span>
      </button>
      <button class="gauge" onClick={() => { setSeaView('ships'); setPage('shipping') }} title="Ships heard live by the coast stations of Finland and Norway, and with a free key by those of volunteers all over the world">
        <span>Ships{nowadays()}</span><b><Live v={num(ships()?.id.length)} /></b><span>heard {hush() ? `${hush()} ago` : 'live'}</span>
      </button>
      <PriceGauge id="SPY" name="S&P 500" />
      <PriceGauge id="GOLD" name="Gold" spare />
      <PriceGauge id="BRENT" name="Oil, North Sea" spare />
      <PriceGauge id="BTC" name="Bitcoin" />
      <Show when={!pairOf(ownLand()) && ownLand()} fallback={<PriceGauge id={pairOf(ownLand()) ?? 'EURUSD'} name="EUR/USD" />}>{(iso) => <MoneyGauge iso={iso()} />}</Show>
      <div class="gauge long" title="World Bank counts carried forward at current growth rates">
        <span>People, estimated</span><b class="calc">{num(worldPopulation(now()))}</b><span>World Bank</span>
      </div>
      <Tuner />
      <Wire />
    </footer>
  )
}
export const nth = (n: number) => (n === 1 ? '' : `${n}${n % 100 > 10 && n % 100 < 14 ? 'th' : (['th', 'st', 'nd', 'rd'][n % 10] ?? 'th')}`)

function KpBars(p: { pts: Pt[] }) {
  return (
    <svg width="84" height="12" aria-hidden="true">
      <For each={p.pts}>{([, v], i) => <rect x={i() * 10.5} width="8.5" y={12 - Math.max(1.5, (v / 9) * 12)} height={Math.max(1.5, (v / 9) * 12)} fill={v >= 7.5 ? 'var(--red)' : v >= 6.5 ? 'var(--amber)' : v >= 4.5 ? 'var(--ink)' : 'var(--dim)'} />}</For>
    </svg>
  )
}

export const PLAY = 'M8 5v14l11-7z', STOP = 'M7 7h10v10H7z'

/** The radio, playing on while the pages change. */
function Tuner() {
  const [list] = createResource(() => boot() && true, () => get<Station[]>('/api/radio').catch(() => [] as Station[]))
  /** What play means before anything was chosen: a station from the open country, or from home. */
  const ready = createMemo(() => {
    const iso = theatre() ?? homeIso()
    const l = list.latest ?? []
    return station() ?? l.find((x) => x.iso3 === iso) ?? l.find((x) => !x.iso3) ?? l[0] ?? null
  })
  const line = () => (tuned() === 'failed' ? trouble() : tuned() === 'loading' ? 'Connecting' : tuned() === 'playing' ? nowOn() || where(ready()!) : `Radio, ${where(ready()!)}`)
  return (
    <div class="tuner">
      <Show when={ready()} fallback={<><span /><span class="dim">Radio</span><span /></>}>
        {(s) => (
          <>
            <button class="play" classList={{ on: isOn(s()) }} aria-label={isOn(s()) ? `Stop ${s().name}` : `Play ${s().name}`} title={isOn(s()) ? 'Stop' : 'Play. The broadcaster is contacted only now.'} onClick={() => toggle(s())}><Icon d={isOn(s()) ? STOP : PLAY} size={13} fill /></button>
            <button style={{ 'min-width': 0, display: 'block', 'line-height': 1.3 }} title={line()} onClick={() => setPage('radio')}>
              <span class="cut" style={{ display: 'block' }}>{s().name}</span>
              <span class={`cut ${tuned() === 'failed' ? 'l2' : 'dim'}`} style={{ display: 'block', 'font-size': '9.5px' }}>{line()}</span>
            </button>
            <Show when={tuned() === 'playing'} fallback={<input type="range" min="0" max="1" step="0.02" value={settings.volume} aria-label="Volume" onInput={(e) => setVolume(+e.currentTarget.value)} />}><Meter n={11} width={46} height={26} /></Show>
          </>
        )}
      </Show>
    </div>
  )
}
/** Loudness by pitch, taken from the sound itself, so it is flat when nothing is heard. */
export function Meter(p: { n: number; width: number; height: number }) {
  let c!: HTMLCanvasElement
  let raf = 0, last = 0
  const paint = (ms: number) => {
    raf = requestAnimationFrame(paint)
    if (ms - last < 45) return
    last = ms
    const r = devicePixelRatio || 1, g = c.getContext('2d')!
    if (c.width !== Math.round(p.width * r)) (c.width = Math.round(p.width * r)), (c.height = Math.round(p.height * r))
    g.setTransform(r, 0, 0, r, 0, 0)
    g.clearRect(0, 0, p.width, p.height)
    const w = p.width / p.n
    bands(p.n).forEach((v, i) => {
      const h = Math.max(1, v * (p.height - 1))
      g.fillStyle = tuned() === 'playing' ? pen.water : pen.off
      g.fillRect(i * w, p.height - h, Math.max(1, w - 1.4), h)
    })
  }
  createEffect(() => {
    if (calm.matches) return
    raf = requestAnimationFrame(paint)
    onCleanup(() => cancelAnimationFrame(raf))
  })
  return <canvas ref={c} style={{ width: `${p.width}px`, height: `${p.height}px`, display: 'block' }} aria-hidden="true" />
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
      <Show when={at()} fallback={<span class="dim">{blind().get('news') === 'silent' ? 'No newsroom has answered lately' : 'Waiting for headlines'}</span>}>
        {(e) => (
          <>
            <span class="dim" style={{ 'font-size': '9.5px' }}>{e().tag ?? 'Headline'}, {num((now() - e().t0) / 60)} min ago</span>
            <Out url={full.latest?.event.url} class="cut">{e().title}</Out>
          </>
        )}
      </Show>
    </div>
  )
}
