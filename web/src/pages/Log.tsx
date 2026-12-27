import { createEffect, createMemo, createSignal, For, on, Show } from 'solid-js'
import type { Entry, LogCat } from '../lib/types'
import { num, utc, utcDay } from '../lib/fmt'
import { follow, journal } from '../state'
import { Choice, Key } from '../ui/bits'

const NAMES: Record<LogCat, string> = { event: 'Events', notice: 'Changes', engine: 'Engine', report: 'Report', feed: 'Feeds', radio: 'Radio', system: 'System' }
const ABOUT: Record<LogCat, string> = {
  event: 'New events and events that became more serious', notice: 'Changes in what is not an event: travel advice, aircraft calling for help, sea routes, interest rates, prices, online services', engine: 'Links found or withdrawn', report: 'The daily report',
  feed: 'Every fetch, and every failure', radio: 'Stations played', system: 'Starts, stops and settings',
}
const STEP = 300

/** What GIOS did and what it noticed, line by line. */
export function Log() {
  const [off, setOff] = createSignal<ReadonlySet<LogCat>>(new Set(['feed']))
  const [min, setMin] = createSignal<0 | 1 | 2>(0)
  const [q, setQ] = createSignal('')
  const [held, setHeld] = createSignal<Entry[] | null>(null)
  const [most, setMost] = createSignal(STEP)
  const all = () => held() ?? journal()
  const words = createMemo(() => q().toLowerCase().split(/\s+/).filter(Boolean))
  const list = createMemo(() => all().filter((e) => (e.lv >= min() && (!off().has(e.cat) || (e.cat === 'feed' && e.lv >= 2))) && words().every((w) => `${e.text} ${e.src ?? ''}`.toLowerCase().includes(w))).reverse())
  createEffect(on([off, min, q], () => setMost(STEP), { defer: true }))
  const counts = createMemo(() => { const m = new Map<LogCat, number>(); for (const e of all()) m.set(e.cat, (m.get(e.cat) ?? 0) + 1); return m })
  const flip = (c: LogCat) => { const s = new Set(off()); if (!s.delete(c)) s.add(c); setOff(s) }
  const save = () => {
    const text = [...list()].reverse().map((e) => `${new Date(e.t).toISOString()}\t${['routine', 'note', 'caution', 'fault'][e.lv]}\t${e.cat}\t${e.src ?? ''}\t${e.text}`).join('\r\n')
    const a = document.createElement('a')
    a.href = URL.createObjectURL(new Blob([`time (UTC)\tlevel\tkind\tsource\ttext\r\n${text}\r\n`], { type: 'text/tab-separated-values' }))
    a.download = `gios-log-${new Date().toISOString().slice(0, 16).replace(':', '')}.tsv`
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 5000)
  }
  return (
    <>
      <div class="head"><h2>Log</h2><span class="dim">{num(list().length)} of {num(all().length)} lines</span><span class="fill" />
        <Key on={!!held()} title="Stop the list from moving while you read" onPress={() => setHeld(held() ? null : journal())}>{held() ? `Continue, ${num(journal().filter((e) => e.id > (held()!.at(-1)?.id ?? 0)).length)} new` : 'Pause'}</Key>
        <Key title="Save the lines shown as a file" disabled={!list().length} onPress={save}>Save as file</Key>
      </div>
      <div style={{ padding: '6px 10px', 'border-bottom': '1px solid var(--line)', display: 'grid', gap: '5px' }}>
        <div class="keys"><For each={Object.keys(NAMES) as LogCat[]}>{(c) => <Key on={!off().has(c)} title={ABOUT[c]} onPress={() => flip(c)}>{NAMES[c]} <span class="mono" style={{ opacity: 0.7 }}>{counts().get(c) ?? 0}</span></Key>}</For></div>
        <div class="row"><input class="field fill" type="text" placeholder="Search the log" aria-label="Search the log" spellcheck={false} value={q()} onInput={(e) => setQ(e.currentTarget.value)} /><Choice<0 | 1 | 2> label="At least" value={min()} onPick={setMin} options={[[0, 'All'], [1, 'Notes'], [2, 'Problems and alerts']]} /></div>
      </div>
      <div class="scroll log">
        <For each={list().slice(0, most())} fallback={<p class="empty">No line matches.{off().size ? ' Some kinds are switched off above.' : ''}</p>}>{(e, i) => (
          <>
            <Show when={i() === 0 || utcDay(list()[i() - 1]?.t / 1000) !== utcDay(e.t / 1000)}><div class="day">{utcDay(e.t / 1000, true)}</div></Show>
            <Show when={e.ref} fallback={<div class="line"><Cells e={e} /></div>}><button class="line" onClick={() => follow(e.ref)}><Cells e={e} /></button></Show>
          </>
        )}</For>
        <Show when={list().length > most()}><button class="empty pick" onClick={() => setMost(most() + STEP)}>Show earlier lines</button></Show>
        <p class="note" style={{ padding: '10px' }}>Times are UTC. GIOS keeps two weeks of notes on this computer. Feed lines are switched off at first because there are many, but failures always show.</p>
      </div>
    </>
  )
}
const Cells = (p: { e: Entry }) => (
  <>
    <time>{utc(p.e.t / 1000, true)}</time><span class="cat">{NAMES[p.e.cat] ?? p.e.cat}</span>
    <span class={`wrap ${p.e.lv >= 2 ? `l${p.e.lv}` : p.e.lv ? '' : 'dim'}`}>{p.e.text}{p.e.src && !p.e.text.includes(p.e.src) ? <span class="dim"> {p.e.src}</span> : ''}{p.e.ref && !p.e.ref.startsWith('page:') ? <span class="pick"> ›</span> : ''}</span>
  </>
)
