import { createMemo, createSignal, For, Show } from 'solid-js'
import type { Cell, Kind, Relation, Verdict } from '../lib/types'
import { num, plural, span } from '../lib/fmt'
import { KIND_ORDER } from '../lib/glyph'
import { MAGENTA } from '../lib/theme'
import { analysis, event, kindCode, now } from '../state'
import { Badge, Choice, Glyph, kindName, Out } from '../ui/bits'
import { GRADES, Link, Name } from './Evidence'

type View = 'found' | 'tests' | 'matrix' | 'groups'

/** What the engine tested, what survived, and how often it fools itself. */
export function Links() {
  const [view, setView] = createSignal<View>('found')
  const a = analysis
  const found = createMemo(() => (a()?.relations ?? []).filter((r) => r.grade === 'stated' || r.grade === 'consistent').sort((x, y) => y.t - x.t))
  return (
    <>
      <div class="head">
        <h2>Relationships</h2><span class="fill" />
        <Choice<View> label="View" value={view()} onPick={setView} options={[['found', 'Found'], ['tests', 'Hypotheses'], ['matrix', 'All pairs'], ['groups', 'Situations']]} />
      </div>
      <div class="scroll">
        <Show when={a()} fallback={<p class="empty">The engine starts once enough events have been loaded.</p>}>
          <div class="page">
            <Trust />
            <Show when={view() === 'found'}><Found list={found()} /></Show>
            <Show when={view() === 'tests'}><Tests /></Show>
            <Show when={view() === 'matrix'}><Matrix /></Show>
            <Show when={view() === 'groups'}><Groups /></Show>
          </div>
        </Show>
      </div>
    </>
  )
}

/** The engine's own record: does it see patterns where there are none? */
function Trust() {
  const d = () => analysis()!.audit
  const good = () => d().trust === 'nominal'
  return (
    <section class="trust">
      <div style={{ 'min-width': 0 }}>
        <h3 class={good() ? 'good' : 'l2'} style={{ 'font-size': '14px' }}>{good() ? 'Self-check passed' : 'Self-check failed: pattern findings are withheld'}</h3>
        <p class="note" style={{ 'margin-top': '4px' }}>
          Nothing here says that one event caused another. The engine reports when two events fit a documented process more closely than chance allows, and gives the case against it as well.
        </p>
        <dl class="pairs" style={{ 'margin-top': '8px' }}>
          <dt>Tests in this run</dt><dd class="mono">{num(d().tests)}, in {num(d().millis)} ms, {span(now() - analysis()!.at)} ago</dd>
          <dt>Set aside as chance</dt><dd class="mono">{num(d().rejected)}</dd>
          <dt>Impossible links tested</dt><dd class="mono">{d().controls}, of which {d().controlsFired} fired</dd>
          <dt>Random dates flagged</dt><dd class="mono">{(d().placeboRate * 100).toFixed(1)}% at the 5% level, over {num(d().placeboTests)} trials</dd>
        </dl>
      </div>
      <Curve />
    </section>
  )
}

/** Calibration: how often random dates look significant, at every threshold. */
function Curve() {
  const S = 132, L = 26, B = 22
  const c = () => analysis()!.audit.curve
  const x = (v: number) => L + v * (S - L - 4), y = (v: number) => 4 + (1 - v) * (S - B - 4)
  const line = () => c().map((v, i) => `${i ? 'L' : 'M'}${x(i / (c().length - 1)).toFixed(1)} ${y(v).toFixed(1)}`).join('')
  return (
    <figure class="chart" style={{ width: `${S}px` }}>
      <svg width={S} height={S} role="img" aria-label="Share of random dates flagged at each threshold. It stays below the diagonal, so the engine is cautious." style={{ width: `${S}px` }}>
        <line x1={x(0)} y1={y(0)} x2={x(1)} y2={y(1)} stroke="var(--faint)" stroke-dasharray="3 3" />
        <line x1={L} x2={S - 4} y1={y(0)} y2={y(0)} stroke="var(--edge)" /><line x1={L} x2={L} y1={4} y2={y(0)} stroke="var(--edge)" />
        <path d={line()} fill="none" stroke={MAGENTA} stroke-width="1.8" />
        <text x={L - 4} y={y(1) + 7} text-anchor="end">1</text><text x={L - 4} y={y(0)} text-anchor="end">0</text>
        <text x={S - 4} y={S - 9} text-anchor="end">threshold</text><text x={x(0.5) + 3} y={y(0.5) - 6} text-anchor="end">honest</text>
      </svg>
      <figcaption class="note" style={{ 'font-size': '11px' }}>False alarms on random dates. Below the dashed line is cautious.</figcaption>
    </figure>
  )
}

