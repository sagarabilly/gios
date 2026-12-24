import { createMemo, For } from 'solid-js'
import type { Level } from '../lib/types'
import { clock, plural, utc } from '../lib/fmt'
import { acknowledge, alerts, boot, city, feeds, inScope, isAcked, kinds, link, now, setPage, soloKind, tallies, theatreInfo } from '../state'

/** The warning lights along the top. Dark means nothing to worry about. */
export function Bar(p: { test: boolean; onSearch: () => void }) {
  const lights = createMemo(() => (boot()?.kinds ?? []).filter((k) => k.kind !== 'news'))
  const place = () => city() ?? theatreInfo()?.cities[0]
  const history = createMemo(() => feeds.filter((f) => !f.every && (f.state === 'waiting' || f.state === 'running')).length)
  const failing = createMemo(() => feeds.filter((f) => f.state === 'failing' || f.state === 'resting').length)
  return (
    <header class="bar" classList={{ test: p.test }}>
      <div class="mark">
        <svg width="27" height="27" viewBox="0 0 64 64" aria-hidden="true"><g fill="none" stroke="#e9eff3" stroke-width="4"><circle cx="32" cy="32" r="20" /><ellipse cx="32" cy="32" rx="8" ry="20" /><path d="M12 32h40" /></g><path d="M32 3v9M32 52v9M3 32h9M52 32h9" stroke="#ffb020" stroke-width="5" /></svg>
        <div><b>GIOS</b><small>Global Intelligence<br />Overseer System</small></div>
      </div>
      <Master level={3} name="Warning" />
      <Master level={2} name="Caution" />
      <nav class="lamps" aria-label="Events by kind">
        <For each={lights()}>{(k) => {
          const t = () => tallies().get(k.kind)
          const only = () => kinds()?.size === 1 && kinds()!.has(k.kind)
          return (
            <button class="lamp" classList={{ off: !!kinds() && !kinds()!.has(k.kind) }} data-l={t() ? t()!.top : undefined} aria-pressed={only()}
              title={`${k.name}: ${k.about}. ${t() ? `${t()!.n} active` : 'None active'}. Click to show only these.`}
              aria-label={`${k.name}, ${t()?.n ?? 0} active`}
              onClick={() => { soloKind(k.kind); setPage('alerts') }}>
              <b>{k.code}</b><span>{t()?.n ?? '·'}</span>
            </button>
          )
        }}</For>
      </nav>
      <div class="clocks">
        <b>{utc(now(), true)}<small>UTC</small></b>
        <div>{place() ? `${clock(now(), place()!.tz)} in ${place()!.name}` : `${clock(now())} your time`}</div>
      </div>
      <button class="search" onClick={p.onSearch} aria-label="Go to a place, event or page">
        <span>Go to</span><small>press /</small>
      </button>
      <button class="search" style={{ width: '92px', color: link() === 'lost' || failing() > 2 ? 'var(--amber)' : 'var(--green)' }} onClick={() => setPage('system')} title="Data feeds">
        <span>{link() === 'lost' ? 'Offline' : link() === 'starting' ? 'Starting' : 'Live'}</span>
        <small>{history() ? 'adding history' : failing() ? `${plural(failing(), 'feed')} down` : `${feeds.length} feeds`}</small>
      </button>
    </header>
  )
}

/** Lit while anything at this level is unacknowledged. Pressing it acknowledges. */
function Master(p: { level: Level; name: string }) {
  const all = createMemo(() => alerts().filter((e) => e.level === p.level && inScope(e)))
  const fresh = createMemo(() => all().filter((e) => !isAcked(e)))
  return (
    <button class={`master l${p.level}`} classList={{ lit: fresh().length > 0 }} style={{ color: fresh().length || !all().length ? undefined : `var(--l${p.level})` }}
      title={fresh().length ? `Acknowledge ${plural(fresh().length, 'new ' + p.name.toLowerCase())}` : `All ${p.name.toLowerCase()}s acknowledged`}
      onClick={() => { setPage('alerts'); acknowledge(fresh()) }}>
      <b>{all().length}</b>{p.name}
    </button>
  )
}
