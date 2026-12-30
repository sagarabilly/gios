/** The air of a city by the model, and the doubt that an airport casts on it. */
import { airInk, aqi, aqiBand, num } from './fmt'
import type { CityNow, N } from './types'

type Maybe = CityNow | null | undefined
/** Whether an airport sees too far for air as bad as the model says. */
export const doubted = (n: Maybe) => !!n?.doubt && (n.aqi ?? 0) > 150
/** The index of a city if it can be believed. */
export const sureAir = (n: Maybe): N => (doubted(n) ? null : (n?.aqi ?? null))
export const airText = (n: Maybe) => (doubted(n) ? '?' : aqi(n?.aqi))
export const airTone = (n: Maybe) => (doubted(n) ? 'dim' : airInk(n?.aqi))
export const airBand = (n: Maybe) => (doubted(n) ? 'Not certain' : aqiBand(n?.aqi).name)
/** Why the air of a city is not certain, or else the name of its band. */
export const airWords = (n: Maybe) =>
  doubted(n)
    ? `The Copernicus model says ${aqi(n!.aqi)}, but an airport ${num(n!.doubt!.far)} km away sees ${n!.doubt!.sees >= 9.5 ? '10 km or more' : `${num(n!.doubt!.sees)} km`}. Air that bad would leave ${num(n!.doubt!.most, 1)} km at best, so GIOS does not count it`
    : aqiBand(n?.aqi).name
