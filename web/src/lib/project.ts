declare const __REPO__: string
/** Where the source code of this copy lives, filled in by vite.config.ts. Empty when it was built without a GitHub address. */
export const REPO = __REPO__
/** What each version brought, in a few words. CHANGELOG.md tells all of it. */
export const NEWS: readonly [version: string, what: string][] = [
  ['4.2', 'All countries of the G20 on the list, which makes 23 with twelve cities each, and a list that can be sorted. Headlines from 24 newsrooms, 66 checked radio stations. Airports check the air model.'],
  ['4.1', 'A Settings page: size of text, panels, widths, which pages and instruments are shown, and optional keys, also in the file gios.cfg. Pages in groups along the edge. US share prices from the exchange with a free Finnhub key.'],
  ['4.0', 'Politics, Culture, Life, Food, Industry, Supply and Compare: who governs, who lives where, how people live, what they grow, make and sell, and countries side by side.'],
  ['3.0', 'Flights, Shipping, Markets and Power. Online services, and the antennas that talk to spacecraft. Up to eight more countries on the list. Nine looks, with the key T. A search that also finds flights, ships, ports, shares and currencies.'],
  ['2.0', 'Overview, Safety, Radio, Airports, Planet, Networks, the log and this page. Satellite layers, rain radar, and any country by a click.'],
  ['1.0', 'The globe, the timeline, links between events and the daily report.'],
]
