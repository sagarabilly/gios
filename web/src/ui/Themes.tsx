import { For, onCleanup, onMount, Show } from 'solid-js'
import { AUTO, mix, penOf, setTheme, theme, themeChoice, THEMES, type Pen } from '../lib/theme'

/** The deck in miniature, painted in the colours of a theme. */
function Small(p: { pen: Pen }) {
  const c = p.pen, g = c.globe
  const land = mix(g.land[0], g.land[1], 0.5)
  return (
    <svg viewBox="0 0 120 68" aria-hidden="true">
      <rect width="120" height="68" fill={g.space} />
      <circle cx="54" cy="35" r="24.500" fill="none" stroke={g.air} stroke-width="1.200" opacity="0.6" />
      <circle cx="54" cy="35" r="23" fill={mix(g.sea[0], g.sea[1], 0.55)} />
      <g fill={land} stroke={g.coast} stroke-width="0.7" stroke-linejoin="round">
        <path d="M42 17c4-2 9-3 12-2l1 4 4-2 6 2 6 6-3 3-4-1-2 4-4-1-3 3-4-4-5 1-5-4z" /><path d="M44 31l6-1 5 3 3 5-5 3-1 6-4 5-3-6-4-5z" /><path d="M65 41l5-1 4 3-3 5-6-2z" />
      </g>
      <g fill="none" stroke={g.grid} stroke-width="0.6" opacity="0.5"><ellipse cx="54" cy="35" rx="11" ry="23" /><path d="M31 35h46M35 24h38M35 46h38" /></g>
      <path d="M58 30h5v5h-5z" fill="none" stroke={c.cyan} stroke-width="1.100" />
      <rect width="120" height="8" fill={c.barA} /><path d="M0 8.400h120" stroke={c.line} stroke-width="0.8" />
      <circle cx="6" cy="4" r="2.200" fill="none" stroke={c.ink} stroke-width="0.9" /><path d="M11 4h13" stroke={c.dim} stroke-width="1.300" />
      <For each={[c.dim, c.ink, c.green, c.amber, c.red]}>{(ink, i) => <rect x={40 + i() * 9} y="2.400" width="6" height="3.200" rx="0.6" fill={ink} />}</For>
      <rect y="8.800" width="25" height="59.200" fill={c.glass} />
      <For each={[14, 20, 26, 32, 38]}>{(y, i) => <path d={`M4 ${y}h${[13, 10, 15, 9, 12][i()]}`} stroke={i() === 1 ? c.cyan : c.dim} stroke-width="1.500" />}</For>
      <rect x="83" y="8.800" width="37" height="59.200" fill={c.glass} /><rect x="83" y="9" width="37" height="7" fill={c.barA} /><rect x="83" y="10" width="1.400" height="5" fill={c.trim} />
      <path d="M88 12.600h14" stroke={c.ink} stroke-width="1.700" />
      <path d="M87 36h29M87 28h29" stroke={c.grid} stroke-width="0.7" /><path d="M87 33l5-3 4 2 5-6 4 3" fill="none" stroke={c.ink} stroke-width="1.300" /><path d="M105 29l5-4 6 1" fill="none" stroke={c.magenta} stroke-width="1.300" stroke-dasharray="2 1.300" />
      <For each={[43, 49, 55, 61]}>{(y, i) => <path d={`M87 ${y}h${[20, 24, 17, 21][i()]}`} stroke={c.faint} stroke-width="1.300" />}</For>
    </svg>
  )
}

