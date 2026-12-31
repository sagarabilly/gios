declare const __REPO__: string
/** Where the source code of this copy lives, filled in by vite.config.ts. Empty when it was built without a GitHub address. */
export const REPO = __REPO__
/** What each version brought, in a few words. CHANGELOG.md tells all of it. */
export const NEWS: readonly [version: string, what: string][] = [
  ['1.0', 'The first public release: live events, flights, ships, prices and power on one globe and one timeline, what countries are like, links between events that are tested against chance, a report every day, radio, emergency numbers and nine looks.'],
]
