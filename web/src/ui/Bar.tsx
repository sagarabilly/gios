import { createMemo, For } from 'solid-js'
import type { Level } from '../lib/types'
import { clock, localDay, plural, span, utc } from '../lib/fmt'
import { acknowledge, alerts, blind, boot, city, cut, cutOff, feeds, hushed, inScope, inTrouble, isAcked, kinds, link, live, liveFeeds, now, setPage, soloKind, tallies, theatreInfo } from '../state'

/** The warning lights along the top. Dark means nothing to worry about, hatched means that GIOS cannot tell. */
export function Bar(p: { test: boolean; onSearch: () => void }) {
  const lights = createMemo(() => (boot()?.kinds ?? []).filter((k) => k.kind !== 'news'))
  const here = () => city() ?? theatreInfo()?.cities[0]
  const history = createMemo(() => feeds.filter((f) => !f.every && !f.live && (f.state === 'waiting' || f.state === 'running')).length)
  const failing = createMemo(() => feeds.filter(inTrouble).length)
  const state = createMemo<[word: string, small: string, ink: 'amber' | 'green', why?: string]>(() => {
    if (link() === 'lost') return ['Stopped', 'no program', 'amber', 'This window has lost the GIOS program behind it. It tries again by itself.']
    if (link() === 'starting' || hushed() === 'waiting') return ['Starting', 'asking feeds', 'green']
    if (hushed()) return ['No data', 'no feed answers', 'amber', 'No feed has answered lately. Check the internet connection. GIOS tries again every minute.']
    // Slow feeds count as fresh for days, so after a cut some are not silent yet.
    if (cut()) return ['Cut off', `for ${span(now() - cut())}`, 'amber', 'Nothing can be reached. Check the internet connection. GIOS tries again every minute.']
    if (cutOff()) return ['Cut off', `${cutOff()} feeds down`, 'amber', 'Most feeds do not answer. Something may keep GIOS from the internet.']
    return ['Live', history() ? 'adding history' : failing() ? `${plural(failing(), 'feed')} down` : `${liveFeeds().length} feeds`, failing() > 2 ? 'amber' : 'green']
  })
  return (
    <header class="bar" classList={{ test: p.test }}>
      <button class="mark" title="About GIOS" onClick={() => setPage('about')}>
        <Logo size={25} />
        <div><b>GIOS</b><small>Global Intelligence<br />Overseer System</small></div>
      </button>
      <Master level={3} name="Warning" />
      <Master level={2} name="Caution" />
      <nav class="lamps" aria-label="Events by kind">
        <For each={lights()}>{(k) => {
          const t = () => tallies().get(k.kind)
          const only = () => kinds()?.size === 1 && kinds()!.has(k.kind)
          const dead = () => blind().get(k.kind)
          return (
            <button class="lamp" classList={{ off: !!kinds() && !kinds()!.has(k.kind), blind: !!dead() }} data-l={t() ? t()!.top : undefined} aria-pressed={only()}
              title={`${k.name}: ${k.about}. ${dead() === 'waiting' ? 'Waiting for the first answer' : dead() ? 'A feed for this has not answered lately, so there may be more than is shown' : t() ? `${t()!.n} active` : 'None active'}. Click to show only these.`}
              aria-label={`${k.name}, ${t()?.n ?? 0} active${dead() ? ', feed silent' : ''}`}
              onClick={() => { soloKind(k.kind); setPage('alerts') }}>
              <b>{k.code}</b><span>{t()?.n ?? (dead() === 'waiting' ? '…' : dead() ? '?' : '·')}</span>
            </button>
          )
        }}</For>
      </nav>
      <div class="clocks">
        <b>{utc(now(), true)}<small>UTC</small></b>
        <div>{here() ? `${localDay(now(), here()!.tz)}, ${clock(now(), here()!.tz)} in ${here()!.name}` : `${localDay(now(), undefined, true)}, ${clock(now())} here`}</div>
      </div>
      <button class="search" onClick={p.onSearch} aria-label="Go to a place, event or page">
        <span>Go to</span><small>press /</small>
      </button>
      <button class="search" style={{ width: '88px', color: `var(--${state()[2]})` }} onClick={() => setPage('system')} title={state()[3] ?? 'Data feeds'}>
        <span>{state()[0]}</span>
        <small>{state()[1]}</small>
      </button>
    </header>
  )
}

export const Logo = (p: { size: number }) => (
  <svg width={p.size} height={p.size} viewBox="0 0 64 64" aria-hidden="true"><g fill="none" stroke="var(--ink)" stroke-width="4"><circle cx="32" cy="32" r="20" /><ellipse cx="32" cy="32" rx="8" ry="20" /><path d="M12 32h40" /></g><path d="M32 3v9M32 52v9M3 32h9M52 32h9" stroke="var(--amber)" stroke-width="5" /></svg>
)

/** Lit while anything at this level is unacknowledged. Pressing it acknowledges. */
function Master(p: { level: Level; name: string }) {
  const all = createMemo(() => alerts().filter((e) => e.level === p.level && inScope(e)))
  const fresh = createMemo(() => all().filter((e) => !isAcked(e)))
  const hush = () => (live() ? hushed() : null) // a replay shows what the record holds
  return (
    <button class={`master l${p.level}`} classList={{ lit: fresh().length > 0 }} style={{ color: fresh().length || !all().length ? undefined : `var(--l${p.level})` }}
      title={fresh().length ? `Acknowledge ${plural(fresh().length, 'new ' + p.name.toLowerCase())}` : hush() && !all().length ? 'Not known: no feed has answered yet or lately' : `All ${p.name.toLowerCase()}s acknowledged`}
      onClick={() => { setPage('alerts'); acknowledge(fresh()) }}>
      <b>{all().length || (hush() === 'waiting' ? '…' : hush() ? '?' : 0)}</b>{p.name}
    </button>
  )
}