/** All themes as small pictures. Choosing one repaints everything at once. */
export function ThemeGrid() {
  const pick = (id: string) => (e: MouseEvent) => {
    const b = (e.currentTarget as HTMLElement).getBoundingClientRect()
    setTheme(id, e.detail ? { x: e.clientX, y: e.clientY } : { x: b.x + b.width / 2, y: b.y + b.height / 2 })
  }
  return (
    <div class="themes" role="group" aria-label="Theme">
      <For each={THEMES}>{(t) => (
        <button aria-pressed={themeChoice() === t.id} onClick={pick(t.id)}><Small pen={penOf(t)} /><b>{t.name}</b><small>{t.about}</small></button>
      )}</For>
      <button aria-pressed={themeChoice() === AUTO} onClick={pick(AUTO)}>
        <span class="halves"><Small pen={penOf(THEMES[1])} /><Small pen={penOf(THEMES[0])} /></span><b>As the computer</b><small>Daylight or Night deck, whichever the computer is set to{themeChoice() === AUTO ? `. Now ${theme().name}` : ''}</small>
      </button>
    </div>
  )
}

/** The themes over the page, next to the key that opens them. */
export function ThemeSheet(p: { onClose: () => void }) {
  let box!: HTMLDivElement
  onMount(() => {
    box.querySelector<HTMLElement>('[aria-pressed=true]')?.focus({ preventScroll: true })
    const away = (e: PointerEvent) => !box.contains(e.target as Node) && !(e.target as HTMLElement).closest?.('[data-themes]') && p.onClose()
    const key = (e: KeyboardEvent) => {
      const keys = [...box.querySelectorAll<HTMLElement>('.themes button')], at = keys.indexOf(document.activeElement as HTMLElement)
      const step = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: 2, ArrowUp: -2 }[e.key]
      if (e.key === 'Escape') p.onClose()
      else if (step) (e.preventDefault(), keys[Math.max(0, Math.min(keys.length - 1, at + step))].focus())
    }
    addEventListener('pointerdown', away)
    addEventListener('keydown', key)
    onCleanup(() => (removeEventListener('pointerdown', away), removeEventListener('keydown', key)))
  })
  return (
    <div class="sheet picker" ref={box} role="dialog" aria-label="Themes">
      <div class="row"><h2>Themes</h2><span class="fill" /><span class="dim">key T</span></div>
      <ThemeGrid />
      <p class="note">The meanings stay the same in each: measured, calculated, normal, caution and warning can always be told apart.</p>
    </div>
  )
}

/** A rose seen from above, for the themes named after it. Drawn from the outside in, each petal over the one before. */
export function Rose(p: { size: number; class?: string }) {
  const petals: { d: string; k: number }[] = []
  for (let ring = 6; ring >= 0; ring--) {
    const n = [2, 3, 3, 5, 5, 6, 7][ring], r = [5, 9, 14, 20, 27, 35, 43][ring]
    for (let i = 0; i < n; i++) {
      const a = (i / n) * 2 * Math.PI + ring * 1.1, w = (Math.PI / n) * 1.28
      const at = (far: number, turn: number) => `${(50 + Math.cos(turn) * far).toFixed(1)} ${(50 + Math.sin(turn) * far).toFixed(1)}`
      petals.push({ k: ring, d: `M${at(r * 0.52, a - w)}C${at(r * 1.16, a - w * 0.92)} ${at(r * 1.28, a - w * 0.3)} ${at(r * 1.06, a)}C${at(r * 1.28, a + w * 0.3)} ${at(r * 1.16, a + w * 0.92)} ${at(r * 0.52, a + w)}Z` })
    }
  }
  return (
    <svg class={p.class} width={p.size} height={p.size} viewBox="0 0 100 100" aria-hidden="true">
      <g fill="color-mix(in srgb, var(--green) 46%, var(--glass))" stroke="var(--green)" stroke-width="0.5"><path d="M20 74C8 78 2 88 1 99c12-1 22-7 26-19z" /><path d="M80 74c12 4 18 14 19 25-12-1-22-7-26-19z" /></g>
      <For each={petals}>{(x) => <path d={x.d} fill={`color-mix(in srgb, var(--trim) ${88 - x.k * 8}%, var(--glass))`} stroke="color-mix(in srgb, var(--trim) 70%, var(--ink))" stroke-width="0.55" />}</For>
    </svg>
  )
}

export const Ornament = () => <Show when={theme().globe.extra === 'petals'}><Rose size={300} class="ornament" /></Show>
