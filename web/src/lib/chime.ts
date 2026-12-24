import { createSignal } from 'solid-js'
import { onNotice } from '../state'

const KEY = 'gios.sound'
const [sound, keep] = createSignal(localStorage.getItem(KEY) === 'on')
export { sound }

let audio: AudioContext | undefined
let last = 0

/** Two rising notes, made on the spot, so there is no sound file to load. */
export function chime() {
  audio ??= new AudioContext()
  void audio.resume()
  for (const [wait, pitch] of [[0, 784], [0.17, 1047]]) {
    const at = audio.currentTime + 0.03 + wait
    const tone = audio.createOscillator(), loud = audio.createGain()
    tone.frequency.value = pitch
    loud.gain.setValueAtTime(0.0001, at)
    loud.gain.exponentialRampToValueAtTime(0.14, at + 0.015)
    loud.gain.exponentialRampToValueAtTime(0.0001, at + 0.55)
    tone.connect(loud).connect(audio.destination)
    tone.start(at)
    tone.stop(at + 0.6)
  }
}
export function setSound(on: boolean) {
  localStorage.setItem(KEY, on ? 'on' : 'off')
  keep(on)
  if (on) chime() // so it is clear what to listen for
}

// Only for warnings, and once per burst.
onNotice((n) => {
  if (!sound() || n.ev.level < 3 || Date.now() - last < 15000) return
  last = Date.now()
  chime()
})
