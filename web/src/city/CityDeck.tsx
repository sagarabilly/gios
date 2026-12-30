import { createMemo, createResource, For, Show } from 'solid-js'
import type { Airports, City, CityNow, Gauge, Metar, Series } from '../lib/types'
import { airportName, nearestReport, weatherWords } from '../lib/flying'
import { ago, apart, clock, compass, lead, localDay, num, signed, sky } from '../lib/fmt'
import { airText, airTone, airWords, doubted } from '../lib/air'
import { distance, sunAltitude } from '../lib/sphere'
import { AMBER, MAGENTA } from '../lib/theme'
import { activeAll, beat, chooseCity, chooseEvent, cityNow, countryName, data, get, near, now, serious, setPage } from '../state'
import { setPort } from '../lib/chosen'
import { Tide } from '../pages/Closer'
import { Glyph, Key } from '../ui/bits'
import { TimeChart, type Pt } from '../ui/chart'
import { NumberLine } from '../ui/safe'

export interface Forecast {
  hourly: Record<'time' | 'temperature_2m' | 'precipitation' | 'precipitation_probability' | 'weather_code' | 'wind_speed_10m' | 'wind_gusts_10m' | 'wind_direction_10m' | 'pressure_msl', number[]>
  daily: Record<'time' | 'temperature_2m_max' | 'temperature_2m_min' | 'precipitation_sum' | 'sunrise' | 'sunset' | 'weather_code', number[]>
}
const POLLUTANTS: [keyof CityNow, string, string][] = [['pm25', 'PM2.5', 'µg/m³'], ['pm10', 'PM10', 'µg/m³'], ['o3', 'Ozone', 'µg/m³'], ['no2', 'NO₂', 'µg/m³'], ['so2', 'SO₂', 'µg/m³'], ['co', 'CO', 'µg/m³'], ['dust', 'Dust', 'µg/m³'], ['uv', 'UV index', '']]

