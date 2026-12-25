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
let line: AbortController | undefined // the connection the player is fed from

function open(): HTMLAudioElement {
  if (audio) return audio
  audio = new Audio()
  audio.preload = 'none'
  audio.volume = settings.volume
  audio.addEventListener('playing', () => (clearTimeout(patience), setTuned('playing')))
  audio.addEventListener('waiting', () => tuned() === 'playing' && (setTuned('loading'), allow()))
  audio.addEventListener('ended', () => fail('The station ended the stream.'))
  audio.addEventListener('error', () => {
    if (!audio!.getAttribute('src')) return // switched off on purpose
    fail(audio!.error?.code === 4 ? 'The station did not answer, or sends a format this browser cannot play.' : 'The stream broke off.')
  })
  return audio
}
function fail(why: string) {
  if (tuned() === 'off' || tuned() === 'failed') return
  setTrouble(why)
  setTuned('failed')
  release()
}
/** Gives the station time to be heard. One that sends pieces needs several of them first. */
function allow() {
  const s = station()?.hls ? 40 : 25
  clearTimeout(patience)
  patience = setTimeout(() => tuned() === 'loading' && fail(`Nothing has come from the station for ${s} seconds.`), s * 1000)
}
/** Lets go of the stream entirely, so nothing is downloaded while it is off. */
function release() {
  clearTimeout(patience)
  line?.abort()
  if (!audio?.getAttribute('src')) return
  audio.pause()
  audio.removeAttribute('src')
  audio.load()
}
function begin(a: HTMLAudioElement) {
  a.play().catch((e: DOMException) => {
    if (e.name === 'NotAllowedError') fail('The browser blocked the sound. Press play once more.')
    else if (e.name === 'NotSupportedError') fail('The station did not answer, or sends a format this browser cannot play.')
  })
}

const once = (t: EventTarget, name: string) => new Promise<void>((ok) => t.addEventListener(name, () => ok(), { once: true }))
const PIECES: Record<string, string> = { 'audio/mpeg': 'audio/mpeg', 'audio/mp3': 'audio/mpeg', 'audio/aac': 'audio/aac', 'audio/aacp': 'audio/aac' }

/**
 * Hands the stream to the player piece by piece. Left to open an endless MP3
 * by itself, Edge stays silent until a whole megabyte has come in, and at the
 * pace of a live station that takes a minute or two.
 */
async function feed(a: HTMLAudioElement, address: string) {
  const own = (line = new AbortController()), off = () => own.signal.aborted
  try {
    const r = await fetch(address, { signal: own.signal })
    if (!r.ok) return fail('The station does not answer.')
    const kind = PIECES[(r.headers.get('Content-Type') ?? '').split(';')[0].trim()]
    if (!kind || !MediaSource.isTypeSupported(kind)) {
      own.abort()
      a.src = address // any other format the browser opens by itself
      return begin(a)
    }
    const m = new MediaSource(), url = URL.createObjectURL(m), opened = once(m, 'sourceopen')
    a.src = url
    begin(a)
    await opened
    URL.revokeObjectURL(url)
    const b = m.addSourceBuffer(kind), body = r.body!.getReader()
    const ahead = () => (b.buffered.length ? b.buffered.end(b.buffered.length - 1) - a.currentTime : 0)
    for (;;) {
      const { value, done } = await body.read()
      if (off()) return
      if (done) break
      b.appendBuffer(value)
      await once(b, 'updateend')
      if (b.buffered.length && a.currentTime - b.buffered.start(0) > 90) {
        b.remove(0, a.currentTime - 30) // what has been heard is let go
        await once(b, 'updateend')
      }
      while (!off() && ahead() > 45) await new Promise((ok) => setTimeout(ok, 500))
      if (off()) return
    }
    m.endOfStream()
  } catch {
    if (!off()) fail('The stream broke off.')
  }
}

export function play(s: Station) {
  const a = open()
  release() // the station before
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
  const address = `/api/radio/play/${encodeURIComponent(s.id)}${s.iso3 ? `?c=${s.iso3}` : ''}`
  allow()
  if (s.hls || !('MediaSource' in window)) {
    a.src = address
    begin(a)
  } else void feed(a, address)
}
export function stop() {
  setTuned('off')
  release()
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
