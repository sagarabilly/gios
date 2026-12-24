/**
 * The colour grammar, borrowed from aircraft displays and never broken:
 * white is measured, magenta is calculated, cyan can be selected, green is
 * normal, amber asks for attention and red asks for it now.
 */
export const INK = '#e9eff3'
export const DIM = '#8ba0b0'
export const FAINT = '#5a6c7a'
export const CYAN = '#4fdcff'
export const MAGENTA = '#f07cff'
export const GREEN = '#3ddc84'
export const AMBER = '#ffb020'
export const RED = '#ff4a3d'
/** By level: information, advisory, caution, warning. */
export const LEVEL_INK = [DIM, INK, AMBER, RED] as const

export const rgb = (hex: string): [number, number, number] => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255) as [number, number, number]
export const alpha = (hex: string, a: number) => hex + Math.round(a * 255).toString(16).padStart(2, '0')

export const calm = matchMedia('(prefers-reduced-motion: reduce)')
