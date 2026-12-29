/**
 * The colour grammar, borrowed from aircraft displays and kept by every theme:
 * white is measured, magenta is calculated, cyan can be selected, green is
 * normal, amber asks for attention and red asks for it now. On a pale theme
 * white becomes near black and the others grow darker, but none changes its
 * meaning.
 *
 * A theme only names the colours below. All others are mixed from them, for
 * the style sheet, the drawings and the graphics chip alike.
 */
import { createSignal } from 'solid-js'

/** How the planet and the space around it are painted. */
export interface Look {
  space: string
  /** Brightness of the stars, 0 for none. */
  stars: number
  air: string
  /** Darkest and lightest tone. */
  sea: readonly [string, string]; land: readonly [string, string]
  lamp: string; cloud: string; wind: string; plane: string
  coast: string; border: string; grid: string
  /** How strong the lines of latitude and longitude are. */
  mesh: number
  /** What is left of the ground's light at night. */
  dusk: number
  /** How bright the day side is at its edge, and how much it gains in full sun. */
  shine: readonly [number, number]
  /** A beam that goes round like on a radar screen, or petals adrift in space. */
  extra?: 'sweep' | 'petals'
}
export interface Core {
  id: string; name: string; about: string; scheme: 'dark' | 'light'
  void: string; glass: string; raise: string; line: string; edge: string
  ink: string; dim: string; faint: string
  cyan: string; magenta: string; green: string; amber: string; red: string
  /** The accent at the heads of panels, and what a chosen row or pressed key is tinted with. */
  trim: string; glow: string
  globe: Look
}

