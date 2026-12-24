import { createMemo, createSignal, For, onMount } from 'solid-js'
import type { Ev } from '../lib/types'
import { describeAge } from '../lib/fmt'
import { alerts, boot, chooseCity, chooseEvent, chooseTheatre, events, now, serious, setPage, type Page } from '../state'
import { Glyph } from './bits'

export const PAGES: [Page, string, string][] = [
  ['alerts', 'Alerts', 'What needs attention'], ['links', 'Links', 'Relationships between events'], ['seismic', 'Seismic', 'Earthquakes, tsunamis, volcanoes'],
  ['weather', 'Weather', 'Storms, floods, warnings'], ['fire', 'Fire & air', 'Wildfires and air quality'], ['space', 'Space', 'Sun, solar wind, asteroids'],
  ['society', 'Society', 'Networks, unrest, health, news'], ['report', 'Report', 'Daily situation report'], ['system', 'System', 'Feeds and sources'],
]
const plain = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()

interface Hit { name: string; about: string; score: number; ev?: Ev; go: () => void }

/** Type a few letters to jump to any country, city, event or page. */
export function Goto(p: { onClose: () => void }) {
  let input!: HTMLInputElement
  const [q, setQ] = createSignal('')
  const [i, setI] = createSignal(0)
  onMount(() => input.focus())
  const hits = createMemo<Hit[]>(() => {
    const words = plain(q()).split(/\s+/).filter(Boolean)
    const out: Hit[] = []
    const add = (name: string, extra: string, about: string, bonus: number, go: () => void, ev?: Ev) => {
      const n = plain(name), all = `${n} ${plain(extra)}`
      if (!words.every((w) => all.includes(w))) return
      out.push({ name, about, ev, go, score: bonus + (words[0] && n.startsWith(words[0]) ? 6 : 0) + (n === words.join(' ') ? 8 : 0) })
    }
    for (const [k, name, about] of PAGES) add(name, about, 'Page', words.length ? 3 : 4, () => setPage(k))
    for (const t of boot()?.theatres ?? []) {
      add(t.short, `${t.name} ${t.iso3}`, 'Country', 5, () => chooseTheatre(t.iso3))
      if (words.length) for (const c of t.cities) add(c.name, `${c.admin} ${t.name}`, `City, ${t.short}`, 4, () => chooseCity(c))
    }
    if (words.length) {
      let n = 0
      for (const e of [...events.values()].sort((a, b) => Number(b.open ?? 0) - Number(a.open ?? 0) || b.t0 - a.t0)) {
        const before = out.length
        add(e.title, e.id, describeAge(e, now()), e.level + (e.t0 > now() - 86400 * 3 ? 1 : -2), () => chooseEvent(e.id), e)
        if (out.length > before && ++n > 60) break
      }
    } else for (const e of alerts().filter((x) => x.level >= 2).sort(serious).slice(0, 6)) add(e.title, '', describeAge(e, now()), 1, () => chooseEvent(e.id), e)
    return out.sort((a, b) => b.score - a.score).slice(0, 40)
  })
  const run = (h?: Hit) => (h?.go(), p.onClose())
  return (
    <div class="veil" onPointerDown={(e) => e.target === e.currentTarget && p.onClose()}>
      <div class="sheet goto" style={{ position: 'static' }} role="dialog" aria-label="Go to">
        <input ref={input} type="text" placeholder="Country, city, event or page" aria-label="Country, city, event or page" spellcheck={false} value={q()}
          onInput={(e) => { setQ(e.currentTarget.value); setI(0) }}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') setI(Math.min(hits().length - 1, i() + 1))
            else if (e.key === 'ArrowUp') setI(Math.max(0, i() - 1))
            else if (e.key === 'Enter') run(hits()[i()])
            else if (e.key === 'Escape') p.onClose()
            else return
            e.preventDefault()
          }} />
        <ul class="scroll" style={{ padding: '5px 0' }}>
          <For each={hits()} fallback={<li class="empty">Nothing matches. Try a country, a city such as Surabaya, or a word from an event.</li>}>{(h, k) => (
            <li><button classList={{ at: k() === i() }} ref={(el) => queueMicrotask(() => k() === i() && el.scrollIntoView?.({ block: 'nearest' }))} onPointerMove={() => setI(k())} onClick={() => run(h)}>
              <span class={h.ev ? `l${h.ev.level}` : 'dim'}>{h.ev ? <Glyph kind={h.ev.kind} size={15} /> : '›'}</span><span class="cut">{h.name}</span><span class="dim">{h.about}</span>
            </button></li>
          )}</For>
        </ul>
      </div>
    </div>
  )
}
