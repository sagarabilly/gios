/** What changes from day to day in one country: its money, its shares, its trade and its power. */
import { For, Show, type JSX } from 'solid-js'
import type { Outlook, Policy, Trade } from '../lib/types'
import { setExchange, setGrid, setMarketView, setMoney, setSeaView } from '../lib/chosen'
import { num, short, utcDay } from '../lib/fmt'
import { amount, bell, change, exchangeOf, gained, pairOf, purse, quotes, trading } from '../lib/market'
import { complete, grids, lowCarbon, size } from '../lib/power'
import { data, now, setPage } from '../state'
import { openQuote } from './quote'
import { Live } from './bits'

/** Units of a country's money for one US dollar, as fresh as there is. */
export function dollar(iso: string): number | undefined {
  const id = pairOf(iso), q = id ? quotes[id] : undefined
  return q ? (id!.startsWith('USD') ? q.p : 1 / q.p) : purse()?.[iso]?.rate
}

export function Worth(p: { iso: string }) {
  const policy = data<Record<string, Policy>>('policy')
  const outlook = data<Outlook>('outlook')
  const trade = data<Trade>('trade')
  const m = () => purse()?.[p.iso]
  const year = () => new Date(now() * 1000).getUTCFullYear()
  const seen = (k: 'growth' | 'prices' | 'jobless' | 'debt') => outlook()?.of[p.iso]?.[k]?.find((v) => v[0] === year())?.[1]
  const x = () => exchangeOf().get(p.iso)
  const t = () => trade()?.of[p.iso]
  const pct = (a: number, b: number) => (b > 0 ? change((a / b - 1) * 100, 0) : '')
  const go = (view: 'money' | 'lands' | 'hours') => () => { setMarketView(view); setPage('markets') }
  const sea = () => { setSeaView('ports'); setPage('shipping') }
  const cells = (): { k: string; v: JSX.Element; about: string; ink?: string; small?: string; go: () => void }[] => {
    const out: ReturnType<typeof cells> = []
    const rate = dollar(p.iso)
    if (rate && p.iso !== 'USA') {
      out.push({ k: 'One US dollar', v: <Live v={amount(rate)} />, small: m()?.code, about: `${m()?.name}${pairOf(p.iso) ? ', live' : `, ${m()?.date}`}`, go: () => (pairOf(p.iso) ? openQuote(pairOf(p.iso)!) : (setMoney(m()?.code ?? null), go('money')())) })
      if (m()?.year) out.push({ k: 'Its money, 1 year', v: change(gained(m(), m()!.year), 1), about: `What the money of this country buys in US dollars, against a year ago. A week: ${change(gained(m(), m()!.week), 1)}, a month: ${change(gained(m(), m()!.month), 1)}`, go: () => (setMoney(m()?.code ?? null), go('money')()) })
    }
    const r = policy()?.[p.iso]
    if (r) out.push({ k: 'Central bank', v: `${num(r.rate, 2)}%`, about: `The rate its central bank sets${r.was !== undefined ? `. ${num(r.was, 2)}% before, since ${utcDay(r.since, true)}` : ''}. Bank for International Settlements`, go: go('lands') })
    if (x()) { const h = trading(x()!, now()); out.push({ k: x()!.city, v: h.open ? 'open' : 'closed', ink: h.open ? 'good' : '', small: 'shares', about: `${x()!.name}, ${bell(x()!, now())}`, go: () => (setExchange(x()!.code), go('hours')()) }) }
    for (const [k, name, about] of [['growth', 'Growth', 'Growth of output'], ['prices', 'Prices', 'Rise of consumer prices'], ['debt', 'Public debt', 'Debt of the state, as a share of output'], ['jobless', 'Jobless', 'Share of the labour force without work']] as const) {
      const v = seen(k)
      if (v != null) out.push({ k: `${name} ${year()}`, v: k === 'growth' || k === 'prices' ? change(v, 1) : `${num(v, k === 'debt' ? 0 : 1)}%`, ink: 'calc', about: `${about}, estimate of the International Monetary Fund`, go: go('lands') })
    }
    if (t()) {
      out.push({ k: 'Ships a day', v: num(t()!.calls, t()!.calls < 10 ? 1 : 0), small: pct(t()!.calls, t()!.then.calls), about: 'Cargo ships and tankers that call at its ports, 30 days, and against the same days a year before. PortWatch, IMF', go: sea })
      out.push({ k: 'Tonnes in, a day', v: short(t()!.in), ink: 'calc', small: pct(t()!.in, t()!.then.in), about: 'Goods that arrive by sea, worked out by PortWatch from how deep the ships lie, 30 days, and against a year before', go: sea })
      out.push({ k: 'Tonnes out, a day', v: short(t()!.out), ink: 'calc', small: pct(t()!.out, t()!.then.out), about: 'Goods that leave by sea, worked out by PortWatch from how deep the ships lie, 30 days, and against a year before', go: sea })
    }
    for (const g of (grids() ?? []).filter((g) => g.iso3 === p.iso)) {
      out.push({ k: `Power${(grids() ?? []).filter((o) => o.iso3 === p.iso).length > 1 ? `, ${g.name}` : ' used now'}`, v: `${num(size(g) / 1000, size(g) < 9950 ? 1 : 0)} GW`, small: complete(g) ? `${num(lowCarbon(g))}% clean` : '', about: `${g.org}. Clean means made without coal, oil and gas`, go: () => (setGrid(g.id), setPage('power')) })
    }
    return out
  }
  return (
    <Show when={cells().length}>
      <div class="sub"><h3>Money, trade and power</h3><span>now</span></div>
      <div class="facts"><For each={cells()}>{(c) => <button title={c.about} onClick={() => c.go()}><span class="k">{c.k}</span><span class={`v ${c.ink ?? ''}`}>{c.v} <small>{c.small}</small></span></button>}</For><For each={Array.from({ length: (3 - (cells().length % 3)) % 3 })}>{() => <div />}</For></div>
    </Show>
  )
}
