import { openKeys } from './Settings'
import { createEffect, createMemo, createSignal, For, Match, on, Show, Switch } from 'solid-js'
import type { Crossing, Disruption, PortCall, Straits, Trade, Waterway, WxShips } from '../lib/types'
import { harbour, seaView, setHarbour, setSeaView, setShip, setStrait, ship, strait, type SeaView } from '../lib/chosen'
import { ago, compass, coords, num, plural, short, span, stamp, the, utcDay } from '../lib/fmt'
import { change, heat } from '../lib/market'
import { CARRIES, classOf, empty, goalOf, hush, KINDS, kindOf, lately, lies, NAV, ports, ships } from '../lib/sea'
import { distance } from '../lib/sphere'
import { pen } from '../lib/theme'
import { asleep, city, countryName, data, feeds, now, place, theatre } from '../state'
import { Spark, TimeChart, type Pt } from '../ui/chart'
import { Choice, Key, lines, Live, Out, sorted, Th, type Order } from '../ui/bits'
import { lookAt } from '../ui/Scope'

const VIEWS: readonly (readonly [SeaView, string])[] = [['ships', 'Ships'], ['ports', 'Ports'], ['straits', 'Straits'], ['land', 'Rivers and borders']]
const DAY = 86400
const pct = (now: number, then: number) => (then > 0 ? (now / then - 1) * 100 : null)

/** Ships live where countries share them, and the trade at sea of the whole world. */
export function Shipping() {
  return (
    <>
      <div class="head"><h2>Shipping</h2><span class="dim cut">{place() || 'Worldwide'}</span><span class="fill" /><Choice<SeaView> label="Show" value={seaView()} onPick={setSeaView} options={VIEWS} /></div>
      <div class="scroll"><div class="page">
        <Switch>
          <Match when={seaView() === 'ships'}><Fleet /></Match>
          <Match when={seaView() === 'ports'}><Harbours /></Match>
          <Match when={seaView() === 'straits'}><Narrows /></Match>
          <Match when={seaView() === 'land'}><Ashore /></Match>
        </Switch>
      </div></div>
    </>
  )
}

// ------------------------------------------------------------------- ships

