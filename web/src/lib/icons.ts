import type { Page } from '../state'

/** The pages: symbol, name, what is on them, and the key that opens them. */
export const PAGE: Record<Page, { name: string; about: string; key: string; icon: string }> = {
  overview: { name: 'Overview', about: 'Every instrument at a glance', key: '1', icon: 'M4 4h7v9H4zM13.500 4H20v5h-6.500zM13.500 11.500H20V20h-6.500zM4 15.500h7V20H4z' },
  alerts: { name: 'Alerts', about: 'What needs attention', key: '2', icon: 'M12 4 21 20H3zM12 10v5M12 17.300v.4' },
  links: { name: 'Links', about: 'Relationships between events', key: '3', icon: 'M9 12h6M6 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM18 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z' },
  seismic: { name: 'Seismic', about: 'Earthquakes, tsunamis, volcanoes', key: '4', icon: 'M2.500 12H7l2-6 3.500 13L15.500 9l1.700 3h4.300' },
  weather: { name: 'Weather', about: 'Storms, floods, warnings, seas', key: '5', icon: 'M7 17.500h10a4 4 0 0 0 .5-7.950A6 6 0 0 0 6.100 10.700 3.500 3.500 0 0 0 7 17.500z' },
  fire: { name: 'Fire & air', about: 'Wildfires and air quality', key: '6', icon: 'M12 3c1 4 5.300 5.800 5.300 10.600a5.300 5.300 0 0 1-10.600 0c0-2.100 1-3.400 2.100-4.200 0 1.600.7 2.400 1.600 2.600C9.900 9 10.500 6 12 3z' },
  flights: { name: 'Flights', about: 'Aircraft live, where they come from and go to, arrivals and departures', key: 'f', icon: 'M21.500 3 2.500 10.200l7 3.300 3.300 7zM21.500 3l-12 10.500' },
  flying: { name: 'Airports', about: 'Airport weather, delays and warnings to pilots', key: '7', icon: 'M12 2.800c.8 0 1.300.8 1.300 2V9l7.900 4.800v2l-7.900-2.300V18l2.400 1.800v1.500L12 20.300l-3.700 1V19.800L10.700 18v-4.500l-7.900 2.300v-2L10.700 9V4.800c0-1.200.5-2 1.300-2z' },
  shipping: { name: 'Shipping', about: 'Ships live, ports, straits and trade at sea', key: 'p', icon: 'M3 14.500h18l-2.500 5.500H6zM6 14.500V9.500h12v5M9.500 9.500V5.500h5v4M12 5.500V3' },
  planet: { name: 'Planet', about: 'Climate, ice, oceans, Earth from space', key: '8', icon: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM3.600 9h16.800M3.600 15h16.800M12 3c-4.800 5-4.800 13 0 18M12 3c4.800 5 4.800 13 0 18' },
  space: { name: 'Space', about: 'Sun, solar wind, launches, asteroids', key: '9', icon: 'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M19 5l-2 2M7 17l-2 2' },
  society: { name: 'Society', about: 'Unrest, health, refugees, news', key: '0', icon: 'M9 11a3.500 3.500 0 1 0 0-7 3.500 3.500 0 0 0 0 7zM2.500 20c0-4 3-6 6.500-6s6.500 2 6.500 6M15.500 4.300a3.500 3.500 0 0 1 0 6.400M18 14.500c2.200.8 3.500 2.600 3.500 5.500' },
  markets: { name: 'Markets', about: 'Live prices, exchanges, currencies and economies', key: 'm', icon: 'M3 20h18M4.800 11.500h2.400v4.500H4.800zM6 9v2.500M6 16v1.500M10.800 8.500h2.400V14h-2.400zM12 6v2.500M12 14v2M16.800 5.500h2.400V11h-2.400zM18 3v2.500M18 11v2.500' },
  power: { name: 'Power', about: 'What makes electricity right now, grid by grid', key: 'w', icon: 'M13 2.500 5 13.500h6L10 21.500l9-12h-6.500z' },
  networks: { name: 'Networks', about: 'Internet disruptions, large online services and exploited software flaws', key: 'n', icon: 'M9.500 3h5v5h-5zM3 16h5v5H3zM16 16h5v5h-5zM12 8v4M5.500 16v-4h13v4' },
  guide: { name: 'Safety', about: 'Emergency numbers and travel advice for every country', key: 'e', icon: 'M5 4h4l2 5-2.500 1.500a11 11 0 0 0 5 5L15 13l5 2v4a2 2 0 0 1-2 2A15 15 0 0 1 3 6a2 2 0 0 1 2-2z' },
  radio: { name: 'Radio', about: 'Listen to public radio around the world', key: 'r', icon: 'M12 13v8M12 9a2 2 0 1 0 0 4 2 2 0 0 0 0-4zM7.800 15.200a6 6 0 0 1 0-8.400M16.200 6.800a6 6 0 0 1 0 8.400M5 18a10 10 0 0 1 0-14M19 4a10 10 0 0 1 0 14' },
  report: { name: 'Report', about: 'Daily situation report', key: 'd', icon: 'M6 3h8.500L19 7.500V21H6zM14.500 3v4.500H19M9 12h7M9 15h7M9 18h4' },
  log: { name: 'Log', about: 'Everything GIOS has done and noticed', key: 'l', icon: 'M3.500 5h17v14h-17zM7 9l3 3-3 3M12 15h5' },
  system: { name: 'System', about: 'Feeds, traffic and settings', key: 's', icon: 'M5 4v5M5 13v7M12 4v2M12 10v10M19 4v9M19 17v3M2.500 9h5M2.500 13h5M9.500 6h5M9.500 10h5M16.500 13h5M16.500 17h5' },
  about: { name: 'About', about: 'What GIOS is, its limits, licences and credits', key: 'a', icon: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 11v6M12 7.300v.4' },
}
