/** Whether the online services that many people lean on say that they work. */
import { createRoot } from 'solid-js'
import type { Service } from './types'
import { data } from '../state'

export const services = createRoot(() => data<Service[]>('services'))

const RANK: Record<Service['state'], number> = { critical: 4, major: 3, minor: 2, silent: 1, ok: 0 }
/** In words, since a colour alone does not tell everybody. */
export const SAYS: Record<Service['state'], [words: string, ink: string]> = { ok: ['Works', 'good'], minor: ['Some trouble', 'l1'], major: ['Trouble', 'l2'], critical: ['Down', 'l3'], silent: ['No answer', 'dim'] }
/** All of them, those in trouble first. */
export const byTrouble = () => [...(services() ?? [])].sort((a, b) => RANK[b.state] - RANK[a.state])
/** Those that report trouble themselves. */
export const ailing = () => byTrouble().filter((s) => RANK[s.state] > 1)
