# GIOS, the Global Intelligence Overseer System

![The main screen](docs/gios.png)

GIOS gathers public data about the world, shows it on a 3D globe and looks for relationships between events, without claiming that one caused another. It runs entirely on your own computer. There is no account, no key, no paid service and no cloud.

## Start

Double-click `GIOS.exe`. A window opens and the first events appear within seconds. On its very first launch GIOS also reads up to a year of history, which takes a few minutes and about 110 MB. After that it uses roughly 16 MB an hour while it is open, plus the satellite pictures and city maps you look at, so be careful on a phone connection.

- Closing the window stops everything.
- Without internet it opens with what it already knows, says what it cannot tell, and catches up within about a minute of the connection coming back.
- Starting it twice opens a second view of the same data, for a second screen.
- Everything it knows is in the `data` folder next to the program. Delete that folder to begin again.
- The program needs Microsoft Edge or Google Chrome to draw its window. It uses a separate profile, so your own tabs, history and extensions are not touched.

Windows may warn that the program comes from an unknown publisher, because it was built on your computer and is not signed.

### Optional: the AI writer

The daily report works without AI. To have a language model write its prose, run this once in PowerShell:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\get-model.ps1
```

It fetches llama.cpp and Qwen3-4B, both free and open source, about 2.5 GB, and checks them against known checksums. The model runs on your processor for three to four minutes per report and needs about 3 GB of memory while it does. With less than 5 GB free it is not started, and the report is written without it. To remove it, delete the `runtime` folder. GIOS notices both without a restart.

## Around the screen

| Where | What |
|---|---|
| Top | Warning and caution lights, one lamp per kind of event, clocks, search |
| Left | The 12 most populous countries. Open one for its cities, 12 each, and a city for its weather, air, forecast and street map with live aircraft |
| Middle | The globe, or the city map, with the timeline below. Drag the timeline to replay the past |
| Right | Nine pages: Alerts, Links, Seismic, Weather, Fire and air, Space, Society, Report, System |
| Bottom | Space weather and world figures |

![Jakarta, with its street map and live aircraft](docs/city.png)

Keys: `/` finds places, events and pages. `1` to `9` open pages. `Esc` steps back. Arrows, `+` and `-` move the globe or the timeline.

**White is measured or reported. Magenta is calculated or forecast.** City weather and air quality are magenta too, because they come from models. Cyan can be clicked. Amber and red mean caution and warning. The shape of a symbol says what kind of event it is, and its colour how serious it is, so nothing depends on colour alone.

A dark lamp means that the feeds answered and reported nothing. A hatched lamp means that GIOS cannot tell right now, because a feed has not answered lately.

An alert is judged by how things stand now. Smog that has eased is no longer red, and something that is over stays on the map for a day but no longer counts. A replay shows each event at its strongest.

## How links are found without false claims

GIOS can measure timing, distance and rarity. It cannot see causes, so it never says that it does.

![How each question was tested](docs/links.png)

1. **One event, one entry.** Reports of the same earthquake or storm from several agencies are merged first, so an event cannot confirm itself.
2. **Questions are fixed in advance.** There are 11, such as "tropical cyclone, then flooding along its track". Each has a documented mechanism, a published reference and a fixed time window. Choosing them after seeing the data is how false patterns are made.
3. **History is tested against luck.** One record is slid along the other through every possible shift. That keeps clusters and hot spots intact and breaks only the timing. The test is also run backwards in time. It needs at least 8 finished cases and enough shared history, or GIOS says that it cannot tell yet.
4. **Every recent pair is tested against its own place.** A flood in the rainy season is not a surprise. Because hundreds of pairs are tested at once, the limit is set so that at most about one in ten of the links shown should be a coincidence.
5. **The engine tests itself.** Six control questions have no known mechanism, such as "geomagnetic storm, then a large earthquake". GIOS also asks its questions about thousands of random dates. If the controls fire too often, or random dates look special, it marks itself as degraded and demands ten times stronger evidence.
6. **Both sides are shown.** Each link lists what speaks for it, what speaks against it and any third event that could explain both. Pairs that failed the test can be read too.
7. **The wording is checked by the program.** A sentence of its own that claims a cause does not get through.

Links come in four grades: stated by an authority, fits a known process, in sequence only (such as aftershocks), and same story in the news.

## The daily report

GIOS writes a first report about three minutes after launch and closes each day just after midnight UTC. If the computer was asleep then, it writes one soon after waking. Plain rules collect the facts, and every sentence can be traced to its source. If the AI writer is installed it only rewords those facts, and GIOS checks each sentence it returns: every number, unit, place and comparison must be in the facts, and no cause may be added. A sentence that fails is replaced by the plain fact. The page shows how many were kept and refused.

## Sources

Requests go only to a fixed list of hosts, always encrypted, at a set pace and within a daily limit for each service. If a service asks for a pause, GIOS waits. System, Traffic shows every host and what was sent.

| Subject | Source | Terms |
|---|---|---|
| Earthquakes | USGS; EMSC; BMKG Indonesia; JMA Japan | Public domain; CC BY 4.0; credit BMKG; Japanese government terms |
| Tsunami bulletins, hurricanes, US warnings, weather model, clouds, space weather | NOAA | Public domain |
| Disaster alerts | GDACS, United Nations and European Commission | Credit GDACS |
| Fires, natural events, satellite pictures, solar activity | NASA FIRMS, EONET, GIBS, SDO, DONKI | Credit NASA |
| Asteroids and fireballs | NASA JPL | Public domain |
| Volcanoes | Smithsonian Global Volcanism Program; USGS | Credit GVP; public domain |
| Weather warnings worldwide | World Meteorological Organization; BMKG | Credit WMO and the issuing service |
| City weather and air quality | Open-Meteo, Copernicus CAMS | CC BY 4.0, **non-commercial use** |
| Geomagnetic history | GFZ Potsdam | CC BY 4.0 |
| Satellites | CelesTrak | Free to use |
| Aircraft | OpenSky Network; ADSB.lol | **Research and personal use**; ODbL |
| Internet outages | IODA, Georgia Tech | **Research and personal use** |
| News events | The GDELT Project | Credit GDELT |
| Headlines | 16 newsrooms | Headline and link only |
| Outbreaks | World Health Organization | CC BY-NC-SA 3.0 IGO |
| Population and economy | World Bank | CC BY 4.0 |
| Exchange rates | Frankfurter, from central banks | Free to use |
| Streets | OpenStreetMap contributors, via OpenFreeMap | ODbL |
| Borders and coasts | Natural Earth | Public domain |
| Cities and place names | GeoNames | CC BY 4.0 |

These terms fit personal use. Offering GIOS as a commercial service would need other arrangements for the sources in bold and the WHO.

NASA's shared key allows few requests, so solar eruptions sometimes arrive late. A free key of your own from api.nasa.gov lifts that. Set it as the environment variable `NASA_API_KEY`.

## What it cannot do

- **It is not an emergency service.** Feeds can be late, wrong or missing. When safety is at stake, follow your local authorities.
- Weather warnings are uneven. India, Pakistan, Nigeria, Brazil, Bangladesh, Ethiopia and Japan publish none through the worldwide feed GIOS uses. The country view says so.
- Air quality comes from a global model, not from sensors in the street.
- Civil unrest is coded by software from news text and can be misplaced or wrong. It never rises above the lowest alert level.
- The aircraft shown are those that volunteers receive, so oceans and some countries look empty. Between reports their positions are estimates.
- Some engine questions need weeks or months of shared history before they can be answered. The longer GIOS has run, the more it can say.
- Borders come from Natural Earth, which draws who controls land in practice. That is not a statement about who should.

## Build it yourself

You need Go 1.26 and Node.js 24.

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build.ps1          # makes GIOS.exe
powershell -ExecutionPolicy Bypass -File scripts\build.ps1 -Test    # runs all tests first
```

It also builds on macOS and Linux with `npm ci && npx vite build` in `web`, then `go build ./cmd/gios`. That has been compiled but not tried out.

| Folder | Contents |
|---|---|
| `cmd/gios` | The program: starts the local server and the window. Options: `-port`, `-data`, `-runtime`, `-serve` (no window) |
| `internal/egress` | The only way out to the internet: allowed hosts, pace, limits, pauses |
| `internal/sources` | The 45 feeds and their parsers |
| `internal/fusion` | Merges reports of one event and judges how serious it is |
| `internal/correlate` | The correlation engine and its self-tests |
| `internal/report` | The daily report, the AI writer and its checker |
| `internal/hub`, `store`, `api`, `geo`, `model` | Scheduling, database, local interface, maps, shared types |
| `web` | The interface: TypeScript, Solid and Three.js |
| `tools` | Screenshots for checking the interface, and the program icon |

Built with Go, SQLite (modernc.org/sqlite), coder/websocket, Solid, Three.js, satellite.js, Mapbox vector-tile and pbf, and set in B612, the typeface Airbus had made for its cockpits. All are open source under MIT, BSD, ISC or, for the typeface, the Open Font License. The maps drawn on the globe are Natural Earth data and NASA pictures.
