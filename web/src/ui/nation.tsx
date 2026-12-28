/** Parts that the pages about countries share. */
import { createMemo, createSignal, For, Show, type JSX } from 'solid-js'
import type { Shares } from '../lib/types'
import { FACTS, type Fact } from '../lib/facts'
import { num } from '../lib/fmt'
import { ranking, standing, type Standing } from '../lib/nations'
import { chooseTheatre, countryName, layers, place, setLayer, theatre } from '../state'
import { Key } from './bits'
import { nth } from './Strip'

/** The head of a page about countries: its name, whose figures it shows, and the way back to the world. */
export function Title(p: { name: string; children?: JSX.Element }) {
  return (
    <div class="head"><h2>{p.name}</h2><span class="dim cut">{place() || 'Whole world'}</span><span class="fill" />{p.children}<Show when={theatre()}><Key onPress={() => chooseTheatre(null)}>Whole world</Key></Show></div>
  )
}

/** A country's name that opens it. */
export const Land = (p: { iso: string }) => <button class="pick" onClick={() => chooseTheatre(p.iso)}>{countryName(p.iso) || p.iso}</button>

/** Shares as bars, the largest first, all on one scale. */
export function Bars(p: { rows: readonly (readonly [name: string, v: number, title?: string])[]; max?: number; fmt?: (v: number) => string; ink?: string; go?: (name: string) => void }) {
  const max = () => p.max ?? Math.max(...p.rows.map((r) => r[1]), 1e-9)
  const show = (v: number) => (p.fmt ?? ((x: number) => (x > 0 && x < 0.1 ? '<0.1%' : `${num(x, x < 10 ? 1 : 0)}%`)))(v)
  return (
    <div class="spans wide">
      <For each={p.rows}>{([name, v, title]) => (
        <><Show when={p.go} fallback={<span class="cut" title={title ?? name}>{name}</span>}><button class="cut pick" title={title ?? name} onClick={() => p.go!(name)}>{name}</button></Show><i><b style={{ width: `${Math.max(v > 0 ? 0.6 : 0, (v / max()) * 100)}%`, background: p.ink }} /></i><span class="n mono">{show(v)}</span></>
      )}</For>
    </div>
  )
}

/**
 * Peoples, languages or religions as the Factbook lists them. Where the shares
 * do not add up to a whole, the rest is shown instead of being hidden.
 */
export function Makeup(p: { name: string; of?: Shares; rest?: string }) {
  const sum = () => (p.of?.of ?? []).reduce((a, x) => a + x[1], 0)
  const rows = createMemo(() => {
    const l = (p.of?.of ?? []).map(([n, v]) => [n[0].toUpperCase() + n.slice(1), v] as const)
    return sum() < 97 ? [...l, ['Not told', 100 - sum()] as const] : l
  })
  return (
    <section>
      <h3>{p.name}{p.of?.year ? <span class="dim">, {p.of.year}</span> : ''}</h3>
      <Show when={p.of?.text || p.of?.of?.length} fallback={<p class="note">Nothing is told.</p>}>
        <Show when={p.of?.of?.length} fallback={<p class="note">{p.of!.text}</p>}>
          <Bars rows={rows()} max={100} />
          <Show when={sum() > 104}><p class="note">People could name more than one, so these add up to more than 100%.</p></Show>
        </Show>
        <Show when={p.of?.note}><p class="note">{p.of!.note}</p></Show>
      </Show>
    </section>
  )
}

/** Where a figure lies among all countries, from the lowest at the left to the highest at the right. */
const Dot = (p: { at: number }) => <i class="standing" aria-hidden="true"><b style={{ left: `${p.at * 100}%` }} /></i>

