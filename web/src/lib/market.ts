/** Prices as they move, whose exchange is open, and what money is worth. */
import { batch, createEffect, createMemo, createRoot, createSignal, on, untrack } from 'solid-js'
import { createStore, reconcile } from 'solid-js/store'
import { beat, data, now, onTick, theatre } from '../state'
import { num, span } from './fmt'
import { homeIso } from './home'
import { pen } from './theme'
import type { Exchange, Money, Quote, Rates } from './types'

export const GROUPS = [
  ['index', 'Whole markets', 'Funds that follow the shares of a country'],
  ['share', 'Companies', 'Shares as tokens that follow the real price'],
  ['material', 'Raw materials', ''],
  ['fx', 'Currency pairs', ''],
  ['coin', 'Digital coins', ''],
] as const

const [quotes, setQuotes] = createStore<Record<string, Quote>>({})
const [order, setOrder] = createSignal<string[]>([])
/** Which way each price went with its latest change: 1 up, -1 down. */
const [ways, setWays] = createStore<Record<string, 1 | -1 | undefined>>({})
export { quotes }
export const wayOf = (id: string) => ways[id]
export const quoteIds = (group?: Quote['group']) => order().filter((id) => !group || quotes[id]?.group === group)

createRoot(() => {
  const list = data<Quote[]>('quotes')
  createEffect(on(list, (l) => {
    if (!l) return
    batch(() => {
      for (const q of l) {
        const old = quotes[q.id]
        // The list is made now and then, and a tick may have come after it.
        const q1 = old && old.t > q.t ? { ...q, p: old.p, d: old.d, t: old.t } : q
        if (old && old.p !== q1.p) setWays(q.id, q1.p > old.p ? 1 : -1)
        setQuotes(q.id, reconcile(q1))
      }
      setOrder(l.map((q) => q.id))
    })
  }))
  onTick((m) => batch(() => {
    for (const [id, p, d] of m.q) {
      const old = quotes[id]
      if (!old || old.p === p) continue
      setWays(id, p > old.p ? 1 : -1)
      setQuotes(id, { p, d: d ?? undefined, t: m.t })
    }
  }))
})

/** A price as people write it: 344.04, 18,519 or 0.7998. */
export const price = (q: Pick<Quote, 'p' | 'dp'>, p = q.p) => num(p, p >= 10000 ? Math.min(q.dp, 1) : q.dp)
/** A change in percent, with a real minus sign, or a dash if nobody measured it. */
export const change = (v: number | null | undefined, digits = 2) =>
  v == null || !Number.isFinite(v) ? '–' : Math.abs(v) < 0.5 * 10 ** -digits ? `${(0).toFixed(digits)}%` : `${v > 0 ? '+' : '−'}${num(Math.abs(v), digits)}%`

/** The colour of a change. Blue is up and brown is down, since green and red mean safe and dangerous everywhere else here. */
export function heat(v: number | null | undefined, full = 3): string {
  if (v == null || Math.abs(v) < full * 0.02) return 'var(--deep)'
  const a = pen.around, k = Math.abs(v) / full
  return v < 0 ? (k > 0.66 ? a[0] : k > 0.25 ? a[1] : a[2]) : k > 0.66 ? a[5] : k > 0.25 ? a[4] : a[3]
}

// ---------------------------------------------------------------- exchanges

export interface Hours { open: boolean; until: number | null }
/** Whether an exchange is trading at t, and when that changes. */
export function trading(x: Pick<Exchange, 'open'>, t: number): Hours {
  const l = x.open ?? []
  const at = l.find(([a, b]) => a <= t && t < b)
  const next = l.find(([a]) => a > t)
  return { open: !!at, until: at ? at[1] : (next?.[0] ?? null) }
}
/** "closes in 3 h" or "opens in 14 h". */
export function bell(x: Pick<Exchange, 'open'>, t: number): string {
  const h = trading(x, t)
  if (h.until === null) return h.open ? 'open' : 'closed'
  // A pause at noon is not the end of the day.
  const again = h.open && (x.open ?? []).some(([a]) => a > h.until! && a - h.until! < 3 * 3600)
  return h.open ? `${again ? 'pauses' : 'closes'} in ${span(h.until - t)}` : `opens in ${span(h.until - t)}`
}
export const exchanges = createRoot(() => data<Exchange[]>('exchanges'))
/** The exchange of each country, by its three letters. */
export const exchangeOf = createRoot(() => createMemo(() => new Map((exchanges() ?? []).map((x) => [x.iso3, x]))))
export const openNow = createRoot(() =>
  createMemo<Exchange[]>(() => { const t = now(); return (exchanges() ?? []).filter((x) => trading(x, t).open) }, [], { equals: (a, b) => a.length === b.length && a.every((x, i) => x.code === b[i].code) }),
)

// -------------------------------------------------------------------- money

/** What a dollar buys in every country, once a day. */
export const purse = createRoot(() => data<Record<string, Money>>('fx'))
/** The pair that tells what a country's money is worth, if somebody trades it live. */
export function pairOf(iso?: string | null): string | undefined {
  const c = iso ? purse()?.[iso]?.code : undefined
  return c ? [`USD${c}`, `${c}USD`].find((id) => quotes[id]) : undefined
}
const several = data<Rates>('fxnow')
/** Units of a currency for one US dollar by the newer of two lists: the one that comes every few minutes, and the reference rates of the day. */
export function newest(m: Money | undefined): number | undefined {
  const l = several()
  return m && l && l.t >= Date.parse(m.date) / 1000 ? (l.rates[m.code] ?? m.rate) : m?.rate
}
/** Units of a country's money for one US dollar, as fresh as there is. */
export function dollar(iso: string): number | undefined {
  const id = pairOf(iso), q = id ? quotes[id] : undefined
  return q ? (id!.startsWith('USD') ? q.p : 1 / q.p) : newest(purse()?.[iso])
}
/** The country whose money matters to the reader: the open one, or else home. All others are measured in US dollars. */
export const ownLand = createRoot(() => createMemo(() => [theatre(), homeIso()].find((iso) => iso && (purse()?.[iso]?.code ?? 'USD') !== 'USD') ?? null))
const told = data<Quote[]>('quotes')
/** How old the newest price is, once none has come for half an hour. Some of them trade day and night. */
export const priceAge = createRoot(() => createMemo(() => {
  const t = beat(), last = Math.max(0, ...(told() ?? []).map((q) => q.t), ...untrack(() => quoteIds().map((id) => quotes[id]?.t ?? 0)))
  return last && t - last > 1800 ? span(t - last) : ''
}))
/** The prices that are always in view. */
export const leading = createRoot(() => createMemo(() => [...new Set(['SPY', 'QQQ', 'NVDA', 'GOLD', 'BRENT', 'BTC', 'EURUSD', pairOf(ownLand()) ?? 'USDJPY', 'USDJPY'])].filter((id) => quoteIds().includes(id)).slice(0, 8), [] as string[], { equals: (a, b) => a.join() === b.join() }))

/**
 * How much a currency gained against the dollar, in percent. The rate counts
 * units for one dollar, so a higher rate is a weaker currency.
 */
export const gained = (m: Pick<Money, 'rate'> | undefined, then: number | undefined) => (m && then && m.rate ? (then / m.rate - 1) * 100 : null)
/** An amount of money with as many digits as make sense for its size. */
export const amount = (v: number) => num(v, v >= 1000 ? 0 : v >= 10 ? 2 : v >= 0.1 ? 3 : 5)