function Found(p: { list: Relation[] }) {
  const [more, setMore] = createSignal<Relation['grade'] | null>(null)
  const rest = (g: Relation['grade']) => analysis()!.relations.filter((r) => r.grade === g).sort((x, y) => y.t - x.t)
  return (
    <>
      <section>
        <h3>{p.list.length ? plural(p.list.length, 'relationship') + ' beyond coincidence' : 'No relationship stands out right now'}</h3>
        <Show when={!p.list.length}><p class="note" style={{ 'margin-top': '4px' }}>That is the usual result. Most events near each other in time are unrelated, and the engine is built to say so.</p></Show>
        <For each={p.list.slice(0, 40)}>{(r) => <Link r={r} open={false} />}</For>
      </section>
      <section>
        <h3>Weaker or everyday connections</h3>
        <For each={['coverage', 'sequence', 'chance'] as const}>{(g) => (
          <div style={{ 'margin-top': '8px' }}>
            <button style={{ display: 'flex', gap: '8px', width: '100%', color: 'var(--cyan)' }} aria-expanded={more() === g} onClick={() => setMore(more() === g ? null : g)}>
              <span class="n" style={{ width: '30px' }}>{rest(g).length}</span><span>{GRADES[g].name}</span>
            </button>
            <p class="note" style={{ 'padding-left': '38px' }}>{GRADES[g].about}</p>
            <Show when={more() === g}><For each={rest(g).slice(0, 60)}>{(r) => <Link r={r} open={false} />}</For></Show>
          </div>
        )}</For>
      </section>
    </>
  )
}

const STATUS: Record<Verdict['status'], [string, string]> = {
  supported: ['Seen more than chance', 'calc'], 'two-way': ['Happen together, order unclear', 'l1'], 'not-seen': ['No pattern beyond luck', 'dim'], 'too-little-data': ['Not testable yet', 'dim'], clean: ['Silent, as it should be', 'good'], 'false-alarm': ['False alarm', 'l3'],
}

function Tests() {
  const real = () => analysis()!.verdicts.filter((v) => !v.control)
  const fake = () => analysis()!.verdicts.filter((v) => v.control)
  return (
    <>
      <section>
        <h3>Documented processes, tested against the record</h3>
        <p class="note" style={{ margin: '4px 0 8px' }}>The bar is what chance would produce in 95 of 100 shuffled histories. The mark is what happened. Only a mark beyond the bar means anything.</p>
        <For each={real()}>{(v) => <Test v={v} />}</For>
      </section>
      <section>
        <h3>Links that cannot be real</h3>
        <p class="note" style={{ margin: '4px 0 8px' }}>No known process connects these pairs, so any “discovery” here would prove the engine is seeing things. If one fires, every pattern finding is withheld.</p>
        <For each={fake()}>{(v) => <Test v={v} />}</For>
      </section>
    </>
  )
}

function Test(p: { v: Verdict }) {
  const [open, setOpen] = createSignal(false)
  const v = () => p.v
  const top = () => Math.max(4, v().high * 1.25, v().hits * 1.15)
  const pos = (n: number) => `${(Math.min(n, top()) / top()) * 100}%`
  const dry = () => v().status === 'too-little-data'
  return (
    <div class="test-row">
      <button style={{ display: 'grid', 'grid-template-columns': '46px minmax(0,1fr) auto', gap: '8px', width: '100%', 'align-items': 'center', height: '26px' }} aria-expanded={open()} onClick={() => setOpen(!open())}>
        <span style={{ display: 'flex', gap: '6px' }} class="dim"><Glyph kind={v().a} size={16} /><Glyph kind={v().b} size={16} /></span>
        <span class="cut">{v().name}</span>
        <span class={STATUS[v().status][1]}>{STATUS[v().status][0]}</span>
      </button>
      <Show when={!dry()} fallback={<p class="note" style={{ 'padding-left': '54px' }}>{v().statement}</p>}>
        <div style={{ display: 'grid', 'grid-template-columns': '46px minmax(0,1fr) 132px', gap: '8px', 'align-items': 'center' }}>
          <span />
          <div class="meter">
            <i style={{ left: pos(v().low), width: `calc(${pos(v().high)} - ${pos(v().low)})` }} /><s style={{ left: pos(v().expected) }} /><b class={v().status === 'supported' ? 'calc' : ''} style={{ left: pos(v().hits) }} />
          </div>
          <span class="mono dim" style={{ 'text-align': 'right', 'white-space': 'nowrap' }}><b style={{ color: 'var(--ink)', 'font-weight': 400 }}>{v().hits}</b> of {v().anchors}, luck {v().expected.toFixed(1)}</span>
        </div>
      </Show>
      <Show when={open()}>
        <div style={{ padding: '6px 0 6px 54px' }}>
          <p>{v().statement}</p>
          <dl class="pairs" style={{ 'margin-top': '6px' }}>
            <dt>Documented process</dt><dd>{v().control ? 'None accepted by science' : v().mechanism}</dd>
            <dt>Source</dt><dd><Out url={v().ref.url}>{v().ref.title}</Out></dd>
            <dt>Window</dt><dd class="mono">{v().hours[0] ? `${span(v().hours[0] * 3600)} to ` : 'up to '}{span(v().hours[1] * 3600)}{v().km ? `, within ${num(v().km)} km` : ', same country or worldwide'}</dd>
            <dt>Chance of this by luck</dt><dd class="mono">p {fine(v().p)}, after correction for many tests q {fine(v().q)}</dd>
            <dt>Run backwards</dt><dd class="mono">{v().backHits} matches, p {fine(v().backP)}</dd>
            <dt>Random dates flagged</dt><dd class="mono">{(v().placebo * 100).toFixed(1)}% of {num(v().placebos)}</dd>
          </dl>
        </div>
      </Show>
    </div>
  )
}
const fine = (p: number) => (p < 0.001 ? '< 0.001' : p.toFixed(3))