export const THEMES: readonly Core[] = [
  {
    id: 'night', name: 'Night deck', about: 'A cockpit after dark', scheme: 'dark',
    void: '#020406', glass: '#070c11', raise: '#0e161e', line: '#16212b', edge: '#2a3b49', ink: '#e9eff3', dim: '#8ba0b0', faint: '#6f8494',
    cyan: '#4fdcff', magenta: '#f07cff', green: '#3ddc84', amber: '#ffb020', red: '#ff4a3d', trim: '#3aa6c0', glow: '#4fdcff',
    globe: { space: '#030507', stars: 1, air: '#3380d1', sea: ['#060a0f', '#1f3649'], land: ['#191f23', '#758589'], lamp: '#ffc775', cloud: '#ccdbeb', wind: '#a8dbf7', plane: '#b8d1e0', coast: '#8fb0c4', border: '#9db4c2', grid: '#668ca3', mesh: 1, dusk: 0.42, shine: [0.34, 0.72] },
  },
  {
    id: 'day', name: 'Daylight', about: 'Dark ink on pale panels, for a bright room', scheme: 'light',
    void: '#d9e1e7', glass: '#f7f9fa', raise: '#e5ecf0', line: '#cfd9df', edge: '#a3b3be', ink: '#0f1c25', dim: '#44566a', faint: '#627483',
    cyan: '#00648a', magenta: '#941daa', green: '#08713d', amber: '#8f5200', red: '#c0220f', trim: '#2b8fae', glow: '#1c94bd',
    globe: { space: '#c9d6df', stars: 0, air: '#6fa9cf', sea: ['#a9c3d3', '#dbe8ef'], land: ['#dfe4df', '#ffffff'], lamp: '#d97f00', cloud: '#ffffff', wind: '#2f6382', plane: '#2b4756', coast: '#4d6b7d', border: '#768d9b', grid: '#587b90', mesh: 1, dusk: 0.78, shine: [0.88, 0.13] },
  },
  {
    id: 'radar', name: 'Radar', about: 'Green phosphor, with the beam going round', scheme: 'dark',
    void: '#010502', glass: '#04100a', raise: '#0a1c12', line: '#112e1e', edge: '#235239', ink: '#d6f5dd', dim: '#84b997', faint: '#66967c',
    cyan: '#5cf0dc', magenta: '#dba6ff', green: '#3dfc8b', amber: '#ffc933', red: '#ff5a4a', trim: '#2fd073', glow: '#2fe08a',
    globe: { space: '#010402', stars: 0.2, air: '#1fae5c', sea: ['#020a05', '#0d2e1a'], land: ['#0a2214', '#2f7f50'], lamp: '#b6ffc4', cloud: '#7fcf9a', wind: '#7af0a8', plane: '#a2f7c1', coast: '#4fd98a', border: '#3c9c66', grid: '#3fd07f', mesh: 1.9, dusk: 0.5, shine: [0.4, 0.62], extra: 'sweep' },
  },
  {
    id: 'cyber', name: 'Cyberpunk', about: 'Neon over violet', scheme: 'dark',
    void: '#05020f', glass: '#0c0720', raise: '#1a1038', line: '#291a50', edge: '#4d3189', ink: '#f4f0ff', dim: '#ac9fd9', faint: '#8a7dba',
    cyan: '#19e6ff', magenta: '#db8cff', green: '#2dff9b', amber: '#ffcf1f', red: '#ff4a40', trim: '#ff2f9e', glow: '#ff2f9e',
    globe: { space: '#07031a', stars: 1.1, air: '#9a30ff', sea: ['#0a0426', '#241160'], land: ['#1f1050', '#8244c4'], lamp: '#ffe45c', cloud: '#a994f0', wind: '#19e6ff', plane: '#e0d6ff', coast: '#19e6ff', border: '#b04bf0', grid: '#ff3fb0', mesh: 1.7, dusk: 0.5, shine: [0.42, 0.62] },
  },
  {
    id: 'roses', name: 'Roses', about: 'Blush paper, crimson petals, green leaves', scheme: 'light',
    void: '#edd3d5', glass: '#fdf5f3', raise: '#f8e3e3', line: '#edcfd0', edge: '#cc979d', ink: '#3b0f1c', dim: '#784550', faint: '#8f5f6a',
    cyan: '#00646e', magenta: '#8326ab', green: '#2a7430', amber: '#915000', red: '#bd2413', trim: '#d6336c', glow: '#dd3f76',
    globe: { space: '#f3dadd', stars: 0, air: '#e2809e', sea: ['#e6b3bf', '#f8e2e6'], land: ['#f9ebe6', '#ffffff'], lamp: '#c81e5b', cloud: '#ffffff', wind: '#9c3a5e', plane: '#702540', coast: '#a04763', border: '#c48392', grid: '#c4708a', mesh: 1, dusk: 0.82, shine: [0.9, 0.11], extra: 'petals' },
  },
  {
    id: 'noir', name: 'Midnight rose', about: 'Dark wine and rose', scheme: 'dark',
    void: '#080204', glass: '#14060b', raise: '#230d15', line: '#331521', edge: '#612a3b', ink: '#fbeaee', dim: '#c79da9', faint: '#a67d89',
    cyan: '#7fe0e8', magenta: '#d99bff', green: '#5fd38a', amber: '#ffb84a', red: '#ff5a4a', trim: '#e0517f', glow: '#e0517f',
    globe: { space: '#080306', stars: 0.8, air: '#c23a68', sea: ['#10040a', '#3d1524'], land: ['#29101a', '#9c566a'], lamp: '#ffc2a8', cloud: '#e0b2bf', wind: '#f3a9bd', plane: '#f3cad5', coast: '#d47692', border: '#a65c74', grid: '#b4536f', mesh: 1.2, dusk: 0.45, shine: [0.38, 0.68], extra: 'petals' },
  },
  {
    id: 'blueprint', name: 'Blueprint', about: 'White lines on engineer’s blue', scheme: 'dark',
    void: '#05193a', glass: '#092249', raise: '#103062', line: '#1b407a', edge: '#3c6aae', ink: '#f2f7ff', dim: '#adc6ec', faint: '#8dabd8',
    cyan: '#7fe9ff', magenta: '#f3a9ff', green: '#6ff0a8', amber: '#ffc44d', red: '#ff8274', trim: '#9cc4ff', glow: '#6fb0ff',
    globe: { space: '#061d42', stars: 0.35, air: '#5a9cf0', sea: ['#0a2550', '#163c78'], land: ['#173f7d', '#5088d2'], lamp: '#ffe9ad', cloud: '#c4dafb', wind: '#c4e2ff', plane: '#e4efff', coast: '#dbe9ff', border: '#9dbfee', grid: '#a9c9f7', mesh: 1.6, dusk: 0.62, shine: [0.6, 0.42] },
  },
  {
    id: 'chart', name: 'Sea chart', about: 'Buff paper, as in a ship’s chart room', scheme: 'light',
    void: '#e0d4b2', glass: '#fbf6e6', raise: '#f1e8cd', line: '#dfd3ad', edge: '#b3a172', ink: '#1c2430', dim: '#52575b', faint: '#6e6d62',
    cyan: '#005d86', magenta: '#981880', green: '#286b33', amber: '#8b5000', red: '#b52613', trim: '#2f7fa6', glow: '#2f93c4',
    globe: { space: '#ece2c4', stars: 0, air: '#86b3cb', sea: ['#b3d4e2', '#e8f3f6'], land: ['#e9d79c', '#fdf6da'], lamp: '#a8481a', cloud: '#ffffff', wind: '#3a7191', plane: '#34424d', coast: '#4a4636', border: '#8d7e54', grid: '#7f7452', mesh: 1.1, dusk: 0.84, shine: [0.92, 0.09] },
  },
  {
    id: 'contrast', name: 'High contrast', about: 'Black, white and pure signals, easiest to read', scheme: 'dark',
    void: '#000000', glass: '#000000', raise: '#1f1f1f', line: '#4c4c4c', edge: '#a0a0a0', ink: '#ffffff', dim: '#d8d8d8', faint: '#bcbcbc',
    cyan: '#00f0ff', magenta: '#ff9dff', green: '#3dff8a', amber: '#ffd000', red: '#ff5f50', trim: '#ffffff', glow: '#00f0ff',
    globe: { space: '#000000', stars: 0, air: '#7f7f7f', sea: ['#000000', '#101010'], land: ['#2c2c2c', '#7c7c7c'], lamp: '#ffd000', cloud: '#bdbdbd', wind: '#ffffff', plane: '#ffffff', coast: '#ffffff', border: '#cfcfcf', grid: '#9a9a9a', mesh: 1, dusk: 0.6, shine: [0.5, 0.5] },
  },
]

