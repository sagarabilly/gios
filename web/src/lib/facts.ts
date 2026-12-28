import type { Advice, Numbers } from './types'
import { num, short, signed } from './fmt'

/** The figures GIOS keeps for every country: name, how to write one, what it says in full, and who measures it if not the World Bank. */
export interface Fact { key: string; name: string; show: (v: number) => string; about: string; by?: string }
const pct = (v: number) => `${num(v, v < 10 ? 1 : 0)}%`
const f = (key: string, name: string, show: (v: number) => string, about: string, by?: string): Fact => ({ key, name, show, about, by })
const one = (v: number) => num(v, 1), two = (v: number) => num(v, 2), kg = (v: number) => `${num(v, v < 10 ? 1 : 0)} kg`, litres = (v: number) => (v < 0.05 ? '<0.1 l' : `${num(v, 1)} l`)
const FAO = 'FAO, by way of Our World in Data', WHO = 'WHO, by way of Our World in Data', PEW = 'Pew Research Center, by way of Our World in Data', IVS = 'Integrated Values Surveys, by way of Our World in Data', UNDP = 'UNDP, by way of Our World in Data', VDEM = 'V-Dem, by way of Our World in Data'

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
export const FOOD = [
  f('hunger', 'Go hungry', pct, 'Share of people who do not get enough to eat, estimated by the FAO. 2.5% stands for “less than 2.5%”'),
  f('unsure', 'Unsure of their food', pct, 'Share of people who at times cannot afford enough or healthy food, moderately or severely, by the count of the FAO'),
  f('calories', 'Calories a day', (v) => num(v), 'Food on sale for each person and day, in kilocalories', FAO),
  f('protein', 'Protein a day', (v) => `${num(v)} g`, 'Protein in the food on sale for each person and day', FAO),
  f('meat', 'Meat a year', kg, 'Meat on sale for each person and year', FAO),
  f('fish', 'Fish a year', kg, 'Fish and seafood on sale for each person and year', FAO),
  f('vegetables', 'Vegetables a year', kg, 'Vegetables on sale for each person and year', FAO),
  f('fruit', 'Fruit a year', kg, 'Fruit on sale for each person and year', FAO),
  f('milk', 'Milk a year', kg, 'Milk and what is made of it, without butter, for each person and year', FAO),
  f('foodShare', 'Spent on food', pct, 'Share of all spending of households that goes to food eaten at home', 'US Department of Agriculture, by way of Our World in Data'),
  f('farming', 'Farming, of GDP', pct, 'Farming, forests and fishing as a share of output'),
  f('farmers', 'Work in farming', pct, 'Share of all workers who work in farming, modelled by the ILO'),
  f('arable', 'Land under the plough', pct, 'Share of the land that is ploughed'),
  f('yield', 'Cereals per hectare', (v) => `${num(v / 1000, 1)} t`, 'Tonnes of cereals harvested from each hectare'),
  f('fertiliser', 'Fertiliser per hectare', (v) => `${num(v)} kg`, 'Fertiliser used on each hectare of ploughed land'),
  f('foodIn', 'Food, of imports', pct, 'Food as a share of all goods bought abroad'),
  f('foodOut', 'Food, of exports', pct, 'Food as a share of all goods sold abroad'),
]
export const WORK = [
  f('making', 'Manufacturing, of GDP', pct, 'Manufacturing as a share of output'),
  f('madeValue', 'Manufacturing, US$', short, 'What manufacturing adds to output in a year, in US dollars'),
  f('workers', 'Work in industry', pct, 'Share of all workers who work in industry and building, modelled by the ILO'),
  f('hours', 'Hours at work a year', (v) => num(v), 'Hours an average worker works in a year', 'Penn World Table, by way of Our World in Data'),
  f('madeOut', 'Made goods, of exports', pct, 'Manufactured goods as a share of all goods sold abroad'),
  f('highTech', 'High-tech exports, US$', short, 'Exports of high technology such as computers, medicines and aircraft'),
]
export const TRADE = [
  f('openness', 'Trade, of GDP', pct, 'Goods and services sold and bought abroad as a share of output'),
  f('logistics', 'Logistics, 1 to 5', two, 'How well goods move through the country, judged by freight companies'),
  ...WORK.slice(4),
]
export const HABITS = [
  f('happy', 'Content with life, 0 to 10', one, 'How people rate their own life when 10 is the best they can imagine', 'World Happiness Report, by way of Our World in Data'),
  f('trust', 'Trust most people', pct, 'Share of people who say that most people can be trusted', IVS),
  WORK[3], FOOD[9],
  f('alcohol', 'Alcohol a year', litres, 'Litres of pure alcohol drunk a year by each person over 15, with an estimate of what is not recorded'),
  f('beer', 'Alcohol, as beer', litres, 'Pure alcohol sold as beer for each person over 15 in a year', WHO),
  f('spirits', 'Alcohol, as spirits', litres, 'Pure alcohol sold as spirits for each person over 15 in a year', WHO),
  f('smoking', 'Smoke or use tobacco', pct, 'Share of adults who use tobacco'),
  FOOD[4], FOOD[5], FOOD[6],
  f('brides', 'Women marry at', one, 'Average age of women at their first marriage'),
  f('school', 'Years at school', one, 'Years a child who starts school now can expect to stay in education', UNDP),
  f('tourists', 'Visitors from abroad', short, 'Tourists from abroad who stay at least a night, a year', 'UN Tourism, by way of Our World in Data'),
]
export const HEALTH = [
  f('obesity', 'Very overweight', pct, 'Share of adults with a body mass index of 30 or more', WHO),
  f('overweight', 'Overweight', pct, 'Share of adults with a body mass index of 25 or more'),
  f('diabetes', 'Diabetes', pct, 'Share of people aged 20 to 79 with diabetes'),
  f('chronic', 'Die early of illness', pct, 'Chance to die between 30 and 70 of cancer, diabetes or an illness of the heart or lungs'),
  f('suicide', 'Suicides per 100,000', one, 'Deaths by suicide a year per 100,000 people'),
  f('traffic', 'Road deaths per 100,000', one, 'Deaths on the road a year per 100,000 people'),
  f('maternal', 'Mothers lost per 100,000', (v) => num(v), 'Deaths of mothers per 100,000 births, modelled by the UN'),
  f('teens', 'Births to teenagers ‰', one, 'Births a year per 1,000 women aged 15 to 19'),
  f('measles', 'Vaccinated, measles', pct, 'Share of children between one and two years vaccinated against measles'),
]
export const BELIEFS = [
  f('devout', 'Religion very important', pct, 'Share of people who say that religion is very important in their life', IVS),
  f('worship', 'Attend services monthly', pct, 'Share of people who go to religious services at least once a month', IVS),
  f('christians', 'Christians', pct, 'Share of people who are Christians', PEW), f('muslims', 'Muslims', pct, 'Share of people who are Muslims', PEW), f('hindus', 'Hindus', pct, 'Share of people who are Hindus', PEW),
  f('buddhists', 'Buddhists', pct, 'Share of people who are Buddhists', PEW), f('jews', 'Jews', pct, 'Share of people who are Jews', PEW), f('otherFaiths', 'Other religions', pct, 'Share of people of any other religion', PEW), f('noFaith', 'No religion', pct, 'Share of people without a religion', PEW),
]
export const GOVERNMENT = [
  f('libdem', 'Liberal democracy, 0 to 1', two, 'How free and fair elections are and how well law, courts and parliament protect citizens and check the government', VDEM),
  f('corruption', 'Clean government, 0 to 100', (v) => num(v), 'How free of corruption the public sector seems to experts and business people: 100 is very clean', 'Transparency International, by way of Our World in Data'),
  f('turnout', 'Voted last time', pct, 'Share of registered voters who voted in the latest national election', VDEM),
  f('womenSeats', 'Women in parliament', pct, 'Share of the seats held by women'),
  f('hdi', 'Human development, 0 to 1', two, 'Long life, education and income in one number', UNDP),
]
/** Everything that can be compared, by subject. */
export const GROUPS: readonly (readonly [string, readonly Fact[]])[] = [
  ['People', [f('pop', 'Population', short, 'People, latest official count'), ...PEOPLE]], ['Economy', ECONOMY], ['Industry and trade', [...WORK, ...TRADE.slice(0, 2)]], ['Government', GOVERNMENT],
  ['Habits and outlook', HABITS.filter((x) => !WORK.includes(x) && !FOOD.includes(x))], ['Health', HEALTH], ['Beliefs', BELIEFS], ['Food and farming', FOOD],
  ['Services and land', [...SERVICES, f('pm25', 'PM2.5, yearly mean', (v) => num(v), 'Fine dust in the air, µg/m³, averaged over the year and the people')]],
]
export const FACTS: Fact[] = GROUPS.flatMap(([, l]) => l)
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
