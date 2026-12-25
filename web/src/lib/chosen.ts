import { createSignal } from 'solid-js'

/** The airport whose report is open, by its four-letter code. */
export const [port, setPort] = createSignal<string | null>(null)
