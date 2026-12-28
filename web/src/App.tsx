import { createEffect, createMemo, createSignal, ErrorBoundary, For, onCleanup, onMount, Show, type JSX } from 'solid-js'
import { Dynamic } from 'solid-js/web'
import { analysis, alerts, asleep, boot, chooseEvent, chooseCity, chooseTheatre, city, connect, cut, data, desk, feeds, hushed, inTrouble, isAcked, journal, link, newest, now, page, PAGES, selected, setPage, setPlayhead, setRelation, playhead, relation, rev, stats, theatre, type Page } from './state'
import './lib/chime'
import { span } from './lib/fmt'
import { PAGE } from './lib/icons'
import { ailing } from './lib/services'
import { isOn, station } from './lib/tuner'
import { calm, theme } from './lib/theme'
import { Bar, Logo } from './ui/Bar'
import { Goto } from './ui/Goto'
import { Left } from './ui/Left'
import { Icon, Key, Leaving } from './ui/bits'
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
import { System } from './pages/System'
import { Weather } from './pages/Weather'

const SCREENS: Record<Page, () => JSX.Element> = {
  overview: Overview, alerts: Alerts, links: Links, seismic: Seismic, weather: Weather, fire: Fire, flights: Flights, flying: Flying, shipping: Shipping, planet: Planet, space: Space, society: Society,
  politics: Politics, culture: Culture, life: Life, food: Food, industry: Industry, supply: Supply, compare: Compare, markets: Markets, power: Power, networks: Networks, guide: Guide, radio: Radio, report: Report, log: Log, system: System, about: About,
}
/** Instrument pages get more room; the globe gives way. */
const width = (p: Page) => (p === 'alerts' ? '400px' : p === 'overview' || p === 'report' || p === 'radio' || p === 'about' ? '580px' : '640px')

export function App() {
  const [failed, setFailed] = createSignal('')
  const [search, setSearch] = createSignal(false)
  const [themes, setThemes] = createSignal(false)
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

  /** Without internet, every page needs to be read with that in mind. */
  const quiet = () => link() === 'live' && (cut() > 0 || hushed() === 'silent')

  return (
    <Show when={boot() && rev() > 0} fallback={<Start failed={failed()} />}>
      <div class="deck" classList={{ adrift: quiet() }} style={{ '--right': width(page()) }}>
        <Bar test={test()} onSearch={() => setSearch(true)} />
        <Show when={quiet()}><p class="adrift-line l2" role="status">Nothing reaches GIOS right now. {newest() ? `The newest figures here are ${span(now() - newest())} old.` : 'Check the internet connection.'} It tries again every minute.</p></Show>
        <Left />
        <main class="main">
          <Scope />
          <Timeline />
        </main>
        <section class="right" aria-label={PAGE[page()].name}>
          <Show when={page()} keyed>{(p) => <ErrorBoundary fallback={(e, again) => <div class="empty"><p>This page could not be drawn: {String(e.message ?? e)}</p><Key onPress={again}>Try again</Key></div>}>
            <Dynamic component={SCREENS[p]} />
          </ErrorBoundary>}</Show>
          <Evidence />
          <Ornament />
        </section>
        <Rail onThemes={() => setThemes(!themes())} themes={themes()} />
        <Strip />
      </div>
      <Show when={search()}><Goto onClose={() => setSearch(false)} /></Show>
      <Show when={themes()}><ThemeSheet onClose={() => setThemes(false)} /></Show>
      <Leaving />
    </Show>
  )
}

function Rail(p: { onThemes: () => void; themes: boolean }) {
  const alarms = data<{ ac: unknown[] }>('alarms')
  const badge = createMemo<Partial<Record<Page, string>>>(() => ({
    alerts: String(alerts().filter((e) => e.level >= 2).length || ''),
    links: String(analysis()?.relations.filter((r) => r.grade === 'consistent' || r.grade === 'stated').length || ''),
    report: desk()?.busy ? '…' : '',
    system: String(feeds.filter(inTrouble).length || ''),
    log: String(journal().filter((e) => e.lv >= 2 && e.cat !== 'event' && e.t > Date.now() - 3.6e6).length || ''),
    radio: isOn(station()) ? '♪' : '',
    flights: String(alarms()?.ac.length || ''),
    networks: String((!asleep('services') && ailing().filter((s) => s.state !== 'minor').length) || ''),
  }))
  const amber: Page[] = ['system', 'log', 'flights', 'networks']
  return (
    <nav class="rail" aria-label="Pages">
      <For each={PAGES}>{(k) => (
        <button aria-current={page() === k} aria-label={PAGE[k].name} title={`${PAGE[k].about}. Key ${PAGE[k].key.toUpperCase()}`} onClick={() => setPage(k)}><Icon d={PAGE[k].icon} size={17} /><span>{PAGE[k].name}</span><b class={amber.includes(k) ? 'l2' : ''}>{badge()[k]}</b></button>
      )}</For>
      <button data-themes aria-expanded={p.themes} title="Change how GIOS looks. Key T" onClick={p.onThemes}><Icon d={PALETTE} size={17} /><span>Themes</span></button>
    </nav>
  )
}

const PALETTE = 'M12 3a9 9 0 1 0 0 18c1.300 0 2-.9 2-1.900 0-1.300-1.200-1.600-1.200-2.700 0-.8.7-1.400 1.700-1.400H17a4 4 0 0 0 4-4c0-4.500-4-8-9-8zM7.500 12.500v.1M9.500 8v.1M14.500 7.500v.1M17.500 11v.1'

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
