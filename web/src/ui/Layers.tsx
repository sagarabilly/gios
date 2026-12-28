import { createMemo, For, Match, Show, Switch } from 'solid-js'
import type { Kind, Launch, Level, Straits } from '../lib/types'
import { num, utc, utcDay } from '../lib/fmt'
import { CATEGORIES, CATEGORY } from '../lib/flying'
import { GROUPS } from '../lib/facts'
import { KIND_ORDER } from '../lib/glyph'
import { openNow } from '../lib/market'
import { OVERLAYS } from '../lib/overlays'
import { SOURCES } from '../lib/power'
import { hush, KINDS, ships } from '../lib/sea'
import { sky } from '../lib/sky'
import { WORDS, type Shading } from '../lib/shading'
import { TRADES } from '../lib/nations'
import { FIELDS } from '../globe/globe'
import {
  activeAll, asleep, data, dataAt, hours, inScope, kindInfo, kindOn, layers, live, minLevel, setHours, setKinds, setLayer, setMinLevel, setSetting, settings, toggleKind, WINDOWS, type Layers,
} from '../state'
import { pen } from '../lib/theme'
import { Choice, Glyph, Key, kindName } from './bits'
import raw from '../lib/legends.json'

type Legend = { kind: 'ramp'; units?: string; min: string; max: string; colors: string[]; ticks: [number, string][] } | { kind: 'classes'; steps: [string, string][] }
const LEGENDS = raw as unknown as Record<string, Legend>

function Toggle(p: { k: keyof Layers; name: string; info?: string }) {
  return (
    <button class="check" aria-pressed={layers[p.k] as boolean} title={p.info} onClick={() => setLayer(p.k, !layers[p.k] as never)}>
      <i /><span class="cut">{p.name}</span>
    </button>
  )
}

export function LayerSheet() {
  const at = (name: string) => (dataAt(name) ? `, as of ${utc(dataAt(name))} UTC` : '')
  return (
    <div class="sheet">
      <h3>Weather and light</h3>
      <div class="checks">
        <Toggle k="clouds" name="Clouds" info={`Seen in infrared by weather satellites${at('clouds')}`} />
        <Toggle k="wind" name="Wind" info={`At 10 m, GFS model${at('gfs')}`} />
        <Toggle k="isobars" name="Pressure lines" info={`Every 4 hPa, GFS model${at('gfs')}`} />
        <Toggle k="aurora" name="Aurora" info={`Forecast by NOAA${at('aurora')}`} />
        <Toggle k="night" name="City lights" info="On the night side, tactical map only" />
        <Toggle k="sea" name="Sea stations" info={`Buoys, larger where waves are higher, and tide gauges up close${at('buoys')}`} />
      </div>
      <h3>On the ground</h3>
      <div class="checks">
        <Toggle k="fires" name="Fires" info={`Heat seen from space in the past 24 hours${at('fires')}`} />
        <Toggle k="volcanoes" name="Volcanoes" info="Every volcano that erupted in the past 12,000 years" />
        <Toggle k="plates" name="Tectonic plates" info="Edges of the plates, brighter where one dives under another" />
        <Toggle k="marks" name="Events" info="The marks of everything on the alert list. Off, the globe shows only its other layers" />
        <Toggle k="links" name="Links" info="Relationships found by the engine" />
      </div>
      <h3>In the air and above it</h3>
      <div class="checks">
        <Toggle k="flights" name="Aircraft" info={sky() ? `${num(sky()!.lat.length)} located at ${utc(sky()!.t)} UTC, moved forward since, so positions are estimates. Zoom in for a new report every 10 seconds` : undefined} />
        <Toggle k="airports" name="Airports" info={`Coloured by how well one can see there${at('metar')}`} />
        <Toggle k="sigmets" name="Pilot warnings" info={`SIGMETs in force${at('sigmet')}`} />
        <Toggle k="sats" name="Satellites" info="Space stations, bright and weather satellites, and the next rocket launches" />
      </div>
      <h3>Trade and power</h3>
      <div class="checks">
        <Toggle k="ships" name="Ships" info={ships() ? `${num(ships()!.id.length)} heard at ${utc(ships()!.t)} UTC, and those that report the weather` : 'Ships heard by coast stations, and those that report the weather'} />
        <Toggle k="harbours" name="Ports, straits" info="As large as their traffic, from IMF PortWatch" />
        <Toggle k="exchanges" name="Exchanges" info="Lit while they trade" />
        <Toggle k="grids" name="Power grids" info="What makes the electricity of a grid at this moment" />
        <Toggle k="works" name="Works, mines" info="8,000 large works, factories and mines, larger where they give off more" />
        <Toggle k="heritage" name="World Heritage" info="Places on UNESCO's list" />
      </div>
      <h3>Reference</h3>
      <div class="checks">
        <Toggle k="borders" name="Borders" /><Toggle k="labels" name="Labels" /><Toggle k="graticule" name="Grid" info="Latitude and longitude" />
      </div>
      <h3>Seen by satellites</h3>
      <select class="field wide" aria-label="Seen by satellites" onChange={(e) => setLayer('overlay', e.currentTarget.value)}>
        <option value="" selected={!layers.overlay}>Nothing laid over</option>
        <For each={OVERLAYS}>{(o) => <option value={o.id} selected={layers.overlay === o.id}>{o.name}</option>}</For>
      </select>
      <Show when={OVERLAYS.find((o) => o.id === layers.overlay)}>{(o) => <p class="note">{o().about}</p>}</Show>
      <h3>Countries shaded by</h3>
      <select class="field wide" aria-label="Countries shaded by" onChange={(e) => setLayer('shade', e.currentTarget.value)}>
        <option value="" selected={!layers.shade}>No shading</option>
        <option value="advice" selected={layers.shade === 'advice'}>US travel advice</option>
        <For each={Object.entries(WORDS)}>{([k, w]) => <option value={k} selected={layers.shade === k}>{w.name}</option>}</For>
        <For each={GROUPS}>{([name, l]) => (
          <optgroup label={name}><For each={l}>{(f) => <option value={f.key} selected={layers.shade === f.key}>{f.name}</option>}</For></optgroup>
        )}</For>
      </select>
      <h3>Forecast field</h3>
      <Choice label="Forecast field" value={layers.field} onPick={(v) => setLayer('field', v)} options={[['none', 'None'], ['temp', 'Temp'], ['rain', 'Rain'], ['wind', 'Wind'], ['press', 'Pressure']] as const} />
      <button class="check" style={{ 'margin-top': '8px' }} aria-pressed={settings.follow} onClick={() => setSetting('follow', !settings.follow)} title="Earthquakes bring plates and volcanoes, Flying brings airports, and so on"><i /><span>Change with the open page</span></button>
    </div>
  )
}

