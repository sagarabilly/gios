import { createMemo, Show } from 'solid-js'
import { HABITS, HEALTH, SERVICES } from '../lib/facts'
import { outstanding } from '../lib/nations'
import { countryName, theatre } from '../state'
import { Ranks, Standings, StandOut, Title } from '../ui/nation'

/** How people live: their health, their habits and how content they are, always beside the rest of the world. */
export function Life() {
  const apart = createMemo(() => (theatre() ? outstanding(theatre()!, [...HABITS, ...HEALTH].map((f) => f.key), 10) : []))
  return (
    <>
      <Title name="Life" />
      <div class="scroll"><div class="page">
        <Show when={theatre()} fallback={
          <>
            <Ranks facts={HABITS} start="happy" rows={12} />
            <Ranks facts={HEALTH} start="obesity" rows={12} />
          </>
        }>{(iso) => (
          <>
            <section>
              <h3>What sets {countryName(iso())} apart</h3>
              <StandOut iso={iso()} rows={apart()} />
              <p class="note">Measured habits instead of hearsay: only figures in which the country lies among the highest or lowest seventh of the world. They are averages over millions of people and say nothing about any single one of them, nor why it is so.</p>
            </section>
            <Standings iso={iso()} facts={HABITS} name="Habits and outlook" />
            <Standings iso={iso()} facts={HEALTH} name="Health" />
            <Standings iso={iso()} facts={SERVICES} name="Services" />
            <p class="note">Press a figure to paint the globe by it. A year stands beside figures older than four years; surveys of attitudes are repeated only every few years.</p>
          </>
        )}</Show>
      </div></div>
    </>
  )
}
