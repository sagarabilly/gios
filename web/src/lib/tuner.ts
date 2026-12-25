/**
 * The radio. One player for the whole window, so a station keeps playing while
 * the pages change. The sound comes through the local GIOS program, and the
 * broadcaster is contacted only once play is pressed.
 */
import { createRoot, createSignal } from 'solid-js'
import type { Station } from './types'
import { countryName, playing, settings, setSetting } from '../state'

export type Tuned = 'off' | 'loading' | 'playing' | 'failed'
const [station, setStation] = createRoot(() => createSignal<Station | null>(null))
const [tuned, setTuned] = createRoot(() => createSignal<Tuned>('off'))
const [trouble, setTrouble] = createRoot(() => createSignal(''))
export { station, tuned, trouble }

let audio: HTMLAudioElement | undefined
let ear: AnalyserNode | undefined
let desk: AudioContext | undefined
let bins: Uint8Array<ArrayBuffer> | undefined
let patience: ReturnType<typeof setTimeout> | undefined

function open(): HTMLAudioElement {
  if (audio) return audio
  audio = new Audio()
  audio.preload = 'none'
  audio.volume = settings.volume
  audio.addEventListener('playing', () => (clearTimeout(patience), setTuned('playing')))
  audio.addEventListener('waiting', () => tuned() === 'playing' && setTuned('loading'))
  audio.addEventListener('ended', () => fail('The station ended the stream.'))
  audio.addEventListener('error', () => {
    if (!audio!.getAttribute('src')) return // switched off on purpose
    fail(audio!.error?.code === 4 ? 'The station did not answer, or sends a format this browser cannot play.' : 'The stream broke off.')
  })
  return audio
}
function fail(why: string) {
  if (tuned() === 'off') return
  clearTimeout(patience)
  setTrouble(why)
  setTuned('failed')
}

export function play(s: Station) {
  const a = open()
  setStation(s)
  setTrouble('')
  setTuned('loading')
  if (s.hls && !a.canPlayType('application/vnd.apple.mpegurl')) return fail('This station sends HLS, which this browser cannot play by itself. Current versions of Edge and Chrome can.')
  // The bars beside the name are drawn from the sound itself.
  if (!desk) {
    desk = new AudioContext()
    ear = desk.createAnalyser()
    ear.fftSize = 256
    ear.smoothingTimeConstant = 0.78
    desk.createMediaElementSource(a).connect(ear).connect(desk.destination)
    bins = new Uint8Array(ear.frequencyBinCount)
  }
  void desk.resume()
  a.src = `/api/radio/play/${encodeURIComponent(s.id)}${s.iso3 ? `?c=${s.iso3}` : ''}`
  clearTimeout(patience)
  patience = setTimeout(() => tuned() === 'loading' && (a.removeAttribute('src'), a.load(), fail('The station has not answered for 25 seconds.')), 25000)
  a.play().catch((e: DOMException) => {
    if (e.name === 'NotAllowedError') fail('The browser blocked the sound. Press play once more.')
    else if (e.name === 'NotSupportedError') fail('The station did not answer, or sends a format this browser cannot play.')
  })
}
/** Lets go of the stream entirely, so nothing is downloaded while it is off. */
export function stop() {
  setTuned('off')
  clearTimeout(patience)
  if (!audio) return
  audio.pause()
  audio.removeAttribute('src')
  audio.load()
}
export const isOn = (s?: Station | null) => !!s && station()?.id === s.id && (tuned() === 'playing' || tuned() === 'loading')
export const toggle = (s: Station) => (isOn(s) ? stop() : play(s))
export function setVolume(v: number) {
  setSetting('volume', Math.max(0, Math.min(1, v)))
  if (audio) audio.volume = settings.volume
}
/** What the station says is on, if it says anything. */
export const nowOn = () => (playing().id === station()?.id ? playing().title : '')
export const where = (s: Station) => [s.place, countryName(s.iso3)].filter(Boolean).join(', ') || 'International'

/** Loudness in n bands from low to high, each 0 to 1. */
export function bands(n: number): number[] {
  if (!ear || !bins || tuned() !== 'playing') return new Array(n).fill(0)
  ear.getByteFrequencyData(bins)
  // Speech and music sit in the lower half; bands widen toward the top as hearing does.
  const top = bins.length * 0.72
  return Array.from({ length: n }, (_, i) => {
    const a = Math.floor(top ** (i / n)), b = Math.max(a + 1, Math.floor(top ** ((i + 1) / n)))
    let m = 0
    for (let k = a; k < b; k++) m = Math.max(m, bins![k])
    return m / 255
  })
}
