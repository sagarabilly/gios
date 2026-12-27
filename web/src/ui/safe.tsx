import { For } from 'solid-js'
import { numbersOf } from '../lib/facts'
import { pen } from '../lib/theme'
import { safety } from '../state'

export function NumberLine(p: { iso: string; label?: string; whole?: boolean }) {
  const words = () => (safety() ? numbersOf(safety()!.countries[p.iso]) || 'no number published' : '…')
  return (
    <span class="row" style={{ gap: '6px', 'align-items': p.whole ? 'baseline' : undefined }} title={words()}>
      <span class="dim">{p.label ?? 'SOS'}</span><span classList={{ cut: !p.whole }}>{words()}</span>
    </span>
  )
}

/** A level from 1 to 4 as a row of four steps. */
export const Steps = (p: { level: number }) => (
  <span class="steps" aria-label={`Level ${p.level} of 4`}><For each={[1, 2, 3, 4]}>{(i) => <i style={{ background: i <= p.level ? pen.advice[p.level] : undefined }} />}</For></span>
)