/** One country's figures beside those of the world. A press paints all countries by the figure. */
export function Standings(p: { iso: string; facts: readonly Fact[]; name?: string }) {
  const rows = createMemo(() => p.facts.flatMap((f) => { const s = standing(f.key, p.iso); return s ? [s] : [] }))
  const none = createMemo(() => p.facts.filter((f) => !rows().some((r) => r.fact.key === f.key)))
  return (
    <section>
      <Show when={p.name}><h3>{p.name}</h3></Show>
      <table class="rows">
        <thead><tr><th>Figure</th><th class="n fit">{countryName(p.iso)}</th><th class="n fit" title="Half of all countries have more, half have less">Middle</th><th class="n fit">Rank</th><th style={{ width: '92px' }}>Low to high</th></tr></thead>
        <tbody><For each={rows()} fallback={<tr><td colspan="5" class="dim">No figures are published.</td></tr>}>{(r) => (
          <tr class="go" aria-selected={layers.shade === r.fact.key} title={`${r.fact.about}. ${r.fact.by ?? 'World Bank'}, ${r.y}`} onClick={() => setLayer('shade', layers.shade === r.fact.key ? '' : r.fact.key)}>
            <td class="cut"><button>{r.fact.name}</button> <Show when={r.y < new Date().getUTCFullYear() - 4}><small class="dim">{r.y}</small></Show></td><td class="n fit">{r.fact.show(r.v)}</td><td class="n fit dim">{r.fact.show(r.middle)}</td><td class="n fit dim">{r.rank} of {r.of}</td><td><Dot at={r.share} /></td>
          </tr>
        )}</For></tbody>
      </table>
      <Show when={none().length}><p class="note">No figure for: {none().map((f) => f.name.toLowerCase()).join(', ')}.</p></Show>
    </section>
  )
}

/** The figures in which a country is far from most others, in words. */
export function StandOut(p: { iso: string; rows: Standing[] }) {
  return (
    <Show when={p.rows.length} fallback={<p class="note">In none of these figures is it among the highest or lowest seventh.</p>}>
      <ul class="stand"><For each={p.rows}>{(r) => (
        <li title={`${r.fact.about}. ${r.fact.by ?? 'World Bank'}, ${r.y}`}><b>{r.fact.show(r.v)}</b><span>{r.fact.name}<small class="dim">{r.share > 0.5 ? (r.rank === 1 ? 'highest' : `${nth(r.rank)} highest`) : r.of - r.rank === 0 ? 'lowest' : `${nth(r.of - r.rank + 1)} lowest`} of {r.of}, the middle is {r.fact.show(r.middle)}</small></span></li>
      )}</For></ul>
    </Show>
  )
}

/** Both ends of a list of countries for a figure of one's choice, which also paints the globe. */
export function Ranks(p: { facts: readonly Fact[]; start: string; rows?: number }) {
  const known = () => p.facts.find((f) => f.key === layers.shade)
  const [key, setKey] = createSignal(p.start)
  const fact = () => known() ?? p.facts.find((f) => f.key === key())!
  const list = () => ranking(fact().key)
  const pick = (k: string) => (setKey(k), setLayer('shade', k))
  const n = () => p.rows ?? 10
  const Half = (h: { name: string; from: number; l: { iso: string; v: number; y: number }[] }) => (
    <table class="rows"><thead><tr><th colspan="2">{h.name}</th><th class="n fit">Year</th></tr></thead><tbody><For each={h.l}>{(x) => <tr class="go" onClick={() => chooseTheatre(x.iso)}><td class="cut"><button>{countryName(x.iso)}</button></td><td class="n fit">{fact().show(x.v)}</td><td class="n fit dim">{x.y}</td></tr>}</For></tbody></table>
  )
  return (
    <section>
      <h3>Compare all countries</h3>
      <div class="keys wrap"><For each={p.facts}>{(f) => <Key on={fact().key === f.key} title={f.about} onPress={() => pick(f.key)}>{f.name}</Key>}</For></div>
      <p class="note">{fact().about}. {fact().by ?? 'World Bank'}, {list().length} countries. The globe is painted by it.</p>
      <div class="two even"><Half name="Highest" from={0} l={list().slice(0, n())} /><Half name="Lowest" from={-n()} l={list().slice(-n()).reverse()} /></div>
    </section>
  )
}

/** A name and a text beside it, left out where there is none. */
export const Line = (p: { k: string; v?: string }) => <Show when={p.v}><dt>{p.k}</dt><dd>{p.v}</dd></Show>
export const factsOf = (...keys: string[]) => keys.map((k) => FACTS.find((f) => f.key === k)!)