// ---------------------------------------------------------------- arithmetic

const parts = (hex: string): [number, number, number] => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)) as [number, number, number]
/** A colour as the graphics chip wants it, three numbers from 0 to 1. */
export const rgb = (hex: string): [number, number, number] => parts(hex).map((v) => v / 255) as [number, number, number]
export const alpha = (hex: string, a: number) => hex + Math.round(Math.max(0, Math.min(1, a)) * 255).toString(16).padStart(2, '0')
/** The colour a share k of the way from a to b. */
export function mix(a: string, b: string, k: number): string {
  const p = parts(a), q = parts(b)
  return '#' + p.map((v, i) => Math.round(v + (q[i] - v) * k).toString(16).padStart(2, '0')).join('')
}
/** How well one colour reads on another: 1 for not at all, 21 for black on white. */
export function contrast(a: string, b: string): number {
  const l = (hex: string) => { const [r, g, b] = rgb(hex).map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)); return 0.2126 * r + 0.7152 * g + 0.0722 * b }
  const [x, y] = [l(a), l(b)].sort((p, q) => q - p)
  return (x + 0.05) / (y + 0.05)
}

// -------------------------------------------------------------------- tones

/** Every colour in use: those a theme names and those mixed from them. */
export function tones(t: Core) {
  const on = (k: number, ink = t.dim) => mix(t.glass, ink, k)
  const dark = t.scheme === 'dark'
  const against = (c: string) => (contrast(c, '#000000') > contrast(c, '#ffffff') ? mix(c, '#000000', 0.88) : '#ffffff')
  const land = on(0.03), redA = mix(t.red, '#000000', dark ? 0.24 : 0.02)
  return {
    void: t.void, glass: t.glass, raise: t.raise, line: t.line, edge: t.edge, ink: t.ink, dim: t.dim, faint: t.faint,
    cyan: t.cyan, magenta: t.magenta, green: t.green, amber: t.amber, red: t.red, trim: t.trim, glow: t.glow,
    /** Panels. */
    hair: mix(t.glass, t.line, 0.6), paneA: mix(t.glass, t.line, 0.12), paneB: mix(t.glass, t.void, dark ? 0.25 : 0.12), barA: mix(t.glass, t.line, 0.34),
    tileA: mix(t.glass, t.line, dark ? 0.28 : 0), tileB: mix(t.glass, t.void, dark ? 0.06 : 0.1), well: mix(t.glass, dark ? t.void : '#ffffff', 0.5), sheet: mix(t.glass, t.line, dark ? 0.16 : 0),
    trimA: mix(t.glass, t.trim, 0.55),
    /** Keys, and what is chosen. */
    press: mix(t.glass, t.raise, 0.9), pressEdge: on(0.24), pressOn: on(0.12), pressOnEdge: on(0.44),
    lit: on(0.18, t.glow), litEdge: on(0.74, t.glow), litInk: mix(t.ink, t.glow, 0.14), sel: on(0.12, t.glow), curA: on(0.2, t.glow), curB: on(0.07, t.glow),
    thumb: on(0.24), thumbOn: on(0.46), mark: on(0.34, t.glow),
    /** Quiet marks, lines of charts, and the letters of titles. */
    off: on(0.33), deep: on(0.17), grid: on(0.115), axis: t.edge, slate: on(0.68), title: mix(t.dim, t.ink, 0.5), shade: on(0.42),
    halo: dark ? mix(t.void, t.glass, 0.4) : t.glass, onAmber: against(t.amber), onRed: against(redA),
    redA, redB: mix(t.red, '#000000', dark ? 0.42 : 0.16), redDeep: mix(t.red, '#000000', 0.52), greenDim: on(0.62, t.green), calcEdge: on(0.42, t.magenta), calcDim: on(0.62, t.magenta),
    /** Things of the ground and the sea that stand for themselves. */
    rock: dark ? mix('#c8b6a2', t.dim, 0.1) : '#6d5236', ridge: dark ? mix('#b09a86', t.dim, 0.1) : '#8a6d4d', trench: dark ? mix('#d8c0a4', t.dim, 0.1) : '#5f4426', water: dark ? mix('#a9d3e0', t.dim, 0.12) : '#1f6884', hull: mix(t.dim, t.ink, 0.62),
    isobar: mix(t.magenta, t.ink, dark ? 0.55 : 0.15), sun: dark ? '#ffe9b8' : '#c27a00', ember: dark ? '#ff8c3c' : '#d4470a', aurora: dark ? '#1af280' : '#0a9455',
    moon: dark ? mix('#dfe6ea', t.ink, 0.2) : '#ffffff', moonNight: dark ? on(0.08) : mix(t.dim, t.glass, 0.35), space: t.globe.space, land: mix(t.globe.land[0], t.globe.land[1], 0.12),
    /** The street map. */
    ground: land, wood: mix(land, t.green, dark ? 0.05 : 0.16), works: mix(land, t.dim, 0.055), field: mix(land, t.dim, 0.1), lake: mix(land, dark ? '#2a9cd8' : '#4aa3d0', dark ? 0.16 : 0.36), house: mix(land, t.dim, 0.085),
    street: mix(land, t.dim, 0.17), road: mix(land, t.dim, 0.27), rail: mix(land, t.magenta, 0.26), primary: mix(land, t.dim, 0.38), trunk: mix(land, t.dim, 0.5), motorway: mix(land, t.dim, 0.69), runway: mix(t.dim, t.ink, 0.28), lakeInk: mix(t.dim, dark ? '#3aa0d0' : '#00608a', 0.5),
  }
}
export type Tones = ReturnType<typeof tones>

