import { createEffect, createSignal, ErrorBoundary, For, onCleanup, onMount, Show, type JSX } from 'solid-js'
import { Dynamic } from 'solid-js/web'
import { alerts, boot, chooseEvent, chooseCity, chooseTheatre, city, connect, cut, hushed, isAcked, link, newest, now, page, PAGES, selected, setPage, setPlayhead, setRelation, setSetting, settings, playhead, relation, rev, stats, theatre, type Page } from './state'
import './lib/chime'
import { span } from './lib/fmt'
import { PAGE } from './lib/icons'
import { PROGRAM, room } from './lib/layout'
import { calm, theme } from './lib/theme'
import { Bar, Logo } from './ui/Bar'
import { Goto } from './ui/Goto'
import { Left } from './ui/Left'
import { Key, Leaving } from './ui/bits'
import { ProgramTabs, Rail } from './ui/Rail'
import { Scope } from './ui/Scope'
import { Strip } from './ui/Strip'
import { Ornament, Rose, ThemeSheet } from './ui/Themes'
import { Timeline } from './ui/Timeline'
import { About } from './pages/About'
import { Alerts } from './pages/Alerts'
import { Evidence } from './pages/Evidence'
import { Politics } from './pages/Politics'
import { Culture } from './pages/Culture'
import { Life } from './pages/Life'
import { Food } from './pages/Food'
import { Supply } from './pages/Supply'
import { Industry } from './pages/Industry'
import { Compare } from './pages/Compare'
import { Fire } from './pages/Fire'
import { Flights } from './pages/Flights'
import { Flying } from './pages/Flying'
import { Guide } from './pages/Guide'
import { Links } from './pages/Links'
import { Log } from './pages/Log'
import { Markets } from './pages/Markets'
import { Networks } from './pages/Networks'
import { Overview } from './pages/Overview'
import { Planet } from './pages/Planet'
import { Power } from './pages/Power'
import { Radio } from './pages/Radio'
import { Report } from './pages/Report'
import { Seismic } from './pages/Seismic'
import { Shipping } from './pages/Shipping'
import { Society } from './pages/Society'
import { Space } from './pages/Space'
import { Settings } from './pages/Settings'
import { System } from './pages/System'
import { Weather } from './pages/Weather'

