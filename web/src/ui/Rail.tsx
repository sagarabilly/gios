/** The keys along the right edge: every page, in groups that fold away. */
import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from 'solid-js'
import { PAGE } from '../lib/icons'
import { GROUPS, PROGRAM } from '../lib/layout'
import { ailing } from '../lib/services'
import { isOn, station } from '../lib/tuner'
import { alerts, analysis, asleep, data, desk, feeds, inTrouble, journal, page, setPage, setSetting, settings, type Page } from '../state'
import { Icon } from './bits'

const AMBER: readonly Page[] = ['system', 'log', 'flights', 'networks']

export function Rail() {
  let box!: HTMLDivElement
  const [more, setMore] = createSignal(false)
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
  const folded = (id: string) => settings.folded.includes(id)
  const fold = (id: string) => setSetting('folded', folded(id) ? settings.folded.filter((x) => x !== id) : [...settings.folded, id])
  const ours = () => PROGRAM.includes(page())
  const look = () => setMore(box.scrollTop + box.clientHeight < box.scrollHeight - 6)
  onMount(() => {
    const o = new ResizeObserver(look)
    o.observe(box)
    for (const x of box.children) o.observe(x)
    onCleanup(() => o.disconnect())
  })
  createEffect(on([page, () => settings.folded], () => queueMicrotask(() => (box.querySelector('[aria-current=true]')?.scrollIntoView({ block: 'nearest' }), look()))))

  const One = (p: { k: Page }) => (
    <button aria-current={page() === p.k} aria-label={PAGE[p.k].name} title={`${PAGE[p.k].about}. Key ${PAGE[p.k].key.toUpperCase()}`} onClick={() => setPage(p.k)}>
      <Icon d={PAGE[p.k].icon} size={17} /><span>{PAGE[p.k].name}</span><b class={AMBER.includes(p.k) ? 'l2' : ''}>{badge()[p.k]}</b>
    </button>
  )
  return (
    <nav class="rail" classList={{ more: more() }} aria-label="Pages">
      <div class="reel" ref={box} onScroll={look}>
        <For each={GROUPS}>{(g) => {
          const all = () => g.pages.filter((k) => !settings.hidden.includes(k) || page() === k)
          const shown = () => all().filter((k) => !folded(g.id) || page() === k) // where you are stays in sight
          const news = () => folded(g.id) && all().some((k) => page() !== k && badge()[k])
          return (
            <Show when={all().length}>
              <div>
                <button class="fold" aria-expanded={!folded(g.id)} title={`${folded(g.id) ? 'Show' : 'Fold away'}: ${all().map((k) => PAGE[k].name).join(', ')}`} onClick={() => fold(g.id)}><span>{g.name}</span><i>{folded(g.id) ? '▸' : '▾'}</i><b>{news() ? '•' : ''}</b></button>
                <For each={shown()}>{(k) => <One k={k} />}</For>
              </div>
            </Show>
          )
        }}</For>
      </div>
      <button class="own" aria-current={ours()} aria-label="Settings, system, log and about" title="Settings, system, log and about. Key S" onClick={() => setPage('settings')}>
        <Icon d={PAGE.settings.icon} size={17} /><span>Settings</span><b class="l2">{+(badge().system || 0) + +(badge().log || 0) || ''}</b>
      </button>
    </nav>
  )
}

/** The four pages about GIOS itself share one key of the rail, and this line. */
export const ProgramTabs = () => (
  <nav class="tabs" aria-label="About this program"><For each={PROGRAM}>{(k) => <button aria-current={page() === k} title={`${PAGE[k].about}. Key ${PAGE[k].key.toUpperCase()}`} onClick={() => setPage(k)}><Icon d={PAGE[k].icon} size={12} />{PAGE[k].name}</button>}</For></nav>
)