export function FilterSheet() {
  const all = KIND_ORDER
  const n = createMemo(() => {
    const m = new Map<Kind, number>()
    for (const e of activeAll()) if (inScope(e)) m.set(e.kind, (m.get(e.kind) ?? 0) + 1)
    return m
  })
  return (
    <div class="sheet">
      <h3>Kinds of event</h3>
      <div class="checks">
        <For each={all}>{(k) => (
          <button class="check" aria-pressed={kindOn(k)} onClick={() => toggleKind(k, all)} title={kindInfo(k)?.about}>
            <Glyph kind={k} size={14} /><span class="cut" style={{ flex: 1 }}>{kindName(k).split(' ')[0]}</span><span class="mono" style={{ 'font-size': '10.5px' }}>{n().get(k) ?? 0}</span>
          </button>
        )}</For>
      </div>
      <div class="keys" style={{ 'margin-top': '6px' }}><Key onPress={() => setKinds(null)}>All</Key><Key onPress={() => setKinds(new Set<Kind>(['quake', 'tsunami', 'volcano', 'storm', 'flood', 'weather', 'fire', 'drought']))}>Natural hazards</Key></div>
      <h3>At least this serious</h3>
      <Choice<Level> label="Minimum level" value={minLevel()} onPick={setMinLevel} options={[[0, 'All'], [1, 'Advisory'], [2, 'Caution'], [3, 'Warning']]} />
      <h3>Keep on the globe for</h3>
      <Choice<number> label="Time window" value={hours()} onPick={setHours} options={WINDOWS.map((h) => [h, h < 72 ? `${h} h` : `${h / 24} d`] as const)} />
    </div>
  )
}