const SCREENS: Record<Page, () => JSX.Element> = {
  overview: Overview, alerts: Alerts, links: Links, seismic: Seismic, weather: Weather, fire: Fire, flights: Flights, flying: Flying, shipping: Shipping, planet: Planet, space: Space, society: Society,
  politics: Politics, culture: Culture, life: Life, food: Food, industry: Industry, supply: Supply, compare: Compare, markets: Markets, power: Power, networks: Networks, guide: Guide, radio: Radio, report: Report, settings: Settings, log: Log, system: System, about: About,
}
export function App() {
  const [failed, setFailed] = createSignal('')
  const [search, setSearch] = createSignal(false)
  const [themes, setThemes] = createSignal(false)
  const [win, setWin] = createSignal(innerWidth)
  const [test, setTest] = createSignal(!calm.matches)

  onMount(() => {
    connect().catch((e) => setFailed(e instanceof Error ? e.message : String(e)))
    const key = (e: KeyboardEvent) => {
      const typing = (e.target as HTMLElement).matches?.('input, textarea, select')
      if ((e.key === '/' && !typing) || ((e.ctrlKey || e.metaKey) && e.key === 'k')) {
        e.preventDefault()
        setSearch(true)
      } else if (e.key === 'Escape' && !search() && !themes()) {
        // Step back out, one thing at a time.
        if (relation()) setRelation(null)
        else if (selected()) chooseEvent(null)
        else if (playhead() !== null) setPlayhead(null)
        else if (city()) chooseCity(null)
        else if (theatre()) chooseTheatre(null)
      } else if (!typing && !e.ctrlKey && !e.altKey && !e.metaKey) {
        const p = PAGES.find((x) => PAGE[x].key === e.key.toLowerCase())
        if (p) setPage(p)
        else if (e.key.toLowerCase() === 't') setThemes(!themes())
      }
    }
    const wide = () => setWin(innerWidth)
    addEventListener('keydown', key)
    addEventListener('resize', wide)
    onCleanup(() => (removeEventListener('keydown', key), removeEventListener('resize', wide)))
  })
  // Like a cockpit at power-up: every light on once, so a dead one would show.
  createEffect(() => {
    if (test() && link() === 'live') setTimeout(() => setTest(false), 1100)
  })
  createEffect(() => {
    const n = alerts().filter((e) => e.level === 3 && !isAcked(e)).length
    document.title = n ? `(${n}) GIOS` : 'GIOS'
  })

  /** Without internet, every page needs to be read with that in mind. */
  const quiet = () => link() === 'live' && (cut() > 0 || hushed() === 'silent')

  return (
    <Show when={boot() && rev() > 0} fallback={<Start failed={failed()} />}>
      <div class="deck" classList={{ adrift: quiet(), pulled: settings.wide > 0 }} style={{ '--right': `${room(page(), settings, win())}px`, '--size': settings.text, '--side': settings.left ? undefined : '0px', '--foot': settings.strip ? undefined : '0px' }}>
        <Bar test={test()} onSearch={() => setSearch(true)} />
        <Show when={quiet()}><p class="adrift-line l2" role="status">Nothing reaches GIOS right now. {newest() ? `The newest figures here are ${span(now() - newest())} old.` : 'Check the internet connection.'} It tries again every minute.</p></Show>
        <Show when={settings.left}><Left onSearch={() => setSearch(true)} /></Show>
        <main class="main">
          <Scope />
          <Show when={settings.time}><Timeline /></Show>
        </main>
        <section class="right" aria-label={PAGE[page()].name}>
          <Show when={PROGRAM.includes(page())}><ProgramTabs /></Show>
          <Show when={page()} keyed>{(p) => <ErrorBoundary fallback={(e, again) => <div class="empty"><p>This page could not be drawn: {String(e.message ?? e)}</p><Key onPress={again}>Try again</Key></div>}>
            <Dynamic component={SCREENS[p]} />
          </ErrorBoundary>}</Show>
          <Evidence />
          <Ornament />
        </section>
        <Grip />
        <Rail />
        <Show when={settings.strip}><Strip /></Show>
      </div>
      <Show when={search()}><Goto onClose={() => setSearch(false)} /></Show>
      <Show when={themes()}><ThemeSheet onClose={() => setThemes(false)} /></Show>
      <Leaving />
    </Show>
  )
}

/** The line between the globe and the page, which can be dragged. */
function Grip() {
  let from: { x: number; w: number } | null = null
  const now = () => document.querySelector('.right')!.getBoundingClientRect().width
  const to = (w: number) => setSetting('wide', room(page(), { ...settings, wide: Math.max(1, Math.round(w)) }, innerWidth))
  return (
    <div class="grip" role="separator" aria-orientation="vertical" aria-label="Width of the page" tabindex="0" title="Drag to change the width. Press twice for the usual one"
      onPointerDown={(e) => { from = { x: e.clientX, w: now() }; e.currentTarget.setPointerCapture(e.pointerId) }}
      onPointerMove={(e) => from && Math.abs(e.clientX - from.x) > 2 && to(from.w + from.x - e.clientX)}
      onPointerUp={() => (from = null)} onPointerCancel={() => (from = null)} onDblClick={() => setSetting('wide', 0)}
      onKeyDown={(e) => { const step = { ArrowLeft: 20, ArrowRight: -20 }[e.key]; if (step) (e.preventDefault(), to(now() + step)) }} />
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
      <div class="row" style={{ gap: '16px' }}><Show when={theme().globe.extra === 'petals'} fallback={<Logo size={54} />}><Rose size={64} /></Show><div><h1>GIOS</h1><p class="dim">Global Intelligence Overseer System</p></div></div>
      <ul class="mono"><For each={steps()}>{([a, b]) => <li><span>{a}</span><span class={b === 'ready' ? 'good' : b === 'no answer' ? 'l2' : ''}>{b}</span></li>}</For></ul>
      <Show when={p.failed}><p class="note">GIOS could not reach its own server on this computer ({p.failed}). Close this window and start GIOS again.</p></Show>
    </div>
  )
}
