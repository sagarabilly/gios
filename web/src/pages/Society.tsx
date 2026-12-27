import { createMemo, createResource, createSignal, For, Show } from 'solid-js'
import type { Advice, Ev, Series, Uprooted, Wiki } from '../lib/types'
import { fromUS } from '../lib/facts'
import { ago, dayOf, num, plural, short, signed, the, utcDay } from '../lib/fmt'
import { MAGENTA } from '../lib/theme'
import { beat, boot, chooseEvent, chooseTheatre, city, countryName, data, events, fed, get, inScope, newsrooms, none, now, place, rev, selected, setPage, theatre } from '../state'
import { Spark, TimeChart, type Pt } from '../ui/chart'
import { Badge, Choice, Out } from '../ui/bits'
import { Steps } from '../ui/safe'

/** Unrest, disease, displacement and the news: what software and agencies report about people. */
export function Society() {
  const [days, setDays] = createSignal<number>(7)
  const pick = (kind: Ev['kind'], back: number) => {
    rev()
    theatre()
    city()
    return [...events.values()].filter((e) => e.kind === kind && inScope(e) && (e.open || Math.max(e.t0, e.t1) > beat() - back * 86400))
  }
  const unrest = createMemo(() => pick('unrest', days()).sort((a, b) => (b.mag ?? 0) - (a.mag ?? 0)))
  const health = createMemo(() => pick('health', 90).sort((a, b) => b.t0 - a.t0))
  const wiki = data<Wiki>('wiki')
  const moved = data<Record<string, Uprooted>>('displaced')
  const advice = data<Record<string, Advice>>('advice')
  const away = (m: Uprooted) => m.fled + m.fledAsk + m.idp + (m.oip ?? 0)
  const fled = createMemo(() => Object.entries(moved() ?? {}).filter(([k, m]) => (!theatre() || k === theatre()) && away(m) > 0).sort((a, b) => away(b[1]) - away(a[1])))
  const worst = createMemo(() => Object.entries(advice() ?? {}).flatMap(([k, x]) => { const a = fromUS(x); return a && (theatre() ? k === theatre() : a.level >= 4) ? [[k, a] as const] : [] }).sort((a, b) => b[1].t - a[1].t))
  const go = (iso: string) => (chooseTheatre(iso), setPage('guide'))
  const isos = createMemo(() => (boot()?.theatres ?? []).map((t) => t.iso3))
  const [tone] = createResource(() => [isos().join(), days(), fed('gdelt', 'gdelt-week')] as const, ([l, d]) => get<Series>(`/api/series?names=${l.split(',').flatMap((i) => [`tone.${i}`, `news.${i}`, `conflict.${i}`]).join(',')}&from=${now() - d * 86400}&max=4000`))
  const total = (p: Pt[]) => p.reduce((a, b) => a + b[1], 0)
  const mean = (p?: Pt[]) => (p?.length ? p.reduce((a, b) => a + b[1], 0) / p.length : null)
  const rows = createMemo(() => (boot()?.theatres ?? []).map((t) => {
    const s = tone.latest ?? {}
    return { t, tone: s[`tone.${t.iso3}`] ?? [], news: s[`news.${t.iso3}`] ?? [], conflict: s[`conflict.${t.iso3}`] ?? [] }
  }).sort((a, b) => (mean(a.tone) ?? 9) - (mean(b.tone) ?? 9)))
  const one = () => rows().find((r) => r.t.iso3 === theatre())
  const labels = createMemo(() => {
    const m = new Map<string, number>()
    for (const e of unrest()) m.set(e.title.split(' reports,')[0], (m.get(e.title.split(' reports,')[0]) ?? 0) + 1)
    return [...m].sort((a, b) => b[1] - a[1])
  })
  /** One line per place: the latest report opens, the days with reports are counted. */
  const places = createMemo(() => {
    const m = new Map<string, { e: Ev; most: number; days: Set<number> }>()
    for (const e of unrest()) {
      const k = e.title.replace(' reports,', ',')
      const x = m.get(k) ?? m.set(k, { e, most: 0, days: new Set() }).get(k)!
      if (e.t0 > x.e.t0) x.e = e
      x.most = Math.max(x.most, e.mag ?? 0)
      x.days.add(Math.floor(e.t0 / 86400))
    }
    return [...m].sort((a, b) => b[1].days.size - a[1].days.size || b[1].most - a[1].most)
  })
  return (
    <>
      <div class="head"><h2>Society</h2><span class="fill" /><Choice<number> label="Time range" value={days()} onPick={setDays} options={[[1, '24 h'], [3, '3 d'], [7, '7 d']]} /></div>
      <div class="scroll"><div class="page">
        <Show when={wiki()?.news.length && !theatre()}>
          <section>
            <h3>In the news, chosen by Wikipedia’s editors</h3>
            <ul style={{ 'margin-top': '3px', display: 'grid', gap: '3px' }}><For each={wiki()!.news.slice(0, 6)}>{(x) => <li class="prose" style={{ 'font-size': '11.5px', 'line-height': 1.4 }}>{x.text} <Out url={x.url}>Read more</Out></li>}</For></ul>
          </section>
        </Show>
        <section>
          <h3>Unrest and violence in the news{unrest().length ? `, ${num(unrest().length)}` : ''}</h3>
          <p class="note" style={{ margin: '3px 0 6px' }}>Read, labelled and placed by GDELT’s software from world news. Labels and places are sometimes wrong, so GIOS never rates these above an advisory.</p>
          <div class="dim" style={{ display: 'flex', gap: '14px', 'flex-wrap': 'wrap' }}><For each={labels()}>{([k, n]) => <span>{k} <b class="mono" style={{ color: 'var(--ink)', 'font-weight': 400 }}>{n}</b></span>}</For></div>
          <table class="rows" style={{ 'margin-top': '4px' }}>
            <thead><tr><th>Report</th><th class="n fit">Days</th><th class="n fit" title="The most outlets on one day">Outlets</th><th class="n fit">Latest</th></tr></thead>
            <tbody><For each={places().slice(0, 16)} fallback={<tr><td colspan="4" class="dim">{none('None.', 'unrest')}</td></tr>}>{([k, x]) => (
              <tr class="go" aria-selected={selected() === x.e.id} onClick={() => chooseEvent(x.e.id)}><td class="cut"><button class={`l${Math.max(1, x.e.level)}`}>{k}</button></td><td class="n fit">{x.days.size}</td><td class="n fit">{num(x.most)}</td><td class="n fit dim">{ago(x.e.t0, now())}</td></tr>
            )}</For></tbody>
          </table>
        </section>
        <section>
          <h3>Outbreak notices from WHO, 90 days</h3>
          <ul style={{ 'margin-top': '3px' }}><For each={health().slice(0, 12)} fallback={<li class="note">{none(place() ? `None for ${the(place())}.` : 'None.', 'health')}</li>}>{(e) => (
            <li><button style={{ display: 'flex', gap: '8px', width: '100%', height: '18.5px', 'align-items': 'center' }} onClick={() => chooseEvent(e.id)}><span class={`cut l${Math.max(1, e.level)}`} style={{ flex: 1 }}>{e.title}</span><Show when={e.level >= 3}><Badge level={e.level} /></Show><span class="dim mono">{utcDay(e.t0)}</span></button></li>
          )}</For></ul>
        </section>
        <div class="two">
          <section>
            <h3>Forced to flee, by home country</h3>
            <table class="rows" style={{ 'margin-top': '2px' }}>
              <thead><tr><th>From</th><th class="n fit">Abroad</th><th class="n fit">Inside</th></tr></thead>
              <tbody><For each={fled().slice(0, 12)} fallback={<tr><td colspan="3" class="dim all">{moved() ? 'UNHCR counts none.' : 'Not received yet.'}</td></tr>}>{([iso, m]) => <tr class="go" onClick={() => go(iso)}><td class="cut"><button class="pick">{countryName(iso)}</button></td><td class="n fit" title="Refugees, asylum seekers and others in need of protection">{short(m.fled + m.fledAsk + (m.oip ?? 0))}</td><td class="n fit" title="Displaced inside their own country">{short(m.idp)}</td></tr>}</For></tbody>
            </table>
            <p class="note" style={{ 'margin-top': '3px' }}>UNHCR, {fled()[0]?.[1].year ?? 'latest year'}. Palestinians under UNRWA are counted separately and not here.</p>
          </section>
          <section>
            <h3>{theatre() ? 'Travel advice from the United States' : 'Where the US says do not travel'}</h3>
            <table class="rows" style={{ 'margin-top': '2px' }}><thead><tr><th>Country</th><th class="fit">Level</th><th class="n fit">Changed</th></tr></thead>
              <tbody><For each={worst().slice(0, 12)} fallback={<tr><td colspan="3" class="dim all">{advice() ? 'It publishes none for this place.' : 'Not received yet.'}</td></tr>}>{([iso, a]) => <tr class="go" onClick={() => go(iso)}><td class="cut"><button class="pick">{countryName(iso)}</button></td><td class="fit"><Steps level={a.level} /></td><td class="n fit dim">{dayOf(a.t)}</td></tr>}</For></tbody></table>
            <p class="note" style={{ 'margin-top': '3px' }}>{!theatre() && worst().length > 12 ? `${worst().length} in all, the latest changes first. ` : ''}The Safety page has the reasons, and what the UK says.</p>
          </section>
        </div>
        <Show when={wiki() && !theatre()}>
          <div class="two">
            <section>
              <h3>Most read on Wikipedia, {utcDay(wiki()!.day)}</h3>
              <table class="rows" style={{ 'margin-top': '2px' }}><tbody><For each={wiki()!.read.slice(0, 12)} fallback={<tr><td class="dim">No list for this day.</td></tr>}>{(r) => <tr title={r.about}><td class="cut"><Out url={r.url}>{r.title}</Out></td><td class="n fit">{short(r.views)}</td></tr>}</For></tbody></table>
              <p class="note" style={{ 'margin-top': '3px' }}>English edition, page views in one day.</p>
            </section>
            <section>
              <h3>On this day</h3>
              <ul style={{ 'margin-top': '3px', display: 'grid', gap: '3px' }}><For each={wiki()!.past.slice(0, 7)}>{(x) => <li style={{ display: 'grid', 'grid-template-columns': '32px 1fr', 'line-height': 1.38 }}><span class="mono dim">{x.year}</span><span><Out url={x.url}>{x.text}</Out></span></li>}</For></ul>
            </section>
          </div>
        </Show>
        <Show when={one() && one()!.tone.length > 3} fallback={
          <section>
            <h3>How the world’s news reads, by country</h3>
            <table class="rows" style={{ 'margin-top': '3px' }}>
              <thead><tr><th>Country</th><th class="n fit">Tone</th><th class="fit">Trend</th><th class="n fit">Conflict share</th><th class="n fit">Articles</th></tr></thead>
              <tbody><For each={rows()}>{(r) => (
                <tr class="go" onClick={() => chooseTheatre(r.t.iso3)}>
                  <td class="cut"><button style={{ color: 'var(--cyan)' }}>{r.t.short}</button></td><td class="n fit calc">{mean(r.tone) === null ? '–' : signed(mean(r.tone)!, 1)}</td><td class="fit"><Spark pts={r.tone} width={90} height={14} ink={MAGENTA} /></td>
                  <td class="n fit calc">{total(r.news) ? `${((total(r.conflict) / total(r.news)) * 100).toFixed(0)}%` : '–'}</td><td class="n fit">{r.news.length ? num(total(r.news)) : '–'}</td>
                </tr>
              )}</For></tbody>
            </table>
            <p class="note" style={{ 'margin-top': '6px' }}>Tone runs from about −10, very negative, to +10. News leans negative everywhere, so compare a country with its own past rather than with others.</p>
          </section>
        }>
          <div class="two">
            <TimeChart title="Tone of news" from={now() - days() * 86400} to={now()} tracks={[{ name: 'Tone', pts: one()!.tone, ink: MAGENTA }]} fmt={(v) => signed(v, 1)} />
            <TimeChart title="Articles counted" from={now() - days() * 86400} to={now()} min={0} tracks={[{ name: 'Articles', pts: one()!.news }]} />
          </div>
        </Show>
        <p class="note">{plural(boot()?.outlets.length ?? 0, 'newsroom')} are followed for headlines: {boot()?.outlets.join(', ')}. Their stories open on their own sites.{newsrooms().quiet.length ? ` Nothing in the time window from ${newsrooms().quiet.join(', ')}.` : ''}</p>
      </div></div>
    </>
  )
}
