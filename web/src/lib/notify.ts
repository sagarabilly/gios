import { createSignal } from 'solid-js'
import { distance } from './sphere'
import { homeCity } from './home'
import { chooseEvent, onNotice, setSetting, settings } from '../state'

/** Whether this browser can and may show notes on the desktop. */
const [allowed, setAllowed] = createSignal(typeof Notification === 'undefined' ? 'missing' : Notification.permission)
export { allowed }

export async function setNotify(on: boolean) {
  if (!on) return setSetting('notify', false)
  if (typeof Notification === 'undefined') return
  setAllowed(await Notification.requestPermission())
  setSetting('notify', allowed() === 'granted')
}

// Every warning, and near home anything from a caution up. Never while the
// window is in use, because everything is on the screen then.
let last = 0
onNotice((n) => {
  if (!settings.notify || allowed() !== 'granted' || document.hasFocus()) return
  const h = homeCity()
  const km = h && n.ev.geo ? distance(h.lat, h.lon, n.ev.lat, n.ev.lon) : Infinity
  const close = km <= settings.watch
  if (n.ev.level < 3 && !(close && (n.ev.level === 2 || (n.ev.kind === 'quake' && (n.ev.mag ?? 0) >= 4.5)))) return
  if (Date.now() - last < 4000 && !close) return // a burst says it once
  last = Date.now()
  const note = new Notification(n.ev.title, { body: [n.ev.why, close ? `${Math.round(km)} km from ${h!.name}` : ''].filter(Boolean).join('. '), tag: n.ev.id, icon: '/icon.svg' })
  note.onclick = () => (window.focus(), chooseEvent(n.ev.id), note.close())
})
