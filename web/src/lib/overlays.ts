import type { Picture } from './types'
import { isoDay } from './fmt'

/** Satellite measurements that can be laid over the globe, one at a time. */
export const OVERLAYS: { id: string; name: string; about: string }[] = [
  { id: 'sst', name: 'Sea temperature', about: 'How much warmer or colder the sea surface is than usual for the day of the year. Several satellites combined by NASA JPL (MUR).' },
  { id: 'seaice', name: 'Sea ice', about: 'Share of the sea covered by ice. NASA JPL (MUR).' },
  { id: 'rain', name: 'Rain and snow', about: 'Rain and snowfall over half an hour, about eight hours ago, the latest that is ready. NASA GPM (IMERG).' },
  { id: 'flood', name: 'Flood water', about: 'Water where there is normally none, seen over three days. Clouds hide some of it. NASA VIIRS.' },
  { id: 'haze', name: 'Haze', about: 'How much sunlight is blocked by smoke, dust and pollution in the whole column of air. NASA MODIS.' },
  { id: 'smoke', name: 'Smoke and dust', about: 'Dark particles such as smoke, desert dust and ash, even above clouds. NOAA-20 OMPS.' },
  { id: 'so2', name: 'Sulphur dioxide', about: 'Gas from volcanoes, smelters and coal, in Dobson units. NOAA-20 OMPS.' },
  { id: 'snow', name: 'Snow', about: 'Snow on the ground, where clouds allow a view. NOAA-20 VIIRS.' },
  { id: 'land', name: 'Ground heat', about: 'Temperature of the ground itself by day, which can be far above the air. NOAA-20 VIIRS.' },
  { id: 'soil', name: 'Soil moisture', about: 'Water in the top 5 cm of soil, about four days ago. NASA SMAP.' },
  { id: 'green', name: 'Plants', about: 'Greenness of plants over eight days, called NDVI. NOAA-20 VIIRS.' },
  { id: 'lights', name: 'Lights last night', about: 'Light seen at night: cities, fires, fishing boats, aurora and moonlit clouds. NOAA-20 VIIRS.' },
  { id: 'people', name: 'Where people live', about: 'People per square kilometre in 2020. Columbia University (GPW).' },
]

/** The newest picture that should exist, written the way the server asks for it. */
export function pictureDate(p: Picture | undefined, t: number): string {
  if (!p?.step) return 'default'
  const at = t - p.lag * 3600
  if (p.step === 'day') return isoDay(at)
  return new Date(Math.floor(at / 1800) * 1800e3).toISOString().slice(0, 16).replace(/[-:]/g, '')
}
