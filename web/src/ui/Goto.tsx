import { createMemo, createSignal, For, onMount } from 'solid-js'
import type { Airports, Ev, Metar, Station } from '../lib/types'
import { describeAge } from '../lib/fmt'
import { airportName } from '../lib/flying'
import { PAGE } from '../lib/icons'
import { AUTO, setTheme, THEMES } from '../lib/theme'
import { play, where } from '../lib/tuner'
import { alerts, boot, chooseCity, chooseEvent, chooseTheatre, data, events, get, now, PAGES, serious, setPage } from '../state'
import { Glyph } from './bits'
import { lookAt } from './Scope'

const plain = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
/** Words people type for a page that its name does not contain. */
const ALSO: Partial<Record<(typeof PAGES)[number], string>> = {
  guide: 'emergency numbers 911 112 police ambulance fire travel advice sos phone', log: 'journal history logs', about: 'licence license credits help keys version privacy', system: 'settings options sound notifications home sources',
  flying: 'airports metar aviation sigmet planes', planet: 'climate co2 ice ocean warming el nino', networks: 'internet outage cyber vulnerability', radio: 'music listen stations', space: 'aurora launch rocket moon asteroid',
}

interface Hit { name: string; about: string; score: number; ev?: Ev; go: () => void }
let stations: Station[] | undefined // the hand-checked list, asked for the first time the search opens

/** Type a few letters to jump to any country, city, airport, station, event or page. */
export function Goto(p: { onClose: () => void }) {
  let input!: HTMLInputElement
  const [q, setQ] = createSignal('')
  const [i, setI] = createSignal(0)
  const [radio, setRadio] = createSignal(stations)
  const ports = data<Airports>('airports')
  const metar = data<Metar>('metar')
  onMount(() => {
    input.focus()
    if (!stations) get<Station[]>('/api/radio').then((l) => setRadio((stations = l)), () => {})
  })
  const lands = createMemo(() => Object.entries(boot()?.countries ?? {}).filter(([iso]) => !boot()!.theatres.some((t) => t.iso3 === iso)))
  const hits = createMemo<Hit[]>(() => {
    const words = plain(q()).split(/\s+/).filter(Boolean)
    const out: Hit[] = []
    const add = (name: string, extra: string, about: string, bonus: number, go: () => void, ev?: Ev) => {
      const n = plain(name), all = `${n} ${plain(extra)}`
      if (!words.every((w) => all.includes(w))) return false
      out.push({ name, about, ev, go, score: bonus + (words[0] && n.startsWith(words[0]) ? 6 : 0) + (n === words.join(' ') ? 8 : 0) })
      return true
    }
    for (const k of PAGES) add(PAGE[k].name, `${PAGE[k].about} ${ALSO[k] ?? ''}`, `Page, key ${PAGE[k].key.toUpperCase()}`, words.length ? 3 : 4, () => setPage(k))
    for (const t of boot()?.theatres ?? []) {
      add(t.short, `${t.name} ${t.iso3}`, 'Country', 5, () => chooseTheatre(t.iso3))
      if (words.length) for (const c of t.cities) add(c.name, `${c.admin} ${t.name}`, `City, ${t.short}`, 4, () => chooseCity(c))
    }
    if (!words.length) {
      for (const e of alerts().filter((x) => x.level >= 2).sort(serious).slice(0, 6)) add(e.title, '', describeAge(e, now()), 1, () => chooseEvent(e.id), e)
      return out.sort((a, b) => b.score - a.score)
    }
    for (const t of [...THEMES, { id: AUTO, name: 'As the computer', about: 'light or dark' }]) add(t.name, `theme colour color look ${t.about}`, 'Theme', 1, () => setTheme(t.id))
    for (const [iso, name] of lands()) add(name, iso, 'Country', 4, () => chooseTheatre(iso))
    if (words[0].length > 2) {
      let n = 0
      const m = metar(), a = ports()
      if (m && a) for (let k = 0; k < m.id.length && n < 12; k++) {
        const x = a[m.id[k]]
        if (x?.[1] || words[0].length === 4) if (add(airportName(a, m.id[k]), `${m.id[k]} ${x?.[1] ?? ''}`, `Airport ${x?.[1] || m.id[k]}`, 1, () => (setPage('flying'), lookAt(m.lat[k], m.lon[k], 0.2)))) n++
      }
      for (const s of radio() ?? []) add(s.name, `${s.place ?? ''} ${s.about ?? ''} radio`, `Play, ${where(s)}`, 1, () => play(s))
    }
    let n = 0
    for (const e of [...events.values()].sort((a, b) => Number(b.open ?? 0) - Number(a.open ?? 0) || b.t0 - a.t0)) {
      if (add(e.title, e.id, describeAge(e, now()), e.level + (e.t0 > now() - 86400 * 3 ? 1 : -2), () => chooseEvent(e.id), e) && ++n > 60) break
    }
    return out.sort((a, b) => b.score - a.score).slice(0, 50)
  })
  const run = (h?: Hit) => (h?.go(), p.onClose())
  return (
    <div class="veil" onPointerDown={(e) => e.target === e.currentTarget && p.onClose()}>
      <div class="sheet goto" style={{ position: 'static' }} role="dialog" aria-label="Go to">
        <input ref={input} type="text" placeholder="Country, city, airport, radio station, event or page" aria-label="Country, city, airport, radio station, event or page" spellcheck={false} value={q()}
          onInput={(e) => { setQ(e.currentTarget.value); setI(0) }}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') setI(Math.min(hits().length - 1, i() + 1))
            else if (e.key === 'ArrowUp') setI(Math.max(0, i() - 1))
            else if (e.key === 'Enter') run(hits()[i()])
            else if (e.key === 'Escape') p.onClose()
            else return
            e.preventDefault()
          }} />
        <ul class="scroll" style={{ padding: '4px 0' }}>
          <For each={hits()} fallback={<li class="empty">Nothing matches. Try a country, a city such as Surabaya, an airport code such as CGK, or a word from an event.</li>}>{(h, k) => (
            <li><button classList={{ at: k() === i() }} ref={(el) => queueMicrotask(() => k() === i() && el.scrollIntoView?.({ block: 'nearest' }))} onPointerMove={() => setI(k())} onClick={() => run(h)}>
              <span class={h.ev ? `l${h.ev.level}` : 'dim'}>{h.ev ? <Glyph kind={h.ev.kind} size={14} /> : '›'}</span><span class="cut">{h.name}</span><span class="dim">{h.about}</span>
            </button></li>
          )}</For>
        </ul>
      </div>
    </div>
  )
}
