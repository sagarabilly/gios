import { createEffect, createMemo, createSignal, For, on, onCleanup, Show, type JSX } from 'solid-js'
import type { Kind, Level } from '../lib/types'
import { GLYPHS } from '../lib/glyph'
import { LEVELS } from '../lib/fmt'
import { calm } from '../lib/theme'
import { boot } from '../state'

/** How many lines of a long list fill the window, from 40 up. */
export const lines = () => Math.max(40, Math.ceil((innerHeight - 260) / 185) * 10)

export function Glyph(p: { kind: Kind; size?: number }) {
  return (
    <svg class="glyph" width={p.size ?? 16} height={p.size ?? 16} viewBox="0 0 24 24" aria-hidden="true">
      <path d={GLYPHS[p.kind].s} fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
      <path d={GLYPHS[p.kind].f} fill="currentColor" />
    </svg>
  )
}

/** A line drawing, such as the symbol of a page. */
export const Icon = (p: { d: string; size?: number; fill?: boolean }) => (
  <svg width={p.size ?? 16} height={p.size ?? 16} viewBox="0 0 24 24" fill={p.fill ? 'currentColor' : 'none'} stroke={p.fill ? 'none' : 'currentColor'} stroke-width="1.6" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true"><path d={p.d} /></svg>
)

/** A reading that glows for a moment when it changes, so the eye finds what moved. */
export function Live(p: { v: string | number; class?: string }) {
  let el!: HTMLSpanElement
  const v = createMemo(() => p.v) // tells of a new value, not of every time it was worked out again
  createEffect(on(v, () => void (calm.matches || el.animate([{ opacity: 0.45, textShadow: '0 0 9px currentColor' }, { opacity: 1, textShadow: '0 0 0 transparent' }], { duration: 850, easing: 'ease-out' })), { defer: true }))
  return <span ref={el} class={p.class}>{v()}</span>
}

export function Badge(p: { level: Level }) {
  return <span class={`badge l${p.level}`}>{LEVELS[p.level]}</span>
}

export function Key(p: { on?: boolean; onPress: () => void; label?: string; title?: string; disabled?: boolean; class?: string; children: JSX.Element }) {
  return (
    <button type="button" class={`key ${p.class ?? ''}`} aria-pressed={p.on ?? undefined} aria-label={p.label} title={p.title} disabled={p.disabled} onClick={p.onPress}>
      {p.children}
    </button>
  )
}

/** One choice out of a few, such as a time range. */
export function Choice<V extends string | number>(p: { options: readonly (readonly [V, string])[]; value: V; onPick: (v: V) => void; label: string }) {
  return (
    <div class="keys" role="group" aria-label={p.label}>
      <For each={p.options}>{([v, name]) => <Key on={p.value === v} onPress={() => p.onPick(v)}>{name}</Key>}</For>
    </div>
  )
}

/** Whether a list has more to scroll to than is in sight, how to tell it which list, and a way to make it look again. */
export function useMore(): [() => boolean, (box: HTMLElement) => void, () => void] {
  let box: HTMLElement | undefined
  const [more, setMore] = createSignal(false)
  const look = () => void (box && setMore(box.scrollTop + box.clientHeight < box.scrollHeight - 6))
  const o = new ResizeObserver(look)
  onCleanup(() => o.disconnect())
  return [more, (el) => { box = el; queueMicrotask(() => [el, ...el.children].forEach((x) => o.observe(x))) }, look]
}

/** By which column a table is ordered: 1 for the smallest first, -1 for the largest. */
export type Order<K extends string> = [K, 1 | -1]
/** A new list in that order. Whatever has no figure comes last, whichever way it is turned. */
export function sorted<T>(l: readonly T[], key: (x: T) => string | number | null, way: 1 | -1): T[] {
  const rows = l.map((x) => [key(x), x] as const)
  return rows.sort(([a], [b]) => (a === null ? (b === null ? 0 : 1) : b === null ? -1 : typeof a === 'string' ? a.localeCompare(b as string) * way : (a - (b as number)) * way)).map((r) => r[1])
}
/** The heading of a column that orders its table. Pressed again, it turns the order around. */
export function Th<K extends string>(p: { k: K; by: Order<K>; onSort: (o: Order<K>) => void; first?: 1 | -1; class?: string; title?: string; children: JSX.Element }) {
  const on = () => p.by[0] === p.k
  return (
    <th class={`sort ${p.class ?? ''}`} title={p.title} aria-sort={on() ? (p.by[1] > 0 ? 'ascending' : 'descending') : undefined} onClick={() => p.onSort([p.k, on() ? (-p.by[1] as 1 | -1) : (p.first ?? -1)])}>
      {p.children}<i class="way">{on() ? (p.by[1] > 0 ? '▲' : '▼') : ''}</i>
    </th>
  )
}

/** Where the pointer is in a drawing, in the drawing's own measure, which differs from the screen's when the text is larger. */
export function inside(e: PointerEvent & { currentTarget: Element }): { x: number; y: number; w: number } {
  const b = e.currentTarget.getBoundingClientRect(), k = (e.currentTarget as Element & { currentCSSZoom?: number }).currentCSSZoom ?? 1
  return { x: (e.clientX - b.left) / k, y: (e.clientY - b.top) / k, w: b.width / k }
}

export function useWidth(): [() => number, (el: HTMLElement) => void] {
  const [w, set] = createSignal(300)
  const o = new ResizeObserver((l) => set(Math.max(60, Math.floor(l[l.length - 1].target.clientWidth))))
  onCleanup(() => o.disconnect())
  return [w, (el) => (o.disconnect(), o.observe(el))] // it may come later than the page, or again and again
}

