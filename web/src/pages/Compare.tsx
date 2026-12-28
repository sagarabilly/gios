import { createEffect, createMemo, createSignal, For, on, Show } from 'solid-js'
import { FACTS, factOf, GROUPS } from '../lib/facts'
import { faith, nations, ranking, regime, leader } from '../lib/nations'
import { homeLand } from '../lib/home'
import { boot, chooseTheatre, countryName, layers, living, setLayer, stats, theatre } from '../state'
import { Key } from '../ui/bits'

const KEEP = 'gios.compare', MOST = 5
const kept = (): string[] => { try { const l = JSON.parse(localStorage.getItem(KEEP) ?? '[]'); return Array.isArray(l) ? l.filter((x) => typeof x === 'string').slice(0, MOST) : [] } catch { return [] } }

/** Any figure for any few countries beside each other, and any figure for all of them. */
export function Compare() {
  const [list, setList] = createSignal<string[]>(kept())
  const keep = (l: string[]) => (setList(l), localStorage.setItem(KEEP, JSON.stringify(l)))
  // The first time there is something to look at: home and two very different neighbours of the list.
  createEffect(on(() => boot()?.theatres.length, (n) => { if (n && !list().length) setList([...new Set([homeLand() ?? 'IDN', ...boot()!.theatres.map((t) => t.iso3)])].slice(0, 3)) }))
  createEffect(on(theatre, (iso) => { if (iso && !list().includes(iso)) keep([...list().slice(0, MOST - 1), iso]) }))
  const names = createMemo(() => Object.entries(boot()?.countries ?? {}).sort((a, b) => a[1].localeCompare(b[1])))
  const fact = () => factOf(layers.shade) ?? factOf('gdpPerCapita')!
  const all = () => ranking(fact().key)
  const [whole, setWhole] = createSignal(false)
  return (
    <>
      <div class="head"><h2>Compare</h2><span class="fill" />
        <select class="field" aria-label="Add a country" disabled={list().length >= MOST} onChange={(e) => { if (e.currentTarget.value) keep([...list(), e.currentTarget.value]); e.currentTarget.value = '' }}>
          <option value="">{list().length >= MOST ? `At most ${MOST} countries` : 'Add a country'}</option><For each={names().filter(([k]) => !list().includes(k))}>{([k, n]) => <option value={k}>{n}</option>}</For>
        </select>
      </div>
      <div class="scroll"><div class="page">
        <table class="rows compare">
          <thead><tr><th>Figure</th><For each={list()}>{(iso) => <th class="n"><button class="pick cut" onClick={() => chooseTheatre(iso)}>{countryName(iso)}</button> <button class="dim" aria-label={`Take ${countryName(iso)} out`} title="Take out" onClick={() => keep(list().filter((x) => x !== iso))}>×</button></th>}</For><th class="n fit">World</th></tr></thead>
          <tbody>
            <tr><td class="dim">Led by</td><For each={list()}>{(iso) => <td class="n cut" title={leader(iso)?.role}>{leader(iso)?.name ?? '–'}</td>}</For><td /></tr>
            <tr><td class="dim">Government, by V-Dem</td><For each={list()}>{(iso) => <td class="n cut" title={nations()?.[iso]?.form}>{regime(iso)?.v ?? '–'}</td>}</For><td /></tr>
            <tr><td class="dim">Largest religious group</td><For each={list()}>{(iso) => <td class="n cut">{faith(iso)?.v.replace('Religiously Unaffiliated', 'No religion') ?? '–'}</td>}</For><td /></tr>
            <For each={GROUPS}>{([name, facts]) => (
              <>
                <tr><th colspan={list().length + 2}><h3>{name}</h3></th></tr>
                <For each={facts}>{(f) => {
                  const v = (iso: string) => stats()?.[iso]?.facts[f.key]
                  const top = createMemo(() => Math.max(...list().map((i) => v(i)?.v ?? -Infinity)))
                  return (
                    <tr class="go" aria-selected={fact().key === f.key} title={`${f.about}. ${f.by ?? 'World Bank'}. Press to rank all countries`} onClick={() => setLayer('shade', f.key)}>
                      <td class="cut"><button>{f.name}</button></td>
                      <For each={list()}>{(iso) => <td class="n" title={v(iso) ? String(v(iso)!.y) : 'No figure is published'}>{v(iso) ? (list().length > 1 && v(iso)!.v === top() ? <b>{f.show(v(iso)!.v)}</b> : f.show(v(iso)!.v)) : '–'}</td>}</For>
                      <td class="n fit dim">{living()?.WLD?.facts[f.key] ? f.show(living()!.WLD.facts[f.key].v) : ''}</td>
                    </tr>
                  )
                }}</For>
              </>
            )}</For>
          </tbody>
        </table>
        <p class="note">The highest of each row is bold, which does not mean the best. Point at a number for its year. Years differ between countries. “World” stands where the source publishes a figure for the whole world.</p>
        <section>
          <h3>{fact().name}, all {all().length} countries</h3>
          <p class="note">{fact().about}. {fact().by ?? 'World Bank'}.</p>
          <div class="ranks"><For each={whole() ? all() : all().slice(0, 45)}>{(x, i) => <button class="kv" aria-pressed={list().includes(x.iso)} onClick={() => chooseTheatre(x.iso)}><span><small class="dim mono">{i() + 1}</small> {countryName(x.iso)}</span><span>{fact().show(x.v)}</span></button>}</For></div>
          <Show when={all().length > 45}><Key onPress={() => setWhole(!whole())}>{whole() ? 'Show fewer' : 'Show all'}</Key></Show>
        </section>
        <p class="note">{FACTS.length} figures can be compared.</p>
      </div></div>
    </>
  )
}
