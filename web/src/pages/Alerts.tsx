import { createMemo, createSignal, For, Match, Show, Switch } from 'solid-js'
import type { Ev } from '../lib/types'
import { describeAge, measure, num, plural, span, the } from '../lib/fmt'
import { none, hushed, silent, live, acknowledge, activeAll, alerts, chooseEvent, chooseTheatre, inScope, isAcked, kinds, notices, now, place, selected, setKinds, time } from '../state'
import { Choice, Glyph, Key, kindName } from '../ui/bits'

type Tab = 'alerts' | 'new' | 'news'

/** Laid out like an engine-indicating display: most urgent first, newest marked. */
export function Alerts() {
  const [tab, setTab] = createSignal<Tab>('alerts')
  const [asked, setMinor] = createSignal<boolean | null>(null)
  const urgent = createMemo(() => alerts().filter((e) => e.level >= 2))
  const advisory = createMemo(() => alerts().filter((e) => e.level === 1))
  const news = createMemo(() => activeAll().filter((e) => e.kind === 'news' && inScope(e)).sort((a, b) => b.t0 - a.t0))
  /** An empty list is good news only from feeds that are awake. */
  const calm = () => {
    const off = live() ? silent().length : 0
    if (hushed() === 'waiting') return 'Waiting for the first feeds to answer. This takes a few seconds.'
    if (hushed() && live()) return 'No feed has answered lately, so GIOS cannot tell what is happening. Check the internet connection. GIOS tries again every minute.'
    return `No cautions or warnings ${place() ? `for ${the(place())} ` : ''}${live() ? 'right now' : 'at that moment'}.${off > 2 ? ` But ${off} feeds are silent, so there may be some that GIOS cannot see.` : ''}`
  }
  const minor = () => asked() ?? !urgent().length // with nothing urgent, show the rest at once
  const fresh = createMemo(() => urgent().filter((e) => !isAcked(e)))
  // Everything that began or arrived lately, newest first.
  const latest = createMemo(() => {
    const heard = new Map(notices().map((n) => [n.ev.id, n]))
    return activeAll().filter((e) => e.kind !== 'news' && inScope(e) && e.t0 <= time() && time() - e.t0 < 2 * 86400 || (heard.has(e.id) && inScope(e)))
      .map((e) => ({ ev: e, heard: heard.get(e.id), at: Math.max(e.t0, heard.get(e.id)?.at ?? 0) }))
      .sort((a, b) => b.at - a.at).slice(0, 150)
  })
  return (
    <>
      <div class="head">
        <Choice<Tab> label="List" value={tab()} onPick={setTab} options={[['alerts', `Alerts ${urgent().length}`], ['new', 'Latest'], ['news', `Headlines ${news().length}`]]} />
        <span class="fill" />
        <Show when={tab() === 'alerts' && fresh().length}><Key onPress={() => acknowledge(urgent())}>Acknowledge {fresh().length}</Key></Show>
      </div>
      <Show when={place() || kinds()}>
        <div class="head" style={{ background: 'var(--cur-b)' }}>
          <span class="cut fill">Showing {kinds() ? [...kinds()!].slice(0, 3).map((k) => kindName(k).toLowerCase()).join(', ') + (kinds()!.size > 3 ? ` and ${kinds()!.size - 3} more` : '') : 'everything'} {place() ? `in ${the(place())}` : 'worldwide'}</span>
          <Key onPress={() => { chooseTheatre(null); setKinds(null) }}>Clear</Key>
        </div>
      </Show>
      <div class="scroll">
        <Switch>
          <Match when={tab() === 'alerts'}>
            <For each={urgent()} fallback={<p class="empty">{calm()}</p>}>{(e) => <Row e={e} />}</For>
            <Show when={advisory().length}>
              <button class="sub" style={{ width: '100%', height: '30px', 'align-items': 'center', color: 'var(--cyan)' }} aria-expanded={minor()} onClick={() => setMinor(!minor())}>
                <span>{minor() ? 'Hide' : 'Show'} {plural(advisory().length, 'advisory', 'advisories')}</span>
              </button>
              <Show when={minor()}><For each={advisory().slice(0, 250)}>{(e) => <Row e={e} />}</For></Show>
            </Show>
          </Match>
          <Match when={tab() === 'new'}>
            <For each={latest()} fallback={<p class="empty">{hushed() ? calm() : `Nothing has begun ${place() ? `in ${the(place())} ` : ''}in the past two days.`}</p>}>
              {(n) => <Row e={n.ev} note={n.heard && `${n.heard.raised ? 'Raised' : 'Received'} ${span(Math.max(0, now() - n.heard.at))} ago`} />}
            </For>
          </Match>
          <Match when={tab() === 'news'}>
            <For each={news().slice(0, 150)} fallback={<p class="empty">{none(`None of the monitored newsrooms has named ${place() ?? 'a place'} in the time window.`, 'news')}</p>}>{(e) => <Row e={e} />}</For>
          </Match>
        </Switch>
      </div>
    </>
  )
}

export function Row(p: { e: Ev; note?: string }) {
  // The title of an earthquake and the reason for an outage or storm already give the size.
  const size = () => (p.e.kind === 'quake' ? `${num(p.e.depth)} km deep` : p.e.kind === 'outage' || (p.e.kind === 'storm' && p.e.why?.startsWith('Winds')) ? '' : measure(p.e))
  const why = () => (p.e.kind === 'news' ? p.e.tag : p.e.kind === 'quake' && p.e.why?.startsWith('Magnitude') ? '' : p.e.why)
  const sub = () => [p.note, size(), why()].filter(Boolean).map((s) => s![0].toUpperCase() + s!.slice(1)).join('. ')
  return (
    <button class={`alert l${p.e.level}`} classList={{ new: p.e.level >= 2 && !isAcked(p.e), seen: isAcked(p.e) }} aria-current={selected() === p.e.id}
      onClick={() => { chooseEvent(p.e.id); if (p.e.level >= 2) acknowledge([p.e]) }}>
      <i /><Glyph kind={p.e.kind} size={16} />
      <span class="what"><b class={p.e.kind === 'news' ? '' : 'cut'}>{p.e.title}</b><small class="cut">{sub()}</small></span>
      <span class="age">{describeAge(p.e, time())}</span>
    </button>
  )
}