/** Every ordered pair of kinds, without a hypothesis. A place to look, not a finding. */
function Matrix() {
  const [at, setAt] = createSignal<Cell | null>(null)
  const kinds = createMemo(() => KIND_ORDER.filter((k) => k !== 'news'))
  const by = createMemo(() => new Map(analysis()!.matrix.map((c) => [`${c.a}|${c.b}`, c])))
  const ink = (c: Cell) => {
    if (c.lift < 0) return 'transparent'
    const s = Math.max(-1, Math.min(1, Math.log2(Math.max(c.lift, 0.12)) / 2.5))
    return s >= 0 ? `color-mix(in srgb, var(--magenta) ${8 + s * 75}%, transparent)` : `color-mix(in srgb, var(--dim) ${8 - s * 35}%, transparent)`
  }
  return (
    <section>
      <h3>What tends to follow what</h3>
      <p class="note" style={{ margin: '4px 0 10px' }}>
        Each square compares how often the column followed the row nearby within three days with what shuffled dates give. Exploratory only: with this many squares, some always look striking by luck. A bright outline marks those that survive correction.
      </p>
      <div class="grid14" style={{ 'grid-template-columns': `42px repeat(${kinds().length}, minmax(0, 1fr))` }} onPointerLeave={() => setAt(null)}>
        <span /><For each={kinds()}>{(k) => <span class="code" title={kindName(k)}>{kindCode(k)}</span>}</For>
        <For each={kinds()}>{(a) => (
          <>
            <span class="code" title={kindName(a)}>{kindCode(a)}</span>
            <For each={kinds()}>{(b) => {
              const c = () => by().get(`${a}|${b}`)
              return (
                <Show when={c() && c()!.lift >= 0} fallback={<i class="none" onPointerEnter={() => setAt(c() ?? null)} />}>
                  <button style={{ background: ink(c()!) }} classList={{ sig: c()!.q < 0.1 }} aria-label={cellText(c()!)} onPointerEnter={() => setAt(c()!)} onFocus={() => setAt(c()!)}>{c()!.lift >= 9.5 ? '9+' : c()!.lift.toFixed(1)}</button>
                </Show>
              )
            }}</For>
          </>
        )}</For>
      </div>
      <p style={{ 'min-height': '36px', 'margin-top': '8px' }}>{at() ? cellText(at()!) : <span class="dim">Read along a row: 2.0 means twice as often as chance, 1.0 means no difference. Blank squares have too little history.</span>}</p>
    </section>
  )
}
const word = (k: Kind) => kindName(k).toLowerCase()
function cellText(c: Cell): string {
  if (c.lift < 0) return `${kindName(c.a)}, then ${word(c.b)}: too little shared history to compare.`
  return `${kindName(c.a)}, then ${word(c.b)}: ${c.lift.toFixed(2)} times the rate expected by chance, from ${plural(c.hits, 'match', 'matches')} after ${plural(c.anchors, 'event')}. ${c.q < 0.1 ? 'Survives correction for many tests.' : 'Not distinguishable from luck.'}${c.known ? ' A documented process exists for this pair.' : ''}`
}

/** Events that belong to one unfolding story. */
function Groups() {
  const list = createMemo(() => [...analysis()!.situations].sort((a, b) => b.level - a.level || b.t1 - a.t1))
  return (
    <section>
      <h3>{plural(list().length, 'situation')} under way</h3>
      <p class="note" style={{ margin: '4px 0 8px' }}>Events joined by at least one connection, such as an earthquake with its aftershocks, bulletin and headlines. At least two of them were active in the past two weeks.</p>
      <For each={list().slice(0, 60)}>{(s) => (
        <details class="rel">
          <summary style={{ display: 'flex', gap: '8px', 'align-items': 'center', cursor: 'pointer' }}>
            <span class={`l${s.level}`} style={{ display: 'flex', gap: '4px' }}><For each={s.kinds}>{(k) => <Glyph kind={k} size={15} />}</For></span>
            <span class="cut" style={{ flex: 1 }}>{s.title}</span><span class="dim mono">{s.events.length} events, {now() - s.t1 < 3600 ? 'active now' : `last ${span(now() - s.t1)} ago`}</span><Show when={s.level > 1}><Badge level={s.level} /></Show>
          </summary>
          <ul style={{ 'margin-top': '6px' }}><For each={s.events.slice(0, 30)}>{(id) => <li style={{ height: '22px' }}><Name e={event(id)} /></li>}</For></ul>
        </details>
      )}</For>
    </section>
  )
}
