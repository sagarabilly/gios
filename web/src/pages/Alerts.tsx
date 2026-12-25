import { createMemo, createResource, createSignal, For, Match, Show, Switch } from 'solid-js'
import type { Ev, FullEvent, Grade, Relation } from '../lib/types'
import { compass, coords, describeAge, figure, km, LEVELS, measure, num, plural, signed, span, stamp } from '../lib/fmt'
import {
  none, hushed, silent, live, acknowledge, activeAll, alerts, chooseEvent, chooseRelation, chooseTheatre, city, countryName, event, get, inScope, isAcked, kinds, notices, now, relation, selected, setKinds, theatreInfo, time,
} from '../state'
import { isOver } from '../lib/spell'
import { Badge, Choice, Glyph, Key, kindName, Out } from '../ui/bits'
import { lookAt } from '../ui/Scope'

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
    return `No cautions or warnings ${place() ? `for ${place()} ` : ''}${live() ? 'right now' : 'at that moment'}.${off > 2 ? ` But ${off} feeds are silent, so there may be some that GIOS cannot see.` : ''}`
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
  const place = () => city()?.name ?? theatreInfo()?.name
  return (
    <>
      <div class="head">
        <Choice<Tab> label="List" value={tab()} onPick={setTab} options={[['alerts', `Alerts ${urgent().length}`], ['new', 'Latest'], ['news', `Headlines ${news().length}`]]} />
        <span class="fill" />
        <Show when={tab() === 'alerts' && fresh().length}><Key onPress={() => acknowledge(urgent())}>Acknowledge {fresh().length}</Key></Show>
      </div>
      <Show when={place() || kinds()}>
        <div class="head" style={{ background: '#0b1f27' }}>
          <span class="cut fill">Showing {kinds() ? [...kinds()!].slice(0, 3).map((k) => kindName(k).toLowerCase()).join(', ') + (kinds()!.size > 3 ? ` and ${kinds()!.size - 3} more` : '') : 'everything'} {place() ? `in ${place()}` : 'worldwide'}</span>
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
            <For each={latest()} fallback={<p class="empty">{hushed() ? calm() : `Nothing has begun ${place() ? `in ${place()} ` : ''}in the past two days.`}</p>}>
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

// ---------------------------------------------------------------- evidence

interface Answer { event: FullEvent; reports: FullEvent[] | null; relations: Relation[]; city?: { id: number; name: string; km: number; dir: string; pop: number } }

export const SOURCE: Record<string, string> = {
  usgs: 'USGS', emsc: 'EMSC', bmkg: 'BMKG Indonesia', jma: 'JMA Japan', tsu: 'NOAA tsunami centres', ntwc: 'NOAA tsunami centres', ptwc: 'NOAA tsunami centres', tsunami: 'NOAA tsunami centres', gdacs: 'GDACS (UN and EU)', eonet: 'NASA EONET', gvp: 'Smithsonian volcano programme', hans: 'USGS volcano notices',
  nhc: 'NOAA hurricane centre', firms: 'NASA FIRMS', nws: 'US National Weather Service', wmo: 'WMO warning hub', bmkgw: 'BMKG Indonesia', 'openmeteo-air': 'Copernicus CAMS model', openmeteo: 'Open-Meteo', swpc: 'NOAA space weather centre', gfz: 'GFZ Potsdam', donki: 'NASA DONKI',
  ioda: 'IODA, Georgia Tech', gdelt: 'GDELT, coded by software', who: 'World Health Organization', cad: 'NASA JPL', fireball: 'NASA JPL', news: 'Newsroom feed',
}

export const GRADES: Record<Grade, { name: string; about: string }> = {
  stated: { name: 'Stated by an authority', about: 'The agency responsible links these two itself.' },
  consistent: { name: 'Fits a known process', about: 'The order, place and timing match a documented process, and the match is rare here by chance.' },
  sequence: { name: 'In sequence only', about: 'One came after the other in the right place, but this is not unusual enough to mean anything on its own.' },
  coverage: { name: 'Same story in the news', about: 'A headline appears to be about this event.' },
  chance: { name: 'Consistent with chance', about: 'Tested and set aside.' },
}

export function Evidence() {
  const [full, setFull] = createSignal(false)
  const [a] = createResource(() => selected(), (id) => get<Answer>(`/api/event?id=${encodeURIComponent(id)}`).catch(() => null))
  const light = () => event(selected())
  return (
    <Show when={selected()}>
      <section class="evidence" classList={{ full: full() }} aria-label="Selected event">
        <div class="head">
          <h2>Evidence</h2><span class="fill" />
          <Show when={light()?.geo}><Key onPress={() => lookAt(light()!.lat, light()!.lon, 0.35)}>Zoom to</Key></Show>
          <Key onPress={() => setFull(!full())}>{full() ? 'Smaller' : 'Larger'}</Key>
          <Key onPress={() => chooseEvent(null)}>Close</Key>
        </div>
        <div class="scroll pad">
          <Show when={a.latest && a.latest.event.id === selected() && a.latest} fallback={<p class="dim">{a.loading ? 'Loading' : 'This event is no longer in the record.'}</p>}>
            {(x) => <Detail a={x()} />}
          </Show>
        </div>
      </section>
    </Show>
  )
}

function Detail(p: { a: Answer }) {
  const e = () => p.a.event
  const when = () => {
    const x = e()
    if (x.t1 - x.t0 < 120) return stamp(x.t0, true)
    return `${stamp(x.t0, true)} to ${x.open ? 'now' : stamp(x.t1)}, ${span((x.open ? now() : x.t1) - x.t0)}`
  }
  const over = () => isOver(e() as Ev, time())
  const agencies = () => (e().props?.agencies ?? []) as { src: string; mag: number; unit: string; depth: number; km: number; dt: number }[]
  const links = createMemo(() => [...p.a.relations].sort((x, y) => ORDER.indexOf(x.grade) - ORDER.indexOf(y.grade)))
  return (
    <>
      <div style={{ display: 'flex', gap: '9px' }}>
        <span class={`l${over() ? 0 : e().level}`} style={{ 'margin-top': '1px' }}><Glyph kind={e().kind} size={20} /></span>
        <div style={{ 'min-width': 0 }}>
          <h3 class="title">{e().title}</h3>
          <div style={{ display: 'flex', gap: '8px', 'align-items': 'center', 'margin-top': '5px', 'flex-wrap': 'wrap' }}><Show when={over()} fallback={<Badge level={e().level} />}><span class="badge l0">Over</span></Show><span class="dim">{over() ? `${e().why ? `${e().why}. ` : ''}Rated ${LEVELS[e().level].toLowerCase()} at its strongest` : e().why}</span></div>
        </div>
      </div>
      <dl class="pairs" style={{ 'margin-top': '10px' }}>
        <dt>When</dt><dd class="mono">{when()}</dd>
        <Show when={measure(e() as Ev)}><dt>{figure(e() as Ev)[0]}</dt><dd class={`mono ${figure(e() as Ev)[1] ? 'calc' : ''}`}>{measure(e() as Ev)}{e().kind === 'quake' ? `, ${num(e().depth)} km deep` : e().now && e().mag! > e().now! * 1.05 ? `, ${measure({ ...e(), now: undefined } as Ev)}` : ''}</dd></Show>
        <Show when={e().geo}>
          <dt>Where</dt>
          <dd>{e().place && !e().title.includes(e().place!) ? `${e().place}. ` : ''}<span class="mono">{coords(e().lat, e().lon, 2)}</span>{e().iso3 && !e().title.includes(countryName(e().iso3)) ? `, ${countryName(e().iso3)}` : ''}</dd>
          <Show when={(p.a.city?.km ?? 1e9) < 600 && p.a.city}>{(c) => <><dt>Nearest city</dt><dd>{c().km < 5 ? 'At' : `${km(c().km)} ${compassWord(c().dir)} of`} {c().name}, {num(c().pop / 1e6, 1)}M people</dd></>}</Show>
        </Show>
        <Show when={e().props?.alert}><dt>GDACS alert</dt><dd>{e().props!.alert}</dd></Show>
        <Show when={e().props?.pager}><dt>USGS impact</dt><dd>PAGER {e().props!.pager}</dd></Show>
        <Show when={e().props?.felt}><dt>Felt by</dt><dd>{plural(Number(e().props!.felt), 'report')} to USGS</dd></Show>
        <Show when={e().props?.status}><dt>Status</dt><dd>{e().props!.status === 'automatic' ? 'Automatic, not yet reviewed by a person' : 'Reviewed by a seismologist'}</dd></Show>
        <Show when={e().props?.coded}><dt>Caution</dt><dd>Placed and labelled by software from news text. It can be wrong.</dd></Show>
        <dt>Source</dt><dd><Out url={e().url}>{SOURCE[e().src] ?? e().src}</Out></dd>
      </dl>
      <Show when={e().note}><p class="note" style={{ 'margin-top': '9px' }}>{e().note!.slice(0, 700)}</p></Show>

      <Show when={agencies().length > 1}>
        <div class="sub" style={{ 'padding-inline': 0 }}><h3>{plural(agencies().length, 'agency', 'agencies')} measured this</h3></div>
        <table class="rows">
          <thead><tr><th>Agency</th><th class="n fit">Magnitude</th><th class="n fit">Depth</th><th class="n fit">Apart</th><th class="n fit">Time</th></tr></thead>
          <tbody><For each={agencies()}>{(g, i) => (
            <tr><td class="cut">{SOURCE[g.src] ?? g.src}</td><td class="n fit">{g.mag.toFixed(1)} {g.unit?.replace('magnitude', '')}</td><td class="n fit">{num(g.depth)} km</td><td class="n fit">{i() ? km(g.km) : '–'}</td><td class="n fit">{i() ? `${signed(g.dt)} s` : '–'}</td></tr>
          )}</For></tbody>
        </table>
      </Show>
      <Show when={agencies().length <= 1 && (p.a.reports?.length ?? 0) > 1}>
        <div class="sub" style={{ 'padding-inline': 0 }}><h3>Merged from {plural(p.a.reports!.length, 'report')}</h3></div>
        <ul><For each={p.a.reports!.slice(0, 12)}>{(r) => <li class="cut"><Out url={r.url}>{SOURCE[r.src] ?? r.src}</Out> <span class="dim">{r.title}</span></li>}</For></ul>
      </Show>

      <div class="sub" style={{ 'padding-inline': 0, 'margin-top': '4px' }}><h3>{links().length ? 'Relationships examined' : 'No relationship found'}</h3></div>
      <Show when={!links().length}><p class="note">The engine compared this event with everything near it in time and space and found nothing to report.</p></Show>
      <For each={links()}>{(r) => <Link r={r} self={e().id} />}</For>
    </>
  )
}
const ORDER: Grade[] = ['stated', 'consistent', 'coverage', 'sequence', 'chance']
const WORDS: Record<string, string> = { N: 'north', NE: 'northeast', E: 'east', SE: 'southeast', S: 'south', SW: 'southwest', W: 'west', NW: 'northwest' }
const compassWord = (d: string) => WORDS[d] ?? d ?? compass(0)

/** One finding, with the case for it and the case against it given equal room. */
export function Link(p: { r: Relation; self?: string; open?: boolean }) {
  const other = () => event(p.self === p.r.a ? p.r.b : p.r.a)
  const a = () => event(p.r.a), b = () => event(p.r.b)
  const strong = () => p.r.grade === 'stated' || p.r.grade === 'consistent'
  const [open, setOpen] = createSignal(p.open ?? strong())
  return (
    <div class="rel" classList={{ strong: strong() }}>
      <div style={{ display: 'flex', gap: '8px', 'align-items': 'center' }}>
        <span class={`badge ${p.r.grade === 'stated' ? 'l1' : strong() ? 'calc' : 'dim'}`}>{GRADES[p.r.grade].name}</span>
        <span class="dim cut" style={{ flex: 1 }}><Show when={p.self ? other() : a()}>{(e) => stamp(e().t0)}</Show></span>
        <button class="swap" onClick={() => setOpen(!open())}>{open() ? 'Less' : 'Why'}</button>
        <Show when={a()?.geo && b()?.geo}><Key on={relation() === p.r.id} onPress={() => chooseRelation(relation() === p.r.id ? null : p.r.id)}>On globe</Key></Show>
      </div>
      <Show when={p.self} fallback={
        <div style={{ 'margin-top': '6px' }}>
          <Name e={a()} /><div class="dim" style={{ padding: '1px 0 1px 22px' }}>then, {span(p.r.lag)} later{p.r.km >= 0 ? ` and ${km(p.r.km)} away` : ''}</div><Name e={b()} />
        </div>
      }>
        <div style={{ 'margin-top': '6px' }}><Name e={other()} /></div>
      </Show>
      <Show when={open()}>
        <p style={{ 'margin-top': '6px' }}>{p.r.statement}</p>
        <For each={p.r.for}>{(s) => <p class="for">{s}</p>}</For>
        <For each={p.r.against}>{(s) => <p class="against">{s}</p>}</For>
        <Show when={p.r.drivers?.length}><p class="against">Something else could stand behind both: {p.r.drivers!.map((d) => event(d)?.title ?? 'an earlier event').join('; ')}.</p></Show>
      </Show>
    </div>
  )
}
export function Name(p: { e?: Ev }) {
  return (
    <Show when={p.e} fallback={<span class="dim">An event no longer in the record</span>}>
      {(e) => <button style={{ display: 'flex', gap: '7px', 'align-items': 'center', 'max-width': '100%', color: 'var(--cyan)' }} onClick={() => chooseEvent(e().id)}><span class={`l${e().level}`}><Glyph kind={e().kind} size={15} /></span><span class="cut">{e().title}</span></button>}
    </Show>
  )
}