/** A picture from outside, with words in its place if it cannot be had, instead of a torn frame. */
export function Photo(p: { src: string; alt: string; width?: number; height?: number; style?: JSX.CSSProperties }) {
  const [gone, setGone] = createSignal('')
  return (
    <Show when={gone() !== p.src} fallback={<span class="gone" style={{ ...p.style, width: p.style?.width ?? `${p.width}px`, 'min-height': p.height ? `${p.height}px` : '60px' }}>This picture cannot be fetched right now.</span>}>
      <img src={p.src} alt={p.alt} width={p.width} height={p.height} style={p.style} onError={() => setGone(p.src)} />
    </Show>
  )
}

/**
 * Links that leave GIOS. News is indexed by software from thousands of sites
 * nobody has vetted, so any address outside the known publishers asks first.
 */
const KNOWN = ['bbc.co.uk', 'bbc.com', 'theguardian.com', 'aljazeera.com', 'dw.com', 'france24.com', 'npr.org', 'un.org', 'who.int', 'abc.net.au', 'antaranews.com', 'thehindu.com', 'dawn.com', 'thedailystar.net', 'agenciabrasil.ebc.com.br', 'japantimes.co.jp', 'premiumtimesng.com', 'channelnewsasia.com', 'aa.com.tr', 'rfi.fr', 'sabcnews.com', 'ansa.it', 'yna.co.kr', 'batimes.com.ar', 'cbc.ca', 'saudigazette.com.sa', 'gov', 'europa.eu', 'go.id', 'go.jp', 'gdacs.org', 'emsc-csem.org', 'wmo.int', 'gatech.edu', 'si.edu', 'gfz.de', 'gfz-potsdam.de', 'worldbank.org', 'openstreetmap.org', 'openfreemap.org', 'accessnow.org', 'open-meteo.com', 'celestrak.org', 'opensky-network.org', 'gdeltproject.org', 'frankfurter.dev', 'adsb.fi', 'geonames.org', 'naturalearthdata.com', 'wikipedia.org', 'wikidata.org', 'itu.int', 'gov.uk', 'gc.ca', 'unhcr.org', 'thespacedevs.com', 'rainviewer.com', 'vliz.be', 'ioc-sealevelmonitoring.org', 'radio-browser.info', 'date.nager.at', 'nager.at', 'githubusercontent.com', 'github.com', 'creativecommons.org', 'noaa.gov', 'aisstream.io', 'bitso.com', 'elexon.co.uk', 'coin.z.com', 'bis.org', 'gov.bd', 'indodax.com', 'kystverket.no', 'niggrid.org', 'nsidc.org', 'pancanal.com', 'imf.org', 'caiso.com', 'gob.mx', 'coingecko.com', 'finnhub.io', 'digitraffic.fi', 'energidataservice.dk', 'fao.org', 'unesco.org', 'ipu.org', 'ourworldindata.org', 'climatetrace.org', 'v-dem.net', 'pewresearch.org', 'kraken.com', 'mardep.gov.hk', 'misoenergy.org', 'newyorkfed.org', 'ons.org.br', 'hawaii.edu', 'rte-france.com', 'seismicportal.eu', 'smard.de', 'statnett.no', 'taipower.com.tw', 'tepco.co.jp', 'oecd.org', 'cloudflarestatus.com', 'azure.status.microsoft', 'discordstatus.com', 'health.aws.amazon.com', 'slack-status.com', 'status.claude.com', 'status.cloud.google.com', 'status.digitalocean.com', 'status.dropbox.com', 'status.epicgames.com', 'status.openai.com', 'status.proton.me', 'canvastatus.com', 'githubstatus.com', 'redditstatus.com', 'wikimediastatus.net', 'zoomstatus.com']
export const [leaving, setLeaving] = createSignal<string | null>(null)
export function vetted(url: string): boolean {
  try {
    const u = new URL(url)
    return u.protocol === 'https:' && KNOWN.some((k) => u.hostname === k || u.hostname.endsWith('.' + k))
  } catch {
    return false
  }
}
export function Out(p: { url?: string; children: JSX.Element; class?: string }) {
  return (
    <Show when={p.url && /^https?:/.test(p.url)} fallback={<span class={p.class}>{p.children}</span>}>
      <a
        class={p.class} href={p.url} target="_blank" rel="noopener noreferrer"
        onClick={(e) => {
          if (vetted(p.url!)) return
          e.preventDefault()
          setLeaving(p.url!)
        }}
      >
        {p.children}
      </a>
    </Show>
  )
}
export function Leaving() {
  let box: HTMLDialogElement | undefined
  createEffect(() => (leaving() ? box?.showModal() : box?.close()))
  return (
    <dialog ref={box} class="sheet" style={{ margin: 'auto', padding: '18px', 'max-width': '460px', color: 'var(--ink)', position: 'fixed' }} onClose={() => setLeaving(null)}>
      <h2 style={{ 'font-size': '15px' }}>Open a site GIOS has not vetted?</h2>
      <p class="note" style={{ margin: '8px 0 12px' }}>This report was found by software, not chosen by an editor. The address is:</p>
      <p class="mono" style={{ 'overflow-wrap': 'anywhere', 'margin-bottom': '16px' }}>{leaving()}</p>
      <div class="keys" style={{ 'justify-content': 'flex-end', gap: '8px' }}>
        <Key onPress={() => setLeaving(null)}>Stay here</Key>
        <Key onPress={() => (window.open(leaving()!, '_blank', 'noopener,noreferrer'), setLeaving(null))}>Open site</Key>
      </div>
    </dialog>
  )
}

export const kindName = (k: Kind) => boot()?.kinds.find((x) => x.kind === k)?.name ?? 'Headlines'
