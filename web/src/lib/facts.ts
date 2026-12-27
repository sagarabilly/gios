import type { Advice, Numbers } from './types'
import { num, short, signed } from './fmt'

/** The World Bank figures GIOS keeps for every country: name, how to write one, and what it says in full. */
export interface Fact { key: string; name: string; show: (v: number) => string; about: string }
const pct = (v: number) => `${num(v, v < 10 ? 1 : 0)}%`
const f = (key: string, name: string, show: (v: number) => string, about: string): Fact => ({ key, name, show, about })

export const PEOPLE = [
  f('growth', 'Growth a year', (v) => `${signed(v, 2)}%`, 'Population growth in the latest year'),
  f('density', 'People per km²', (v) => num(v), 'People per square kilometre of land'),
  f('urban', 'In cities', pct, 'Share of people living in towns and cities'),
  f('births', 'Births per 1,000', (v) => num(v, 1), 'Births a year per 1,000 people'),
  f('deaths', 'Deaths per 1,000', (v) => num(v, 1), 'Deaths a year per 1,000 people'),
  f('fertility', 'Births per woman', (v) => num(v, 2), 'Children a woman has at current rates'),
  f('life', 'Life expectancy', (v) => num(v, 1), 'Years a newborn can expect to live'),
  f('infantMortality', 'Infant deaths ‰', (v) => num(v, 1), 'Deaths before the first birthday per 1,000 births'),
  f('migration', 'Net migration', (v) => (v > 0 ? '+' : '') + short(v), 'People arriving minus people leaving, a year'),
]
export const ECONOMY = [
  f('gdp', 'GDP, US$', short, 'Economic output in current US dollars'),
  f('gdpPerCapita', 'GDP per person', short, 'Output per person in current US dollars'),
  f('gdpGrowth', 'GDP growth', (v) => `${signed(v, 1)}%`, 'Growth of output in the latest year'),
  f('inflation', 'Inflation', pct, 'Rise of consumer prices in the latest year'),
  f('unemployment', 'Unemployment', pct, 'Share of the labour force without work, modelled by the ILO'),
  f('poverty', 'On under $3 a day', pct, 'Share of people below the international poverty line'),
  f('gini', 'Inequality, Gini', (v) => num(v, 1), 'Inequality of income: 0 is equal, 100 is one person having everything'),
  f('military', 'Military, of GDP', pct, 'Military spending as a share of output'),
  f('co2', 'CO₂ per person, t', (v) => num(v, 1), 'Tonnes of carbon dioxide per person a year'),
]
export const SERVICES = [
  f('electricity', 'Have electricity', pct, 'Share of people with electricity'),
  f('internet', 'Internet users', pct, 'Share of people using the internet'),
  f('mobiles', 'Mobile lines', (v) => num(v), 'Mobile subscriptions per 100 people'),
  f('water', 'Basic water', pct, 'Share of people with at least basic drinking water'),
  f('sanitation', 'Basic sanitation', pct, 'Share of people with at least basic sanitation'),
  f('literacy', 'Can read', pct, 'Adults who can read and write'),
  f('health', 'Health, of GDP', pct, 'Health spending as a share of output'),
  f('doctors', 'Doctors ‰', (v) => num(v, 1), 'Physicians per 1,000 people'),
  f('beds', 'Hospital beds ‰', (v) => num(v, 1), 'Hospital beds per 1,000 people'),
  f('homicide', 'Homicides', (v) => num(v, 1), 'Intentional killings a year per 100,000 people'),
  f('renewable', 'Renewable energy', pct, 'Renewables as a share of all energy used'),
  f('forest', 'Forest cover', pct, 'Share of the land under forest'),
]
export const FACTS: Fact[] = [f('pop', 'Population', short, 'People, latest official count'), ...PEOPLE, ...ECONOMY, ...SERVICES, f('pm25', 'PM2.5, yearly mean', (v) => num(v), 'Fine dust in the air, µg/m³, averaged over the year and the people')]
export const factOf = (key: string) => FACTS.find((x) => x.key === key)

/** What a US travel advice level means, in the words of the State Department. */
export const ADVICE = ['', 'Normal precautions', 'Increased caution', 'Reconsider travel', 'Do not travel'] as const
/** What the United States tell about a place, where they tell anything. */
export const fromUS = (a: Advice | undefined) => (a?.level && a.t ? { ...a, level: a.level, t: a.t } : undefined)
/** Where a fire burns: "40 km N of Tamale, Ghana", without the country where a list says it already. */
export function fireAt(title: string, known = ''): string {
  const t = title.replace(/^(Fire cluster|Wildfire)(,| in)? /, '')
  return known && t.endsWith(`, ${known}`) ? t.slice(0, -known.length - 2) : t
}
export const adviceLevel = (l?: number) => (l === 4 ? 3 : l === 3 ? 2 : l === 2 ? 1 : 0)

/** GOV.UK's codes for its strongest warnings. */
export const UK_ALERTS: Record<string, string> = {
  avoid_all_travel_to_whole_country: 'Advises against all travel', avoid_all_but_essential_travel_to_whole_country: 'Advises against all but essential travel',
  avoid_all_travel_to_parts: 'Advises against all travel to parts', avoid_all_but_essential_travel_to_parts: 'Advises against all but essential travel to parts',
}

/** The services on one line, as briefly as the numbers allow: "Police 110, ambulance and fire 119". */
export function numbersOf(n: Numbers | undefined): string {
  if (!n) return ''
  const by = new Map<string, string[]>()
  for (const k of ['police', 'ambulance', 'fire'] as const) {
    const v = n.core[k]?.[0]?.n
    if (v) by.set(v, [...(by.get(v) ?? []), k])
  }
  const any = n.core.any?.[0]?.n
  const rest = [...by].filter(([v]) => v !== any).map(([v, l]) => `${l.length > 2 ? `${l.slice(0, -1).join(', ')} and ${l.at(-1)}` : l.join(' and ')} ${v}`)
  const all = [any && `any emergency ${any}`, ...rest].filter(Boolean).join(', ')
  return all && all[0].toUpperCase() + all.slice(1)
}
/** The same where there is hardly any room: "112, police 110" or "police 110, medical 119". */
export function briefly(n: Numbers | undefined): string {
  const [any, police, medical] = (['any', 'police', 'ambulance'] as const).map((k) => n?.core[k]?.[0]?.n)
  if (any) return any + (police && police !== any ? `, police ${police}` : '')
  if (police && police === medical) return police
  return [police && `police ${police}`, medical && `medical ${medical}`].filter(Boolean).join(', ')
}