/** Series of colours whose order carries the meaning. */
function scales(t: Core, c: Tones) {
  const dark = t.scheme === 'dark'
  return {
    /** Cargo ships, tankers and passenger ships, told apart from each other wherever they lie on the map. */
    ships: dark ? ['#3987e5', '#c98500', '#d55181'] : ['#2a78d6', '#eb6834', '#4a3aa7'],
    /** By level: information, advisory, caution, warning. */
    level: [c.dim, c.ink, c.amber, c.red] as const,
    /** The same, but calm enough to fill an area. */
    past: ['', c.off, mix(t.glass, t.amber, dark ? 0.45 : 0.5), mix(t.glass, t.red, dark ? 0.5 : 0.55)] as const,
    /** From little to much: the further from the ground, the more. */
    rising: dark ? ['#1757ac', '#2370cd', '#338ced', '#6aabf1', '#9dc8f7', '#cce3fd'] : ['#cfe1f3', '#a3c8ea', '#70a9dc', '#4088c8', '#1e67ab', '#0c4681'],
    /** Below zero brown, above it blue, stronger the further from zero. */
    around: dark ? ['#efb684', '#b87a48', '#7a5233', '#2b5a94', '#4f8fd6', '#a9cff8'] : ['#85460f', '#bd7736', '#e3bd97', '#a5c8ec', '#4c8ad0', '#154f9c'],
    /** Air quality, from good to hazardous. */
    air: [mix(t.glass, t.green, 0.3), mix(t.glass, t.dim, 0.42), c.dim, mix(t.glass, t.amber, 0.55), c.amber, c.red] as const,
    /** Travel advice, from none to do not travel. */
    advice: [c.edge, mix(t.glass, t.dim, 0.66), c.title, c.amber, c.red] as const,
    /** Kinds of thing that must be told apart in one drawing. Order and hues are fixed, checked for colour blindness on both schemes. */
    kinds: dark ? ['#3987e5', '#008300', '#d55181', '#c98500', '#199e70', '#d95926', '#9085e9', '#e66767'] : ['#2a78d6', '#008300', '#e87ba4', '#eda100', '#1baf7a', '#eb6834', '#4a3aa7', '#e34948'],
  }
}

