/** The small instruments that make up the overview. */
import { Show, type JSX } from 'solid-js'
import { PAGE } from '../lib/icons'
import { setPage, type Page } from '../state'
import { Icon } from './bits'

/** One small instrument. Its name opens the page that has the rest. */
export function Tile(p: { name: string; page: Page; side?: JSX.Element; wide?: boolean; full?: boolean; go?: () => void; children: JSX.Element }) {
  return (
    <section class="tile" classList={{ wide: p.wide, full: p.full }} aria-label={p.name}>
      <header><button onClick={() => (p.go ? p.go() : setPage(p.page))} title={PAGE[p.page].about}><Icon d={PAGE[p.page].icon} size={12} /><span class="cut">{p.name}</span></button><span>{p.side}</span></header>
      {p.children}
    </section>
  )
}
/** A name and its value on one line, which may lead somewhere. */
export function Kv(p: { k: JSX.Element; v: JSX.Element; ink?: string; go?: () => void; title?: string }) {
  return <Show when={p.go} fallback={<div class="kv" title={p.title}><span class="dim">{p.k}</span><span class={p.ink}>{p.v}</span></div>}><button class="kv" title={p.title} onClick={() => p.go!()}><span>{p.k}</span><span class={p.ink}>{p.v}</span></button></Show>
}