/** One city: the sky, the air, the week ahead and what is happening nearby. */
export function CityDeck(p: { c: City }) {
  const n = () => cityNow(p.c.id)
  const [f] = createResource(() => p.c.id, (id) => get<Forecast>(`/api/city/${id}/forecast`))
  const [s] = createResource(() => p.c.id, (id) => get<Series>(`/api/series?names=aqi.${id}&from=${now() - 14 * 86400}&max=340`))
  const col = (k: keyof Forecast['hourly']): Pt[] => f.latest?.hourly.time.map((t, i) => [t, f.latest!.hourly[k][i]]) ?? []
  const today = () => { const d = f.latest?.daily; return d ? Math.max(0, d.time.findLastIndex((t) => t <= now())) : -1 }
  const around = createMemo(() => activeAll().filter((e) => e.kind !== 'news' && near(e, p.c)).sort(serious).slice(0, 14))
  const alt = () => sunAltitude(p.c.lat, p.c.lon, beat())
  const metar = data<Metar>('metar'), ports = data<Airports>('airports'), gauges = data<Gauge[]>('gauges')
  const real = createMemo(() => nearestReport(metar(), p.c.lat, p.c.lon, 60))
  /** The sea level at the city itself, if it lies by the sea. */
  const tide = createMemo(() => (gauges() ?? []).filter((g) => beat() - g.last < 2 * 86400).map((g) => ({ g, km: distance(p.c.lat, p.c.lon, g.lat, g.lon) })).filter((x) => x.km < 100).sort((a, b) => a.km - b.km)[0], undefined, { equals: (a, b) => a?.g.id === b?.g.id })
  return (
    <div class="scroll" style={{ 'border-top': '1px solid var(--edge)' }}>
      <div class="pad">
        <div style={{ display: 'flex', 'align-items': 'baseline', gap: '8px' }}><h3 style={{ 'font-size': '16px', flex: 1 }}>{p.c.name}</h3><Key onPress={() => chooseCity(null)}>Close</Key></div>
        <div class="dim">{p.c.capital ? 'Capital, ' : ''}{p.c.admin && p.c.admin !== p.c.name ? `${p.c.admin}, ` : ''}{countryName(p.c.iso3)}</div>
        <div style={{ display: 'flex', gap: '16px', 'margin-top': '9px', 'align-items': 'end' }}>
          <div><div class="hero calc">{num(n()?.temp, 1)}°</div><div class="dim">feels {num(n()?.feels, 1)}°</div></div>
          <div style={{ flex: 1 }}>
            <div>{sky(n()?.code)}, {num(n()?.cloud)}% cloud</div>
            <div class="dim">{num(n()?.wind)} kt from {n()?.dir != null ? compass(n()!.dir!) : '–'}, {num(n()?.rh)}% humid</div>
            <Show when={n()?.temp != null && n()?.norm != null}><div class="calc">{signed(n()!.temp! - n()!.norm!, 1)}° against the past month</div></Show>
          </div>
        </div>
      </div>
      <Show when={real()}>{(r) => {
        const m = () => metar()!, i = () => r().i
        return (
          <button class="measured" title={m().raw[i()]} onClick={() => { setPort(m().id[i()]); setPage('flying') }}>
            <span><b>{num(m().temp[i()])}°</b> measured</span><span class="cut dim">{airportName(ports(), m().id[i()])}, {num(r().km)} km away</span>
            <span class="cut dim">{[m().spd[i()] !== null && `${num(m().spd[i()])} kt${m().dir[i()] === null || !m().spd[i()] ? '' : ` from ${compass(m().dir[i()]!)}`}`, m().qnh[i()] !== null && `${num(m().qnh[i()])} hPa`, weatherWords(m().wx[i()]), `${ago(m().at[i()], now())} ago`].filter(Boolean).join(', ')}</span>
          </button>
        )
      }}</Show>
      <div class="pad" style={{ 'padding-block': '0 7px' }}><NumberLine iso={p.c.iso3} whole /></div>
      <dl class="facts">
        <div title={`Its clock is ${apart(now(), p.c.tz)}`}><dt>Clock, {localDay(now(), p.c.tz)}</dt><dd>{clock(now(), p.c.tz)}<Show when={lead(now(), p.c.tz)}>{(h) => <small> {h() > 0 ? '+' : '−'}{Math.abs(h())} h</small>}</Show></dd></div>
        <div><dt>Sun</dt><dd>{alt() > 0 ? 'Up' : alt() > -6 ? 'Twilight' : 'Down'} <small>{signed(alt())}°</small></dd></div>
        <div><dt>Pressure</dt><dd class="calc">{num(n()?.press)} <small>hPa</small></dd></div>
        <div><dt>Sunrise</dt><dd>{today() >= 0 ? clock(f.latest!.daily.sunrise[today()], p.c.tz) : '–'}</dd></div>
        <div><dt>Sunset</dt><dd>{today() >= 0 ? clock(f.latest!.daily.sunset[today()], p.c.tz) : '–'}</dd></div>
        <div><dt>Population</dt><dd>{num(p.c.pop / 1e6, 1)}M</dd></div>
      </dl>

      <div class="sub"><h3>Air quality</h3><span>Copernicus model</span></div>
      <div class="pad" style={{ 'padding-block': '0 6px' }}>
        <span class={`hero ${airTone(n())}`}>{airText(n())}</span> <span class="dim">{doubted(n()) ? '' : 'US AQI. '}{airWords(n())}</span>
      </div>
      <dl class="facts" style={{ 'grid-template-columns': 'repeat(4, 1fr)' }}>
        <For each={POLLUTANTS}>{([k, name, unit]) => <div title={unit}><dt>{name}</dt><dd class="calc">{num(n()?.[k] as number | null, k === 'uv' ? 1 : 0)}</dd></div>}</For>
      </dl>

      <div class="pad" style={{ display: 'grid', gap: '10px' }}>
        <Show when={f.latest} fallback={<p class="dim">{f.error ? 'The forecast service did not answer.' : 'Loading the forecast'}</p>}>
          <TimeChart title="Temperature" unit="°C" height={92} from={now() - 12 * 3600} to={now() + 59 * 3600} split={now()} tracks={[{ name: 'Temperature', pts: col('temperature_2m'), ink: MAGENTA }]} fmt={(v) => num(v, 1)} />
          <TimeChart title="Rain" unit="mm/h" height={66} from={now() - 12 * 3600} to={now() + 59 * 3600} split={now()} min={0} tracks={[{ name: 'Rain', pts: col('precipitation'), ink: MAGENTA, area: true, step: true }]} fmt={(v) => num(v, 1)} />
          <TimeChart title="Wind" unit="kt" height={76} from={now() - 12 * 3600} to={now() + 59 * 3600} split={now()} min={0} tracks={[{ name: 'Mean', pts: col('wind_speed_10m'), ink: MAGENTA }, { name: 'Gusts', pts: col('wind_gusts_10m'), ink: 'var(--calc-dim)', dash: true }]} fmt={(v) => num(v)} />
          <table class="rows"><thead><tr><th>Day</th><th>Sky</th><th class="n fit">Low</th><th class="n fit">High</th><th class="n fit">Rain</th></tr></thead><tbody>
            <For each={f.latest!.daily.time}>{(t, i) => (
              <tr><td>{new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', timeZone: p.c.tz }).format(t * 1000)}</td><td class="cut">{sky(f.latest!.daily.weather_code[i()])}</td>
                <td class="n fit calc">{num(f.latest!.daily.temperature_2m_min[i()])}°</td><td class="n fit calc">{num(f.latest!.daily.temperature_2m_max[i()])}°</td><td class="n fit calc">{num(f.latest!.daily.precipitation_sum[i()], 1)}</td></tr>
            )}</For>
          </tbody></table>
        </Show>
        <Show when={(s.latest?.[`aqi.${p.c.id}`]?.length ?? 0) > 10}>
          <TimeChart title="Air quality, two weeks" unit="AQI" height={88} from={now() - 14 * 86400} to={now()} min={0} tracks={[{ name: 'AQI', pts: s.latest![`aqi.${p.c.id}`], ink: MAGENTA }]} refs={[{ v: 150, label: 'unhealthy', ink: AMBER }]} />
        </Show>
      </div>

      <Show when={tide()}>{(x) => <div class="pad" style={{ 'padding-top': 0 }}><h3>Sea level, measured</h3><Tide g={x().g} note={`${num(x().km)} km away. VLIZ and UNESCO/IOC, DOI 10.14284/482`} /></div>}</Show>

      <div class="sub"><h3>Within 400 km</h3><span>{around().length || 'nothing'} active</span></div>
      <ul style={{ 'padding-bottom': '12px' }}><For each={around()}>{(e) => (
        <li><button style={{ display: 'grid', 'grid-template-columns': '16px 1fr auto', gap: '7px', width: '100%', padding: '0 10px', height: '23px', 'align-items': 'center' }} onClick={() => chooseEvent(e.id)}>
          <span class={`l${e.level}`}><Glyph kind={e.kind} size={14} /></span><span class="cut">{e.title}</span><span class="n dim">{num(distance(p.c.lat, p.c.lon, e.lat, e.lon))} km</span>
        </button></li>
      )}</For></ul>
      <p class="note pad" style={{ 'padding-top': 0 }}>Magenta values come from weather models, not from a thermometer in the street. Open-Meteo works them out for the grid cell around the city centre.</p>
    </div>
  )
}
