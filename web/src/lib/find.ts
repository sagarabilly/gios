/** What was typed into the search, against the names of things. */

export const plain = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
export const wordsOf = (typed: string) => plain(typed).split(/\s+/).filter(Boolean)
const spaced = (s: string) => ` ${s.replace(/[^\p{L}\p{N}]+/gu, ' ')} `

/**
 * How well a name fits what was typed, or -1 if it does not. The words may also
 * stand in what else is known about it. Best is the name itself, or all of it
 * before a comma: "london" is Heathrow's town as much as the one in Ontario.
 */
export function fit(name: string, extra: string, words: string[]): number {
  if (!words.length) return 0
  const n = plain(name), all = `${n} ${plain(extra)}`, typed = words.join(' ')
  if (!words.every((w) => all.includes(w))) return -1
  return (n.startsWith(words[0]) ? 6 : 0)
    + (n === typed || n.startsWith(`${typed},`) ? 8 : 0)
    + (spaced(n).includes(` ${typed} `) ? 9 : spaced(all).includes(` ${typed} `) ? 7 : 0) // "uk" is not the beginning of Ukraine
}