/** Round labels, and only as many as fit beside each other. */
function ticks(all: [number, string][]): [number, string][] {
  const out: [number, string][] = []
  for (const [x, s] of all) if (x - (out.at(-1)?.[0] ?? -1) > 0.17 && x < 0.95) out.push([x, (/\.\d\d/.test(s) ? String(Number(Number(s).toPrecision(2))) : s).replace('-', '−')])
  return out
}
/** A shade as it comes out on the map, over the land's own dark tone. */
const mixed = (ink: string) => `color-mix(in srgb, ${ink} 62%, var(--land))`
/** "2026-12-24" or "20261225T0030" as the day or time a picture was taken. */
const taken = (d: string) => (d === 'default' ? '' : utcDay(Date.parse(d.length === 10 ? d : `${d.slice(0, 4)}-${d.slice(4, 6)}-${d.slice(6, 8)}T${d.slice(9, 11)}:${d.slice(11)}Z`) / 1000, true) + (d.length > 10 ? `, ${d.slice(9, 11)}:${d.slice(11)}` : ''))

/** What the colours and signs on the globe mean, for everything that is switched on. */
export function Legends(p: { date: string; state: 'here' | 'coming' | 'missing'; shade: Shading | null; alt: number }) {
  const over = () => OVERLAYS.find((o) => o.id === layers.overlay)
  const key = () => LEGENDS[layers.overlay]
  const field = () => (layers.field === 'none' || !live() ? null : FIELDS[layers.field])
  const launches = data<Launch[]>('launches')
  return (
    <div class="legends readout">
      <Show when={layers.volcanoes || layers.plates}>
        <div class="signs">
          <Show when={layers.volcanoes}><span><svg width="9" height="9" viewBox="0 0 9 9"><path d="M4.5 1 8.3 8H.7Z" fill="none" stroke="var(--rock)" stroke-width="1.3" /></svg>volcano, bright if erupted since 1800</span></Show>
          <Show when={layers.plates}><span><i class="line" style={{ background: 'var(--trench)' }} />plate dives under</span><span><i class="line" style={{ background: 'var(--ridge)', opacity: 0.6 }} />other plate edge</span></Show>
        </div>
      </Show>
      <Show when={layers.sea && live()}>
        <div class="signs"><span>Waves <For each={[1, 4, 8]}>{(m) => <span><i style={{ width: `${3 + m * 1.4}px`, height: `${3 + m * 1.4}px`, background: 'var(--water)' }} />{m} m</span>}</For></span><Show when={p.alt < 1.2}><span><svg width="8" height="8" viewBox="0 0 8 8"><path d="M4 .8 7.2 4 4 7.2.8 4Z" fill="none" stroke="var(--title)" stroke-width="1.2" /></svg>tide gauge</span></Show><Show when={asleep('buoys')}><span class="l2">no buoy reports lately</span></Show></div>
      </Show>
      <Show when={layers.airports && live()}>
        <div class="signs"><For each={CATEGORIES}>{(c) => <span title={CATEGORY[c].about}><i style={{ background: CATEGORY[c].ink }} />{c === 'LIFR' ? 'Very low' : CATEGORY[c].name}</span>}</For><Show when={asleep('metar')}><span class="l2">no reports lately</span></Show></div>
      </Show>
      <Show when={(layers.ships || layers.sea) && live()}>
        <div class="signs"><span><svg width="8" height="8" viewBox="0 0 8 8"><path d="M4 .8 7.2 4 4 7.2.8 4Z" fill="none" stroke="var(--water)" stroke-width="1.2" /></svg>ship that measures the weather</span></div>
      </Show>
      <Show when={layers.ships && live()}>
        <div class="signs"><For each={KINDS.slice(0, 4)}>{(k, i) => <span><i style={{ background: k.ink }} />{i() < 3 ? k.name : 'Other ships'}</span>}</For><Show when={hush()}><span class="l2">heard {hush()} ago</span></Show></div>
      </Show>
      <Show when={layers.harbours}>
        <div class="signs"><span>Ports this week <i style={{ background: pen.around[1] }} />quieter</span><span><i style={{ background: 'var(--hull)' }} />as usual</span><span><i style={{ background: pen.around[4] }} />busier</span><Show when={data<Straits>('straits')()}>{(s) => <span>counted until {utcDay(s().t1)}</span>}</Show></div>
      </Show>
      <Show when={layers.exchanges && live()}>
        <div class="signs"><span><i style={{ background: 'var(--green)' }} />trading, {openNow().length}</span><span><i style={{ background: 'var(--dim)', width: '5px', height: '5px' }} />closed</span></div>
      </Show>
      <Show when={layers.grids && live()}>
        <div class="signs" style={{ 'max-width': '400px' }}><For each={SOURCES}>{(s) => <span><i style={{ background: s.ink }} />{s.name.replace('Plants and heat of the Earth', 'Plants, Earth').replace('Oil and unnamed fuels', 'Oil, other fuels')}</span>}</For></div>
      </Show>
      <Show when={layers.works}>
        <div class="signs" style={{ 'max-width': '400px' }}><For each={TRADES}>{(t, i) => <span><i style={{ background: pen.kinds[i()] }} />{t.name}</span>}</For></div>
      </Show>
      <Show when={layers.heritage}>
        <div class="signs"><span><svg width="8" height="8" viewBox="0 0 8 8"><path d="M4 .8 7.2 4 4 7.2.8 4Z" fill="none" stroke="var(--ink)" stroke-width="1.2" /></svg>World Heritage</span><span><svg width="8" height="8" viewBox="0 0 8 8"><path d="M4 .8 7.2 4 4 7.2.8 4Z" fill="none" stroke="var(--amber)" stroke-width="1.2" /></svg>in danger</span></div>
      </Show>
      <Show when={layers.sigmets && live()}>
        <div class="signs"><span><i class="line" style={{ background: 'var(--amber)' }} />ash or cyclone</span><span><i class="line" style={{ background: 'var(--ink)', opacity: 0.5 }} />storms, ice, turbulence</span></div>
      </Show>
      <Show when={layers.sats && live() && launches()?.length}><div class="signs"><span class="calc">↑</span><span>next rocket launches</span></div></Show>
      <Show when={p.shade}>{(s) => (
        <div title={s().about}>
          <div>{s().name}, <b>{s().by}{s().from && s().from! > 0 ? s().from === s().to ? ` ${s().to}` : ` ${s().from}–${s().to}` : ''}</b></div>
          <Show when={s().names} fallback={
            <div class="classes"><For each={s().steps}>{(x) => <span><i style={{ background: mixed(x.ink) }} />{x.name}</span>}</For></div>
          }><div class="signs"><For each={s().steps}>{(x) => <span><i style={{ background: mixed(x.ink) }} />{x.name}</span>}</For></div></Show>
        </div>
      )}</Show>
      <Show when={over()}>{(o) => (
        <div title={o().about}>
          <div>{o().name}{(key() as { units?: string } | undefined)?.units ? `, ${(key() as { units: string }).units}` : ''} <b>{taken(p.date)}</b>{p.state === 'coming' ? ', loading' : ''}</div>
          <Show when={p.state !== 'missing'} fallback={<div class="l2">These pictures did not arrive.</div>}>
            <Switch>
              <Match when={key()?.kind === 'ramp' && (key() as Extract<Legend, { kind: 'ramp' }>)}>{(k) => (
                <>
                  <div class="ramp" style={{ background: `linear-gradient(90deg, ${k().colors.join(', ')})` }} />
                  <div class="ticks"><For each={ticks(k().ticks)}>{([x, name]) => <b style={{ left: `${x * 100}%` }}>{name}</b>}</For></div>
                </>
              )}</Match>
              <Match when={key()?.kind === 'classes' && (key() as Extract<Legend, { kind: 'classes' }>)}>{(k) => <div class="signs"><For each={k().steps.filter(([, n]) => n !== 'No Water')}>{([ink, name]) => <span><i style={{ background: ink }} />{({ 'Surface Water': 'Usual water', 'Recurring Flood': 'Floods often', Flood: 'Flood', 'Insufficient Data': 'Not seen' } as Record<string, string>)[name] ?? name}</span>}</For></div>}</Match>
            </Switch>
          </Show>
        </div>
      )}</Show>
      <Show when={field()}>{(f) => (
        <div>
          <div>{f().name}, {f().unit}, <b>GFS model</b></div>
          <div class="ramp" style={{ background: `linear-gradient(90deg, ${f().stops.map((s) => s[1]).join(', ')})` }} />
          <div style={{ display: 'flex', 'justify-content': 'space-between' }}><For each={f().stops.filter((_, i, l) => l.length < 6 || i % 2 === 0)}>{(s) => <b>{String(s[0]).replace('-', '−')}</b>}</For></div>
        </div>
      )}</Show>
    </div>
  )
}