// ----------------------------------------------------------------- the choice

export type Pen = Tones & ReturnType<typeof scales> & { theme: Core; globe: Look; dark: boolean }
const made = new Map<string, Pen>()
export function penOf(t: Core): Pen {
  let p = made.get(t.id)
  if (!p) {
    const c = tones(t)
    made.set(t.id, (p = { ...c, ...scales(t, c), theme: t, globe: t.globe, dark: t.scheme === 'dark' }))
  }
  return p
}

export const AUTO = 'auto'
const pale = matchMedia('(prefers-color-scheme: light)')
const resolve = (id: string) => THEMES.find((t) => t.id === (id === AUTO ? (pale.matches ? 'day' : 'night') : id)) ?? THEMES[0]
const KEY = 'gios.theme'
const [choice, setChoice] = createSignal(localStorage.getItem(KEY) ?? 'night')
const [now, setNow] = createSignal<Pen>(penOf(resolve(choice())), { equals: (a, b) => a.theme.id === b.theme.id })
/** What was chosen, which may be to follow the computer. */
export { choice as themeChoice }
/** The theme in use. */
export const theme = () => now().theme

/**
 * The colours as they are now, for canvases and the graphics chip, which know
 * nothing of style sheets. Whatever reads one inside an effect runs again when
 * the theme changes.
 */
export const pen = new Proxy({} as Pen, { get: (_, k) => now()[k as keyof Pen] }) as Readonly<Pen>
/** The same as one plain object, for loops that would otherwise ask thousands of times. */
export const palette = now

function dress(p: Pen) {
  const root = document.documentElement
  for (const [k, v] of Object.entries(tones(p.theme))) root.style.setProperty('--' + k.replace(/[A-Z]/g, (c) => '-' + c.toLowerCase()), v)
  root.style.colorScheme = p.theme.scheme
  root.dataset.theme = p.theme.id
  root.dataset.scheme = p.theme.scheme
  document.querySelector('meta[name="color-scheme"]')?.setAttribute('content', p.theme.scheme)
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', p.glass)
}
dress(now())

const quiet = matchMedia('(prefers-reduced-motion: reduce)')
const [still, keepStill] = createSignal(localStorage.getItem('gios.motion') === 'less')
/** Whether the reader wants less movement than the computer is set to. */
export { still }
export function setStill(on: boolean) {
  localStorage.setItem('gios.motion', on ? 'less' : 'auto')
  document.documentElement.classList.toggle('still', on)
  keepStill(on)
}
if (still()) document.documentElement.classList.add('still')
/** No movement that is there for its looks only. */
export const calm = { get matches() { return still() || quiet.matches } }

/** Changes the theme. The new one spreads from where the pointer pressed, if the browser can draw that. */
export function setTheme(id: string, from?: { x: number; y: number }) {
  const go = () => {
    setChoice(id)
    const next = penOf(resolve(id))
    dress(next)
    setNow(next)
  }
  localStorage.setItem(KEY, id)
  if (!from || calm.matches || !document.startViewTransition || resolve(id).id === now().theme.id) return go()
  document.documentElement.style.setProperty('--from', `${Math.round(from.x)}px ${Math.round(from.y)}px`)
  document.startViewTransition(go)
}
pale.addEventListener('change', () => choice() === AUTO && setTheme(AUTO))
addEventListener('storage', (e) => e.key === KEY && e.newValue && setTheme(e.newValue)) // another window chose

// ---------------------------------------------------------------- for markup

/** Names for drawings made of markup, where the style sheet fills in the colour. */
export const INK = 'var(--ink)', DIM = 'var(--dim)', FAINT = 'var(--faint)', CYAN = 'var(--cyan)', MAGENTA = 'var(--magenta)', GREEN = 'var(--green)', AMBER = 'var(--amber)', RED = 'var(--red)'
export const LEVEL_INK = [DIM, INK, AMBER, RED] as const
