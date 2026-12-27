import { createMemo, createResource, createSignal, For, Show } from 'solid-js'
import { the } from '../lib/fmt'
import type { Station } from '../lib/types'
import { homeIso } from '../lib/home'
import { isOn, nowOn, setVolume, station, stop, toggle, trouble, tuned, where } from '../lib/tuner'
import { boot, chooseTheatre, countryName, get, settings, theatre } from '../state'
import { Icon, Key, Out } from '../ui/bits'
import { Meter, PLAY, STOP } from '../ui/Strip'

const plain = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()

/** Public radio: checked stations of the largest countries, and a directory for all others. */
export function Radio() {
  const [q, setQ] = createSignal('')
  const [own] = createResource(() => get<Station[]>('/api/radio'))
  const [list] = createResource(theatre, (iso) => get<{ stations: Station[] | null; note?: string }>(`/api/radio/in/${iso}`).catch(() => ({ stations: null, note: 'The directory has not answered.' })))
  const fits = (s: Station) => plain(q()).split(/\s+/).every((w) => plain(`${s.name} ${s.place ?? ''} ${s.about ?? ''} ${s.lang ?? ''} ${countryName(s.iso3)}`).includes(w))
  const checked = createMemo(() => (own.latest ?? []).filter((s) => (!theatre() || s.iso3 === theatre()) && fits(s)))
  const others = createMemo(() => { const have = new Set(checked().map((s) => s.id)); return (list.latest?.stations ?? []).filter((s) => !have.has(s.id) && s.kind === 'list' && fits(s)) })
  const groups = createMemo(() => {
    const m = new Map<string, Station[]>()
    for (const s of checked()) m.set(s.iso3 ?? '', [...(m.get(s.iso3 ?? '') ?? []), s])
    const home = homeIso()
    const rank = (iso: string) => (iso === home ? 0 : iso === '' ? 1 : 2)
    return [...m].sort((a, b) => rank(a[0]) - rank(b[0]) || countryName(a[0]).localeCompare(countryName(b[0])))
  })
  return (
    <>
      <div class="head"><h2>Radio</h2><span class="dim cut">{theatre() ? countryName(theatre()) : 'around the world'}</span><span class="fill" /><Show when={theatre()}><Key onPress={() => chooseTheatre(null)}>All checked stations</Key></Show></div>
      <Deck />
      <div class="row" style={{ padding: '6px 11px', 'border-bottom': '1px solid var(--line)' }}>
        <input class="field fill" type="text" placeholder="Find a station, place or language" aria-label="Find a station" spellcheck={false} value={q()} onInput={(e) => setQ(e.currentTarget.value)} />
        <select class="field" aria-label="Country" onChange={(e) => chooseTheatre(e.currentTarget.value || null)}>
          <option value="" selected={!theatre()}>Any country</option>
          <For each={Object.entries(boot()?.countries ?? {}).sort((a, b) => a[1].localeCompare(b[1]))}>{([iso, name]) => <option value={iso} selected={theatre() === iso}>{name}</option>}</For>
        </select>
      </div>
      <div class="scroll"><div class="page" style={{ gap: '9px' }}>
        <Show when={checked().length} fallback={<Show when={!theatre()}><p class="empty">{own.loading ? 'Loading' : own.error ? 'The station list did not load.' : 'No checked station matches.'}</p></Show>}>
          <Show when={theatre()} fallback={<For each={groups()}>{([iso, l]) => <section><h3>{iso ? countryName(iso) : 'International'}</h3><Table list={l} /></section>}</For>}><section><h3>Checked by GIOS</h3><Table list={checked()} /></section></Show>
        </Show>
        <Show when={theatre()}>
          <section>
            <h3>From the community directory{others().length ? `, ${others().length}` : ''}</h3>
            <Show when={!list.loading} fallback={<p class="note">Looking for stations in {the(countryName(theatre()))}.</p>}>
              <Show when={others().length} fallback={<p class="note">{list.latest?.note || (q() ? 'None matches.' : 'The directory has none for this country.')}</p>}><Table list={others()} /></Show>
            </Show>
            <p class="note" style={{ 'margin-top': '4px' }}>Listed by listeners at <Out url="https://www.radio-browser.info/">Radio Browser</Out>, not checked by GIOS. Some will not answer.</p>
          </section>
        </Show>
        <p class="note">A broadcaster hears from this computer only while you play its station, and sees what any listener shows: an internet address. GIOS passes the sound through and keeps no recording. The stations and what they play belong to the broadcasters.</p>
      </div></div>
    </>
  )
}

/** The receiver: what is on, how loud, and the sound as bars from low to high. */
function Deck() {
  return (
    <div style={{ display: 'grid', 'grid-template-columns': '38px minmax(0, 1fr) 210px', gap: '12px', padding: '10px 12px', 'align-items': 'center', 'border-bottom': '1px solid var(--line)', background: 'linear-gradient(180deg, var(--bar-a), var(--glass))' }}>
      <button class="play" classList={{ on: isOn(station()) }} style={{ width: '38px', height: '38px' }} disabled={!station()} aria-label={isOn(station()) ? 'Stop' : 'Play'} onClick={() => (isOn(station()) ? stop() : station() && toggle(station()!))}><Icon d={isOn(station()) ? STOP : PLAY} size={19} fill /></button>
      <div style={{ 'min-width': 0 }}>
        <div class="cut" style={{ font: '700 14px var(--text)' }}>{station()?.name ?? 'Choose a station'}</div>
        <div class={`cut ${tuned() === 'failed' ? 'l2' : 'dim'}`} title={nowOn()}>{tuned() === 'failed' ? trouble() : tuned() === 'loading' ? 'Connecting' : tuned() === 'playing' ? nowOn() || 'On air' : station() ? 'Off' : 'It keeps playing while you use the other pages.'}</div>
        <Show when={station()}>{(s) => <div class="dim cut" style={{ 'font-size': '9.5px' }}>{[where(s()), s().lang, s().codec && `${s().codec}${s().rate ? ` ${s().rate} kbit/s` : ''}`].filter(Boolean).join(', ')}</div>}</Show>
      </div>
      <div style={{ display: 'grid', gap: '4px' }}>
        <Meter n={34} width={210} height={30} />
        <label class="row" style={{ gap: '7px' }}><span class="dim" style={{ 'font-size': '9.5px' }}>Volume</span><input class="fill" type="range" min="0" max="1" step="0.02" value={settings.volume} onInput={(e) => setVolume(+e.currentTarget.value)} /></label>
      </div>
    </div>
  )
}

function Table(p: { list: Station[] }) {
  return (
    <table class="rows" style={{ 'margin-top': '2px' }}><tbody><For each={p.list}>{(s) => (
      <tr class="go" aria-selected={station()?.id === s.id} onClick={() => toggle(s)}>
        <td class="fit"><button class="pick" aria-label={isOn(s) ? `Stop ${s.name}` : `Play ${s.name}`} style={{ display: 'block' }}><Icon d={isOn(s) ? STOP : PLAY} size={12} fill /></button></td>
        <td class="cut" style={{ width: '34%' }}>{s.name}</td><td class="cut dim">{s.about || s.host}</td><td class="cut dim" style={{ width: '17%' }}>{s.place ?? s.lang}</td>
        <td class="n fit dim">{s.home ? <span onClick={(e) => e.stopPropagation()}><Out url={s.home}>site</Out></span> : s.rate ? `${s.rate} kbit/s` : ''}</td>
      </tr>
    )}</For></tbody></table>
  )
}
