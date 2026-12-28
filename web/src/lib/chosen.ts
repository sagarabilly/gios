/** What the panels are looking at, set by themselves, by the globe or by the search. */
import { batch, createSignal } from 'solid-js'

/** The airport whose report is open, by its four-letter code. */
export const [port, setPort] = createSignal<string | null>(null)

export type MarketView = 'prices' | 'hours' | 'money' | 'lands' | 'world'
export const [marketView, setMarketView] = createSignal<MarketView>('prices')
export const [quote, setQuote] = createSignal('SPY')
/** An exchange, by its code. */
export const [exchange, setExchange] = createSignal<string | null>(null)
/** A currency, by its three letters. */
export const [money, setMoney] = createSignal<string | null>(null)

export type SeaView = 'ships' | 'ports' | 'straits' | 'land'
export const [seaView, setSeaView] = createSignal<SeaView>('ships')
/** A ship by its radio number, a port and a strait by the number PortWatch gives them. */
export const [ship, setShip] = createSignal<number | null>(null)
export const [harbour, setHarbour] = createSignal<string | null>(null)
export const [strait, setStrait] = createSignal<string | null>(null)

export type AirView = 'air' | 'board' | 'busy' | 'special'
export const [airView, setAirView] = createSignal<AirView>('air')
/** The flight number that was asked for. */
export const [flightNo, setFlightNo] = createSignal('')
/** How often a flight was looked up, since the same one can be asked for again. */
export const [flightAsks, setFlightAsks] = createSignal(0)
export const lookUp = (n: string) => batch(() => (setFlightNo(n), setFlightAsks((x) => x + 1)))
/** An aircraft, by the number its radio sends, and the airport whose arrivals and departures are shown. */
export const [plane, setPlane] = createSignal<string | null>(null)
export const [boardAt, setBoardAt] = createSignal<string | null>(null)

/** A power grid. */
export const [grid, setGrid] = createSignal<string | null>(null)

/** A kind of food, a kind of goods by its customs number, a group of works, one works and one place of World Heritage. */
export const [crop, setCrop] = createSignal('rice')
export const [good, setGood] = createSignal<string | null>(null)
export const [trade, setTrade] = createSignal<number | null>(null)
export const [chosenPlant, setChosenPlant] = createSignal<number | null>(null)
export const [chosenSite, setChosenSite] = createSignal<number | null>(null)
