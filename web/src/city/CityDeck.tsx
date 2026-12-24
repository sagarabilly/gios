import { createMemo, createResource, For, Show } from 'solid-js'
import type { City, CityNow, Series } from '../lib/types'
import { aqi, aqiBand, clock, compass, num, signed, sky, span } from '../lib/fmt'
import { distance, sunAltitude } from '../lib/sphere'
import { AMBER, MAGENTA } from '../lib/theme'
import { activeAll, beat, chooseCity, chooseEvent, cityNow, countryName, get, near, now, serious } from '../state'
import { Glyph, Key } from '../ui/bits'
import { TimeChart, type Pt } from '../ui/chart'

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
  return (
    <div class="scroll" style={{ 'border-top': '1px solid var(--edge)' }}>
      <div class="pad">
        <div style={{ display: 'flex', 'align-items': 'baseline', gap: '8px' }}><h3 style={{ 'font-size': '16px', flex: 1 }}>{p.c.name}</h3><Key onPress={() => chooseCity(null)}>Close</Key></div>
        <div class="dim">{p.c.capital ? 'Capital, ' : ''}{p.c.admin && p.c.admin !== p.c.name ? `${p.c.admin}, ` : ''}{countryName(p.c.iso3)}</div>
        <div style={{ display: 'flex', gap: '16px', 'margin-top': '9px', 'align-items': 'end' }}>
          <div><div class="hero">{num(n()?.temp, 1)}°</div><div class="dim">feels {num(n()?.feels, 1)}°</div></div>
          <div style={{ flex: 1 }}>
            <div>{sky(n()?.code)}, {num(n()?.cloud)}% cloud</div>
            <div class="dim">{num(n()?.wind)} kt from {n()?.dir != null ? compass(n()!.dir!) : '–'}, {num(n()?.rh)}% humid</div>
            <Show when={n()?.temp != null && n()?.norm != null}><div class="calc">{signed(n()!.temp! - n()!.norm!, 1)}° against the past month</div></Show>
          </div>
        </div>
      </div>
      <dl class="facts">
        <div><dt>Local time</dt><dd>{clock(now(), p.c.tz)}</dd></div>
        <div><dt>Sun</dt><dd>{alt() > 0 ? 'Up' : alt() > -6 ? 'Twilight' : 'Down'} <small>{signed(alt())}°</small></dd></div>
        <div><dt>Pressure</dt><dd>{num(n()?.press)} <small>hPa</small></dd></div>
        <div><dt>Sunrise</dt><dd>{today() >= 0 ? clock(f.latest!.daily.sunrise[today()], p.c.tz) : '–'}</dd></div>
        <div><dt>Sunset</dt><dd>{today() >= 0 ? clock(f.latest!.daily.sunset[today()], p.c.tz) : '–'}</dd></div>
        <div><dt>Population</dt><dd>{num(p.c.pop / 1e6, 1)}M</dd></div>
      </dl>

      <div class="sub"><h3>Air quality</h3><span>Copernicus model</span></div>
      <div class="pad" style={{ 'padding-block': '0 6px' }}>
        <span class={`hero ${aqiBand(n()?.aqi).level ? `l${aqiBand(n()?.aqi).level}` : ''}`}>{aqi(n()?.aqi)}</span> <span class="dim">US AQI. {aqiBand(n()?.aqi).name}</span>
      </div>
      <dl class="facts" style={{ 'grid-template-columns': 'repeat(4, 1fr)' }}>
        <For each={POLLUTANTS}>{([k, name, unit]) => <div title={unit}><dt>{name}</dt><dd>{num(n()?.[k] as number | null, k === 'uv' ? 1 : 0)}</dd></div>}</For>
      </dl>

      <div class="pad" style={{ display: 'grid', gap: '10px' }}>
        <Show when={f.latest} fallback={<p class="dim">{f.error ? 'The forecast service did not answer.' : 'Loading the forecast'}</p>}>
          <TimeChart title="Temperature" unit="°C" height={92} from={now() - 12 * 3600} to={now() + 59 * 3600} split={now()} tracks={[{ name: 'Temperature', pts: col('temperature_2m'), ink: MAGENTA }]} fmt={(v) => num(v, 1)} />
          <TimeChart title="Rain" unit="mm/h" height={66} from={now() - 12 * 3600} to={now() + 59 * 3600} split={now()} min={0} tracks={[{ name: 'Rain', pts: col('precipitation'), ink: MAGENTA, area: true, step: true }]} fmt={(v) => num(v, 1)} />
          <TimeChart title="Wind" unit="kt" height={76} from={now() - 12 * 3600} to={now() + 59 * 3600} split={now()} min={0} tracks={[{ name: 'Mean', pts: col('wind_speed_10m'), ink: MAGENTA }, { name: 'Gusts', pts: col('wind_gusts_10m'), ink: '#a77fb0', dash: true }]} fmt={(v) => num(v)} />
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

      <div class="sub"><h3>Within 400 km</h3><span>{around().length || 'nothing'} active</span></div>
      <ul style={{ 'padding-bottom': '12px' }}><For each={around()}>{(e) => (
        <li><button style={{ display: 'grid', 'grid-template-columns': '16px 1fr auto', gap: '7px', width: '100%', padding: '0 10px', height: '23px', 'align-items': 'center' }} onClick={() => chooseEvent(e.id)}>
          <span class={`l${e.level}`}><Glyph kind={e.kind} size={14} /></span><span class="cut">{e.title}</span><span class="n dim">{num(distance(p.c.lat, p.c.lon, e.lat, e.lon))} km</span>
        </button></li>
      )}</For></ul>
      <p class="note pad" style={{ 'padding-top': 0 }}>Magenta values are forecasts or calculations. The forecast was made {f.latest ? 'by Open-Meteo' : ''} for the grid cell around the city centre, {span(3600)} at a time.</p>
    </div>
  )
}
