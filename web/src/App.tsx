import { createEffect, createMemo, createSignal, ErrorBoundary, For, onCleanup, onMount, Show, type JSX } from 'solid-js'
import { Dynamic } from 'solid-js/web'
import { analysis, alerts, boot, chooseEvent, chooseCity, chooseTheatre, city, connect, desk, feeds, isAcked, journal, link, page, PAGES, selected, setPage, setPlayhead, setRelation, playhead, relation, rev, stats, theatre, type Page } from './state'
import './lib/chime'
import { PAGE } from './lib/icons'
import { isOn, station } from './lib/tuner'
import { calm } from './lib/theme'
import { Bar, Logo } from './ui/Bar'
import { Goto } from './ui/Goto'
import { Left } from './ui/Left'
import { Icon, Leaving } from './ui/bits'
import { Scope } from './ui/Scope'
import { Strip } from './ui/Strip'
import { Timeline } from './ui/Timeline'
import { About } from './pages/About'
import { Alerts } from './pages/Alerts'
import { Evidence } from './pages/Evidence'
import { Fire } from './pages/Fire'
import { Flying } from './pages/Flying'
import { Guide } from './pages/Guide'
import { Links } from './pages/Links'
import { Log } from './pages/Log'
import { Networks } from './pages/Networks'
import { Overview } from './pages/Overview'
import { Planet } from './pages/Planet'
import { Radio } from './pages/Radio'
import { Report } from './pages/Report'
import { Seismic } from './pages/Seismic'
import { Society } from './pages/Society'
import { Space } from './pages/Space'
import { System } from './pages/System'
import { Weather } from './pages/Weather'

const SCREENS: Record<Page, () => JSX.Element> = {
  overview: Overview, alerts: Alerts, links: Links, seismic: Seismic, weather: Weather, fire: Fire, flying: Flying, planet: Planet, space: Space, society: Society,
  networks: Networks, guide: Guide, radio: Radio, report: Report, log: Log, system: System, about: About,
}
/** Instrument pages get more room; the globe gives way. */
const width = (p: Page) => (p === 'alerts' ? '400px' : p === 'overview' || p === 'report' || p === 'radio' || p === 'about' ? '580px' : '640px')

export function App() {
  const [failed, setFailed] = createSignal('')
  const [search, setSearch] = createSignal(false)
  const [test, setTest] = createSignal(!calm.matches)

  onMount(() => {
    connect().catch((e) => setFailed(e instanceof Error ? e.message : String(e)))
    const key = (e: KeyboardEvent) => {
      const typing = (e.target as HTMLElement).matches?.('input, textarea, select')
      if ((e.key === '/' && !typing) || ((e.ctrlKey || e.metaKey) && e.key === 'k')) {
        e.preventDefault()
        setSearch(true)
      } else if (e.key === 'Escape' && !search()) {
        // Step back out, one thing at a time.
        if (relation()) setRelation(null)
        else if (selected()) chooseEvent(null)
        else if (playhead() !== null) setPlayhead(null)
        else if (city()) chooseCity(null)
        else if (theatre()) chooseTheatre(null)
      } else if (!typing && !e.ctrlKey && !e.altKey && !e.metaKey) {
        const p = PAGES.find((x) => PAGE[x].key === e.key.toLowerCase())
        if (p) setPage(p)
      }
    }
    addEventListener('keydown', key)
    onCleanup(() => removeEventListener('keydown', key))
  })
  // Like a cockpit at power-up: every light on once, so a dead one would show.
  createEffect(() => {
    if (test() && link() === 'live') setTimeout(() => setTest(false), 1100)
  })
  createEffect(() => {
    const n = alerts().filter((e) => e.level === 3 && !isAcked(e)).length
    document.title = n ? `(${n}) GIOS` : 'GIOS'
  })

  return (
    <Show when={boot() && rev() > 0} fallback={<Start failed={failed()} />}>
      <div class="deck" style={{ '--right': width(page()) }}>
        <Bar test={test()} onSearch={() => setSearch(true)} />
        <Left />
        <main class="main">
          <Scope />
          <Timeline />
        </main>
        <section class="right" aria-label={PAGE[page()].name}>
          <Show when={page()} keyed>{(p) => <ErrorBoundary fallback={(e) => <p class="empty">This page could not be drawn: {String(e.message ?? e)}</p>}>
            <Dynamic component={SCREENS[p]} />
          </ErrorBoundary>}</Show>
          <Evidence />
        </section>
        <Rail />
        <Strip />
      </div>
      <Show when={search()}><Goto onClose={() => setSearch(false)} /></Show>
      <Leaving />
    </Show>
  )
}

function Rail() {
  const badge = createMemo<Partial<Record<Page, string>>>(() => ({
    alerts: String(alerts().filter((e) => e.level >= 2).length || ''),
    links: String(analysis()?.relations.filter((r) => r.grade === 'consistent' || r.grade === 'stated').length || ''),
    report: desk()?.busy ? '…' : '',
    system: String(feeds.filter((f) => f.state === 'failing' || f.state === 'resting').length || ''),
    log: String(journal().filter((e) => e.lv >= 2 && e.cat !== 'event' && e.t > Date.now() - 3.6e6).length || ''),
    radio: isOn(station()) ? '♪' : '',
  }))
  return (
    <nav class="rail" aria-label="Pages">
      <For each={PAGES}>{(k) => (
        <button aria-current={page() === k} aria-label={PAGE[k].name} title={`${PAGE[k].about}. Key ${PAGE[k].key.toUpperCase()}`} onClick={() => setPage(k)}><Icon d={PAGE[k].icon} size={17} /><span>{PAGE[k].name}</span><b class={k === 'system' || k === 'log' ? 'l2' : ''}>{badge()[k]}</b></button>
      )}</For>
    </nav>
  )
}

function Start(p: { failed: string }) {
  const steps = () => [
    ['Local server', boot() ? 'ready' : p.failed ? 'no answer' : 'waiting'],
    ['Countries, cities and symbols', boot() ? 'ready' : 'waiting'],
    ['Event record', rev() ? 'ready' : boot() ? 'loading' : 'waiting'],
    ['World Bank profiles', stats() ? 'ready' : boot() ? 'loading' : 'waiting'],
  ]
  return (
    <div class="start" role="status">
      <div class="row" style={{ gap: '16px' }}><Logo size={54} /><div><h1>GIOS</h1><p class="dim">Global Intelligence Overseer System</p></div></div>
      <ul class="mono"><For each={steps()}>{([a, b]) => <li><span>{a}</span><span class={b === 'ready' ? 'good' : b === 'no answer' ? 'l2' : ''}>{b}</span></li>}</For></ul>
      <Show when={p.failed}><p class="note">GIOS could not reach its own server on this computer ({p.failed}). Close this window and start GIOS again.</p></Show>
    </div>
  )
}