type Col = 'name' | 'kind' | 'flag' | 'dest' | 'spd' | 'len'
function Fleet() {
  const wx = data<WxShips>('wxships')
  const [q, setQ] = createSignal('')
  const [only, setOnly] = createSignal<number | null>(null)
  const [most, setMost] = createSignal(lines())
  const [order, setOrder] = createSignal<Order<Col>>(['len', -1])
  const world = () => feeds.find((f) => f.id === 'ships-world')
  createEffect(on([theatre, city, only], () => setMost(40), { defer: true }))
  const here = createMemo(() => {
    const s = ships(), c = city(), iso = theatre()
    if (!s) return []
    const all = s.id.map((_, i) => i)
    const l = c ? all.filter((i) => distance(c.lat, c.lon, s.lat[i], s.lon[i]) < 300) : iso ? all.filter((i) => s.flag[i] === iso) : all
    return l
  })
  const count = createMemo(() => { const n = KINDS.map(() => 0); for (const i of here()) n[classOf(ships()!.kind[i])]++; return n })
  const moving = createMemo(() => here().filter((i) => !lies(ships()!, i)).length)
  const flags = createMemo(() => { const m = new Map<string, number>(); for (const i of here()) { const f = ships()!.flag[i]; if (f) m.set(f, (m.get(f) ?? 0) + 1) } return [...m].sort((a, b) => b[1] - a[1]).slice(0, 12) })
  const rows = createMemo(() => {
    const s = ships(), w = q().toLowerCase().split(/\s+/).filter(Boolean)
    if (!s) return []
    let l = w.length ? s.id.map((_, i) => i).filter((i) => { const t = `${s.name[i]} ${s.call[i]} ${s.id[i]} ${s.imo[i] || ''} ${countryName(s.flag[i])} ${s.dest[i]} ${goalOf(s, i)?.name ?? ''} ${kindOf(s.kind[i])}`.toLowerCase(); return w.every((x) => t.includes(x)) }) : here()
    if (only() !== null) l = l.filter((i) => classOf(s.kind[i]) === only())
    const [k, way] = order()
    return sorted(l, (i) => (k === 'name' ? s.name[i] || null : k === 'kind' ? kindOf(s.kind[i]) : k === 'flag' ? countryName(s.flag[i]) || null : k === 'dest' ? (goalOf(s, i)?.name ?? s.dest[i]) || null : k === 'spd' ? s.spd[i] : s.len[i] || null), way)
  })
  const head = (k: Col, text: string, first: 1 | -1, n = false) => <Th k={k} by={order()} onSort={setOrder} first={first} class={n ? 'n fit' : ''}>{text}</Th>
  return (
    <>
      <Show when={ship() !== null && ships() && ships()!.id.indexOf(ship()!) >= 0}><Hull i={ships()!.id.indexOf(ship()!)} /></Show>
      <div class="quad">
        <div><span>Ships heard{theatre() && !city() ? ', by flag' : ''}</span><b><Live v={ships() ? num(here().length) : '–'} /></b></div>
        <div><span>Under way</span><b>{ships() ? num(moving()) : '–'}</b></div>
        <div><span>Reporting the weather</span><b>{num(wx()?.lat.length)}</b></div>
        <div><span>Whole world</span><b class={world()?.state === 'ok' ? 'good' : ''}>{world()?.state === 'off' ? 'off' : world()?.state === 'ok' ? 'live' : world()?.state ?? '–'}<small>{world()?.state === 'off' ? 'needs a free key' : ''}</small></b></div>
      </div>
      <div class="bars" style={{ height: '9px' }}><For each={KINDS}>{(k, i) => <Show when={count()[i()]}><i title={`${k.name}: ${count()[i()]}`} style={{ flex: count()[i()], background: k.ink, opacity: i() < 3 ? 1 : 0.55 - (i() - 3) * 0.14 }} /></Show>}</For></div>
      <div class="keys"><For each={KINDS}>{(k, i) => <Key on={only() === i()} title={k.about} onPress={() => setOnly(only() === i() ? null : i())}><i class="spot" style={{ background: k.ink, opacity: i() < 3 ? 1 : 0.55 - (i() - 3) * 0.14 }} />{k.name} {ships() ? num(count()[i()]) : '–'}</Key>}</For></div>
      <section>
        <div class="row"><h3>Ships{q() ? '' : place() ? ` ${city() ? 'near' : 'under the flag of'} ${place()}` : ' on the air'}</h3><Show when={hush()}><span class="l2">heard {hush()} ago</span></Show><span class="dim">{q() ? plural(rows().length, 'match', 'matches') : ''}</span><span class="fill" /><input class="field" style={{ width: '210px' }} type="text" placeholder="Name, number, flag or goal: Maersk" aria-label="Find a ship" spellcheck={false} value={q()} onInput={(e) => { setQ(e.currentTarget.value); setMost(40) }} /></div>
        <table class="rows" style={{ 'margin-top': '4px' }}>
          <thead><tr>{head('name', 'Name', 1)}{head('kind', 'Kind', 1)}{head('flag', 'Flag', 1)}{head('dest', 'Goal', 1)}{head('spd', 'Knots', -1, true)}{head('len', 'Length', -1, true)}</tr></thead>
          <tbody><For each={rows().slice(0, most())} fallback={<tr><td colspan="6" class="dim all">{ships() ? (q() ? 'No ship on the air matches.' : 'No ship is heard here. Live ships reach GIOS only from the coasts of Finland, the Baltic and Norway, unless you add a free key.') : asleep('ships-fi', 'ships-no') ? 'No ships have been reported lately.' : 'Waiting for the first ships. This takes up to two minutes.'}</td></tr>}>{(i) => {
            const s = ships()!, g = () => goalOf(s, i)
            return (
              <tr class="go" aria-selected={ship() === s.id[i]} onClick={() => { setShip(ship() === s.id[i] ? null : s.id[i]); if (ship()) lookAt(s.lat[i], s.lon[i], 0.12) }}>
                <td class="cut"><button class="pick">{s.name[i] || s.id[i]}</button></td><td class="cut"><i class="spot" style={{ background: KINDS[classOf(s.kind[i])].ink }} />{kindOf(s.kind[i])}</td><td class="cut dim">{countryName(s.flag[i])}</td>
                <td class="cut" title={s.dest[i] ? `Typed by the crew: ${s.dest[i]}` : 'The crew gives no goal'}>{g()?.name ?? s.dest[i]}</td><td class="n fit">{lies(s, i) ? <span class="dim">{NAV[s.nav[i]] === 'At anchor' ? 'anchor' : 'lies'}</span> : num(s.spd[i], 1)}</td><td class="n fit">{s.len[i] ? `${num(s.len[i])} m` : <span class="dim">–</span>}</td>
              </tr>
            )
          }}</For></tbody>
        </table>
        <Show when={rows().length > most()}><div style={{ 'margin-top': '5px' }}><Key onPress={() => setMost(most() + 100)}>Show more of {num(rows().length)}</Key></div></Show>
      </section>
      <Show when={flags().length > 3 && !theatre()}>
        <section><h3>Flags</h3><div class="flags"><For each={flags()}>{([f, n]) => <div class="kv"><span>{countryName(f)}</span><span>{n}</span></div>}</For></div></section>
      </Show>
      <Show when={world()?.state === 'off'}>
        <section class="rel"><b>See ships on every coast</b><p class="note" style={{ margin: '3px 0 6px' }}>Two countries give away what their coast stations hear: Finland for the Baltic, and Norway. For the rest of the world, the volunteers of aisstream.io share theirs with everyone who signs up. The key is free, without a card, and stays on this computer.</p><Key onPress={openKeys}>Add the key in Settings</Key></section>
      </Show>
      <p class="note">From <Out url="https://www.digitraffic.fi/en/marine-traffic/">Fintraffic</Out> (CC BY 4.0) and the <Out url="https://kystdatahuset.kystverket.no/">Norwegian Coastal Administration</Out> (NLOD), renewed every one to two minutes. Sailing boats and pleasure craft are left out, because they are private. The nameless ships are merchant and research ships that measure the weather for <Out url="https://www.ndbc.noaa.gov/ship_obs.php">NOAA</Out> on every ocean, once an hour. Never use this for navigation.</p>
    </>
  )
}

