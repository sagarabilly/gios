/** Prices in small, wherever they are shown. */
import { batch, Show } from 'solid-js'
import type { Quote } from '../lib/types'
import { quote, setMarketView, setMoney, setQuote } from '../lib/chosen'
import { amount, change, dollar, heat, price, purse, quotes, wayOf } from '../lib/market'
import { setPage } from '../state'
import { Live } from './bits'
import { Spark } from './chart'

/** A change with an arrow, so that it can be told without its colour. */
export const Move = (p: { v?: number | null; digits?: number }) => <span class={p.v == null ? 'dim' : ''}>{p.v != null && Math.abs(p.v) >= 0.005 ? <i class="way">{p.v > 0 ? '▲' : '▼'}</i> : ''}{change(p.v, p.digits)}</span>

/** Opens one price on its page. */
export const openQuote = (id: string) => { setQuote(id); setMarketView('prices'); setPage('markets') }

/** How large a day's change has to be to take the full colour. */
const FULL: Record<Quote['group'], number> = { index: 1.5, share: 3, material: 2, fx: 0.8, coin: 5 }

export function Cell(p: { q: Quote; onPick?: () => void }) {
  const moved = () => p.q.d ?? p.q.w
  return (
    <button class="cell" classList={{ thin: p.q.thin || p.q.shut }} aria-pressed={p.onPick ? undefined : quote() === p.q.id} style={{ '--heat': heat(p.q.d, FULL[p.q.group]) }} title={`${p.q.name}, ${p.q.what}${p.q.shut ? '. Its market is closed now' : p.q.thin ? '. Hardly traded now' : ''}`} onClick={() => (p.onPick ? p.onPick() : setQuote(p.q.id))}>
      <span class="cut">{p.q.name}</span>
      <b>{p.q.group === 'fx' || !p.q.unit ? '' : <small>{p.q.unit}</small>}<Live v={price(p.q)} /></b>
      <small>{moved() === undefined ? (p.q.shut ? 'closed' : '–') : <><Move v={moved()} />{p.q.d == null ? ' week' : ''}</>}</small>
      <Show when={p.q.live}><i class="beat" classList={{ up: wayOf(p.q.id) === 1, down: wayOf(p.q.id) === -1 }} /></Show>
    </button>
  )
}

/** The money of a country that nobody trades live in public, by the list that comes every few minutes. */
export function MoneyGauge(p: { iso: string }) {
  const m = () => purse()?.[p.iso]
  const month = () => (m()?.month ? (m()!.rate / m()!.month! - 1) * 100 : null)
  return (
    <button class="gauge" onClick={() => batch(() => { setMoney(m()?.code ?? null); setMarketView('money'); setPage('markets') })} title={`${m()?.name} for one US dollar. Up means that the dollar costs more than a month ago`}>
      <span>USD/{m()?.code}</span>
      <b><Live v={dollar(p.iso) ? amount(dollar(p.iso)!) : '–'} /></b>
      <span class="pulse"><Move v={month()} digits={1} /> 30 d</span>
    </button>
  )
}

/** A price among the instruments along the bottom, with its past week. */
export function PriceGauge(p: { id: string; name: string; spare?: boolean }) {
  const q = () => quotes[p.id] as Quote | undefined
  return (
    <button class="gauge" classList={{ spare: p.spare }} onClick={() => openQuote(p.id)} title={q() ? `${q()!.name}, ${q()!.what}${q()!.shut ? '. Its market is closed now' : ''}. The line shows 7 days` : 'No price yet'}>
      <span>{q()?.name ?? p.name}</span>
      <b><Live v={q() ? price(q()!) : '–'} /></b>
      <span class="pulse"><Spark pts={(q()?.s ?? []).map((v, i): [number, number] => [i, v])} width={38} height={11} />{q()?.d != null ? <Move v={q()!.d} digits={1} /> : q()?.shut ? 'closed' : ''}</span>
    </button>
  )
}