/** One ship, as she describes herself. */
function Hull(p: { i: number }) {
  const s = () => ships()!
  const i = () => p.i
  const g = () => goalOf(s(), i())
  const rows = (): [string, string][] => [
    ['State', lies(s(), i()) ? (NAV[s().nav[i()]] ?? 'Lies still') : `${NAV[s().nav[i()]] ?? 'Under way'}, ${num(s().spd[i()], 1)} kt to the ${compass(s().trk[i()])}`],
    ['Goal', g() ? `${g()!.name}${g()!.km !== null ? `, ${num(g()!.km!)} km away in a straight line` : ''}` : s().dest[i()] || 'not given'],
    ['Typed by the crew', g() ? s().dest[i()] : ''],
    ['Expects to arrive', s().eta[i()] ? `${s().eta[i()].replace(/^(\d\d)-(\d\d) /, (_, m, d) => `${+d} ${['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][+m - 1]}, `)} UTC` : 'not given'],
    ['Size', s().len[i()] ? `${num(s().len[i()])} by ${num(s().wid[i()])} m${s().dr[i()] ? `, ${num(s().dr[i()], 1)} m deep in the water` : ''}` : 'not given'],
    ['Numbers', [s().imo[i()] && `IMO ${s().imo[i()]}`, `radio ${s().id[i()]}`, s().call[i()] && `call sign ${s().call[i()]}`].filter(Boolean).join(', ')],
    ['Heard', `${ago(s().t - s().age[i()], now())}${now() - s().t + s().age[i()] < 45 ? '' : ' ago'} by ${s().src[s().from[i()]]}, at ${coords(s().lat[i()], s().lon[i()], 2)}`],
  ]
  return (
    <section class="rel strong">
      <div class="row" style={{ 'align-items': 'baseline' }}><i class="spot" style={{ background: KINDS[classOf(s().kind[i()])].ink }} /><b style={{ 'font-size': '14px' }}>{s().name[i()] || s().id[i()]}</b><span class="cut fill">{kindOf(s().kind[i()])}{s().flag[i()] ? `, flag of ${the(countryName(s().flag[i()]))}` : ''}</span><Key onPress={() => lookAt(s().lat[i()], s().lon[i()], 0.05)}>Look closer</Key><Key class="icon" label="Close" onPress={() => setShip(null)}>×</Key></div>
      <dl class="pairs" style={{ 'margin-top': '4px' }}><For each={rows().filter((r) => r[1])}>{([n, v]) => <><dt>{n}</dt><dd>{v}</dd></>}</For></dl>
    </section>
  )
}

// ------------------------------------------------------------------- ports

type PCol = 'name' | 'iso' | 'week' | 'change' | 'tin' | 'tout' | 'year'
function Harbours() {
  const trade = data<Trade>('trade')
  const calls = data<PortCall[]>('portcalls')
  const [q, setQ] = createSignal('')
  const [most, setMost] = createSignal(lines())
  const [order, setOrder] = createSignal<Order<PCol>>(['week', -1])
  const chosen = () => { const i = harbour() ? (ports()?.id.indexOf(harbour()!) ?? -1) : -1; return i < 0 ? null : i }
  const rows = createMemo(() => {
    const p = ports(), w = q().toLowerCase().split(/\s+/).filter(Boolean), iso = theatre()
    if (!p) return []
    const all = p.id.map((_, i) => i)
    let l = w.length ? all.filter((i) => { const t = `${p.name[i]} ${countryName(p.iso3[i])} ${p.code[i]}`.toLowerCase(); return w.every((x) => t.includes(x)) }) : iso ? all.filter((i) => p.iso3[i] === iso) : all
    const [k, way] = order()
    // A port with a handful of ships jumps from week to week, which would lead every ranking of changes.
    if (k === 'change' && !w.length && !iso) l = l.filter((i) => p.usual[i] >= 20)
    return sorted(l, (i) => (k === 'name' ? p.name[i] : k === 'iso' ? countryName(p.iso3[i]) : k === 'week' ? p.week[i] : k === 'change' ? pct(p.week[i], p.usual[i]) : k === 'tin' ? p.tin[i] : k === 'tout' ? p.tout[i] : p.year[i]), way)
  })
  const head = (k: PCol, text: string, first: 1 | -1, n = false, title?: string) => <Th k={k} by={order()} onSort={setOrder} first={first} class={n ? 'n fit' : ''} title={title}>{text}</Th>
  const mine = createMemo(() => { const iso = theatre(); return (calls() ?? []).filter((c) => !iso || c.iso3 === iso) })
  return (
    <Show when={ports()} fallback={<p class="empty">{asleep('ports') ? 'The figures of the ports have not arrived lately.' : 'The figures of the ports have not arrived yet.'}</p>}>{(p) => (
      <>
        <Show when={theatre() && trade()?.of[theatre()!]}><AtSea iso={theatre()!} t={trade()!} /></Show>
        <Show when={chosen() !== null}>{(_) => <Quay i={chosen()!} />}</Show>
        <section>
          <div class="row"><h3>Ports{theatre() && !q() ? ` of ${the(countryName(theatre()))}` : ' of the world'}</h3><span class="fill" /><input class="field" style={{ width: '180px' }} type="text" placeholder="Find: Tanjung Priok, Brazil" aria-label="Find a port" spellcheck={false} value={q()} onInput={(e) => { setQ(e.currentTarget.value); setMost(40) }} /></div>
          <table class="rows" style={{ 'margin-top': '4px' }}>
            <thead><tr>{head('name', 'Port', 1)}{head('iso', 'Country', 1)}{head('week', 'Ships, 7 days', -1, true)}{head('change', 'Against usual', -1, true, 'Against the average week of the eight weeks before')}{head('tin', 'Tonnes in', -1, true)}{head('tout', 'Tonnes out', -1, true)}<th style={{ width: '64px' }}>Carries</th></tr></thead>
            <tbody><For each={rows().slice(0, most())} fallback={<tr><td colspan="7" class="dim all">No port matches.</td></tr>}>{(i) => (
              <tr class="go" aria-selected={harbour() === p().id[i]} onClick={() => { setHarbour(harbour() === p().id[i] ? null : p().id[i]); if (harbour()) lookAt(p().lat[i], p().lon[i], 0.2) }}>
                <td class="cut"><button class="pick">{p().name[i]}</button></td><td class="cut dim">{countryName(p().iso3[i])}</td><td class="n fit">{num(p().week[i])}</td>
                <td class="n fit"><span class="tint" style={{ '--heat': heat(pct(p().week[i], p().usual[i]), 45) }}>{change(pct(p().week[i], p().usual[i]), 0)}</span></td>
                <td class="n fit calc">{short(p().tin[i])}</td><td class="n fit calc">{short(p().tout[i])}</td><td><Mix of={p().mix[i]} /></td>
              </tr>
            )}</For></tbody>
          </table>
          <Show when={rows().length > most()}><div style={{ 'margin-top': '5px' }}><Key onPress={() => setMost(most() + 100)}>Show more of {num(rows().length)}</Key></div></Show>
          <p class="swatches dim" style={{ 'margin-top': '5px', 'font-size': '10px' }}><For each={CARRIES}>{(c, i) => <span><i style={{ background: pen.kinds[i()] }} />{c}</span>}</For></p>
          <p class="note" style={{ 'margin-top': '4px' }}>The week from {utcDay(p().t0)} to {utcDay(p().t1)}. The International Monetary Fund and Oxford University count the ships from their radio signals as satellites hear them, and estimate the tonnes from how deep each lies in the water. The figures come about a week late, from <Out url="https://portwatch.imf.org/">IMF PortWatch</Out>.</p>
        </section>
        <Show when={mine().length}>
          <section>
            <h3>Ships due, in port and just left</h3>
            <table class="rows" style={{ 'margin-top': '3px' }}>
              <thead><tr><th>Ship</th><th>Port</th><th>From</th><th>To</th><th class="fit">State</th><th class="n fit">Time, UTC</th></tr></thead>
              <tbody><For each={[...mine()].sort((a, b) => Math.abs(a.t - now()) - Math.abs(b.t - now())).slice(0, 50)}>{(c) => (
                <tr class={c.mmsi && ships()?.id.includes(c.mmsi) ? 'go' : ''} onClick={() => { const i = c.mmsi ? (ships()?.id.indexOf(c.mmsi) ?? -1) : -1; if (i >= 0) { setShip(c.mmsi!); setSeaView('ships'); lookAt(ships()!.lat[i], ships()!.lon[i], 0.08) } }}>
                  <td class="cut">{c.mmsi && ships()?.id.includes(c.mmsi) ? <button class="pick">{c.ship}</button> : c.ship}</td><td class="cut dim">{c.port}</td><td class="cut dim">{c.from}</td><td class="cut dim">{c.to}</td><td class={`fit ${c.state === 'in' ? 'good' : ''}`}>{c.state === 'in' ? 'in port' : c.state}</td><td class="n fit">{stamp(c.t).replace(' UTC', '')}</td>
                </tr>
              )}</For></tbody>
            </table>
            <p class="note" style={{ 'margin-top': '4px' }}>Only Finland and Hong Kong publish the calls at their ports for everyone. From <Out url="https://www.digitraffic.fi/en/marine-traffic/">Fintraffic</Out> and the <Out url="https://www.mardep.gov.hk/en/public-services/enquiry-services/arrival-departure/index.html">Hong Kong Marine Department</Out>.</p>
          </section>
        </Show>
      </>
    )}</Show>
  )
}
const Mix = (p: { of: number[] }) => <span class="bars" title={p.of.map((v, i) => v && `${CARRIES[i]} ${v}%`).filter(Boolean).join(', ')}><For each={p.of}>{(v, i) => <Show when={v > 0}><i style={{ flex: v, background: pen.kinds[i()] }} /></Show>}</For></span>

function Quay(p: { i: number }) {
  const o = () => ports()!
  const n = () => countryName(o().iso3[p.i])
  return (
    <section class="rel strong">
      <div class="row" style={{ 'align-items': 'baseline' }}><b style={{ 'font-size': '14px' }}>{o().name[p.i]}</b><span class="fill">{n()}</span><Key class="icon" label="Close" onPress={() => setHarbour(null)}>×</Key></div>
      <div class="quad" style={{ 'margin-top': '5px' }}>
        <div><span>Ships in 7 days</span><b>{num(o().week[p.i])}<small>usually {num(o().usual[p.i])}</small></b></div>
        <div><span>Tonnes brought in</span><b class="calc">{short(o().tin[p.i])}</b></div>
        <div><span>Tonnes taken out</span><b class="calc">{short(o().tout[p.i])}</b></div>
        <div><span>Ships a year</span><b>{num(o().year[p.i])}</b></div>
      </div>
      <p style={{ 'margin-top': '5px' }}>{o().in[p.i] >= 0.1 || o().out[p.i] >= 0.1 ? `Handles ${num(o().in[p.i], o().in[p.i] < 10 ? 1 : 0)}% of what ${n()} imports by sea and ${num(o().out[p.i], o().out[p.i] < 10 ? 1 : 0)}% of what it exports. ` : ''}{o().goods[p.i]?.length ? `Most of it: ${o().goods[p.i]!.join(', ').replace(/ Products/g, '').toLowerCase()}.` : ''}</p>
    </section>
  )
}
/** The sea trade of one country over ninety days. */
function AtSea(p: { iso: string; t: Trade }) {
  const c = () => p.t.of[p.iso]
  const day = (i: number, n: number) => p.t.t1 - (n - 1 - i) * DAY
  /** Seven-day means, because ships come and go with the week. */
  const line = (l: number[] | undefined): Pt[] => (l ?? []).flatMap((_, i, a) => (i < 6 ? [] : [[day(i, a.length), a.slice(i - 6, i + 1).reduce((x, y) => x + y, 0) / 7] as Pt]))
  return (
    <section>
      <div class="quad">
        <div><span>Ships a day, {countryName(p.iso)}</span><b>{num(c().calls, c().calls < 10 ? 1 : 0)}<small>{change(pct(c().calls, c().then.calls), 0)} in a year</small></b></div>
        <div><span>Tonnes in, a day</span><b class="calc">{short(c().in)}<small>{change(pct(c().in, c().then.in), 0)}</small></b></div>
        <div><span>Tonnes out, a day</span><b class="calc">{short(c().out)}<small>{change(pct(c().out, c().then.out), 0)}</small></b></div>
      </div>
      <Show when={c().tin?.length}>
        <div class="two" style={{ 'margin-top': '6px' }}>
          <TimeChart title="Ships calling, a day" height={76} gap={5 * DAY} from={day(6, c().days!.length)} to={p.t.t1} tracks={[{ name: 'Ships', pts: line(c().days), area: true }]} />
          <TimeChart title="Tonnes, a day" height={76} gap={5 * DAY} from={day(6, c().tin!.length)} to={p.t.t1} fmt={short} tracks={[{ name: 'In', pts: line(c().tin), ink: pen.kinds[0] }, { name: 'Out', pts: line(c().tout), ink: pen.kinds[5] }]} />
        </div>
      </Show>
      <p class="note" style={{ 'margin-top': '3px' }}>The 30 days to {utcDay(p.t.t1)} against the same days a year before{c().tin?.length ? '. The lines are means of seven days' : ''}.</p>
    </section>
  )
}

// ----------------------------------------------------------------- straits

function Narrows() {
  const straits = data<Straits>('straits')
  const trouble = data<Disruption[]>('disruptions')
  const list = createMemo(() => [...(straits()?.of ?? [])].sort((a, b) => b.usual - a.usual))
  const at = () => list().find((s) => s.id === strait()) ?? null
  const day = (i: number) => straits()!.t0 + i * DAY
  const pts = (l: number[]): Pt[] => l.map((v, i) => [day(i), v])
  const names = (d: Disruption) => (d.ports ?? []).map((id) => list().find((s) => s.id === id)?.name).filter((n) => n && !told(d).includes(n)).join(', ')
  return (
    <Show when={straits()} fallback={<p class="empty">{asleep('straits') ? 'The counts have not arrived lately.' : 'The counts have not arrived yet.'}</p>}>{(z) => (
      <>
        <Show when={trouble()?.length}>
          <section><h3>Disrupted now</h3><For each={trouble()}>{(d) => <div class="rel"><div class="row"><b class={d.level === 'red' ? 'l2' : ''}>{title(d.name)}</b><span class="fill" /><span class="dim">since {utcDay(d.from, true)}{d.to ? `, until ${utcDay(d.to)}` : ''}</span></div><p>{told(d)}. {names(d) && <span class="dim">Concerns {names(d)}.</span>}</p></div>}</For></section>
        </Show>
        <Show when={at()}>{(s) => (
          <section class="rel strong">
            <div class="row"><b style={{ 'font-size': '14px' }} class="fill">{s().name}</b><Key class="icon" label="Close" onPress={() => setStrait(null)}>×</Key></div>
            <TimeChart title="Ships a day" height={112} gap={4 * DAY} min={0} fmt={(v) => num(v)} from={z().t0} to={z().t1} refs={[{ v: s().usual, label: `usual, ${num(s().usual, 1)}` }, ...(Math.abs(s().then - s().usual) > s().usual * 0.07 ? [{ v: s().then, label: `a year ago, ${num(s().then, 1)}` }] : [])]} tracks={[{ name: 'All ships', pts: pts(s().n) }, { name: 'Tankers', pts: pts(s().tank), ink: pen.kinds[5] }, { name: 'Container ships', pts: pts(s().box), ink: pen.kinds[0] }]} />
            <p class="note" style={{ 'margin-top': '3px' }}>These ships could carry {short(lately(s().cap))} tonnes a day in the last week, against {short(s().thencap)} a year before. {s().goods?.length ? `Mostly ${s().goods!.join(', ').replace(/ Products/g, '').toLowerCase()}.` : ''}</p>
          </section>
        )}</Show>
        <section>
          <h3>Ships a day through the straits and canals of world trade</h3>
          <table class="rows" style={{ 'margin-top': '3px' }}>
            <thead><tr><th>Passage</th><th class="n fit">Last 7 days</th><th class="n fit">Usual</th><th class="n fit">Against usual</th><th class="n fit">Against last year</th><th style={{ width: '112px' }}>{utcDay(z().t0)} to {utcDay(z().t1)}</th></tr></thead>
            <tbody><For each={list()}>{(s) => (
              <tr class="go" aria-selected={strait() === s.id} onClick={() => { setStrait(strait() === s.id ? null : s.id); if (strait()) lookAt(s.lat, s.lon, 0.35) }}>
                <td class="cut"><button class={empty(s) ? 'l2' : 'pick'}>{s.name}</button></td><td class="n fit">{num(lately(s.n), lately(s.n) < 20 ? 1 : 0)}</td><td class="n fit dim">{num(s.usual, s.usual < 20 ? 1 : 0)}</td>
                <td class="n fit"><span class="tint" style={{ '--heat': heat(pct(lately(s.n), s.usual), 45) }}>{change(pct(lately(s.n), s.usual), 0)}</span></td><td class="n fit">{change(pct(lately(s.n), s.then), 0)}</td><td><Spark pts={pts(s.n)} width={104} height={14} /></td>
              </tr>
            )}</For></tbody>
          </table>
          <p class="note" style={{ 'margin-top': '5px' }}>Counted from the radio signals of ships as satellites hear them, by <Out url="https://portwatch.imf.org/">IMF PortWatch</Out>. The newest day is {utcDay(z().t1)}. Usual is the average day of a whole year. An amber name has less than half of its usual traffic. Ships that switch their radio off are not counted.</p>
        </section>
      </>
    )}</Show>
  )
}
/** Sentence case, and without the dates that are shown beside it. */
const told = (d: Disruption) => d.text.replace(/ from: .*$/, '').replace(/^Trade D/, 'Trade d').replace(/\.$/, '')
const title = (s: string) => (s === 'HORMUZ-26' ? 'Strait of Hormuz' : s.replace(/\B\w+/g, (x) => x.toLowerCase()))

// ------------------------------------------------------ rivers and borders

function Ashore() {
  const water = data<Waterway[]>('waterways')
  const border = data<Crossing[]>('borders')
  const [side, setSide] = createSignal<'MEX' | 'CAN'>('MEX')
  const rows = createMemo(() => (border() ?? []).filter((b) => b.iso3 === side()).sort((a, b) => Number(b.open) - Number(a.open) || Math.max(b.truck ?? -1, b.car ?? -1) - Math.max(a.truck ?? -1, a.car ?? -1)))
  const mins = (v: number | null) => (v === null ? <span class="dim">–</span> : v === 0 ? 'none' : span(v * 60))
  return (
    <>
      <section>
        <h3>Water that freight depends on</h3>
        <div class="two" style={{ 'margin-top': '4px' }}><For each={water()} fallback={<p class="note">{asleep('waterways') ? 'No gauge has answered lately.' : 'The gauges have not answered yet.'}</p>}>{(w) => (
          <Show when={w.line.length > 1}><TimeChart title={w.name} unit={w.unit} height={86} gap={6 * DAY} from={w.line[0][0]} to={Math.max(w.line.at(-1)![0], w.line[0][0] + DAY)} tracks={[{ name: w.name, pts: w.line, ink: 'var(--water)' }]} fmt={(v) => num(v, w.unit === 'cm' ? 0 : 1)} refs={[...(w.mean ? [{ v: w.mean, label: 'usual' }] : []), ...(w.low ? [{ v: w.low, label: 'low' }] : [])]} note={`${w.about} ${w.org}.`} /></Show>
        )}</For></div>
      </section>
      <section>
        <div class="row"><h3>Waits at the borders of the United States, into the country</h3><span class="fill" /><Choice<'MEX' | 'CAN'> label="Border" value={side()} onPick={setSide} options={[['MEX', 'From Mexico'], ['CAN', 'From Canada']]} /></div>
        <table class="rows" style={{ 'margin-top': '4px' }}>
          <thead><tr><th>Crossing</th><th class="n fit">Trucks</th><th class="n fit">Lanes</th><th class="n fit">Cars</th><th class="n fit">Lanes</th><th class="n fit">On foot</th></tr></thead>
          <tbody><For each={rows()} fallback={<tr><td colspan="6" class="dim all">{asleep('borders') ? 'The waits have not arrived lately.' : 'The waits have not arrived yet.'}</td></tr>}>{(b) => (
            <tr><td class="cut">{b.name}{b.bridge ? <span class="dim"> {b.bridge}</span> : ''}</td><Show when={b.open} fallback={<td colspan="5" class="n dim">closed</td>}><td class={`n fit ${(b.truck ?? 0) >= 60 ? 'l2' : ''}`}>{mins(b.truck)}</td><td class="n fit dim">{b.lanes || '–'}</td><td class={`n fit ${(b.car ?? 0) >= 60 ? 'l2' : ''}`}>{mins(b.car)}</td><td class="n fit dim">{b.cars || '–'}</td><td class="n fit">{mins(b.foot)}</td></Show></tr>
          )}</For></tbody>
        </table>
        <p class="note" style={{ 'margin-top': '4px' }}>From <Out url="https://bwt.cbp.gov/">US Customs and Border Protection</Out>, renewed about once an hour. An hour or more is amber.</p>
      </section>
    </>
  )
}
