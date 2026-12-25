# GIOS, the Global Intelligence Overseer System

**One window that watches the whole planet.** Earthquakes, storms, floods, fires, volcanoes, air, flights, oceans, the sun, the internet, outbreaks and the news, live on a 3D globe.

![The main screen: countries on the left, the globe with live events in the middle, instruments on the right](docs/gios.webp)

GIOS reads 58 public feeds from 47 organisations, such as USGS, NASA, NOAA, the World Meteorological Organization and the World Bank. It keeps its own record, and it looks for relationships between events without claiming that one caused another.

It is one program that runs on your own computer. **It is free, and it needs no account, no key and no cloud.**

## A look inside

| Any country | Any of 144 cities |
|---|---|
| ![Japan with its cities, their weather and air](docs/country.webp) | ![New York with rain radar, airports and live aircraft](docs/city.webp) |
| Alerts, emergency numbers, travel advice, measured weather, headlines, and yearly figures with the country's rank. | Streets, rain radar for the past two hours, live aircraft, weather, air, and the nearest tide gauge. |

| Whom to call, anywhere | Radio from around the world |
|---|---|
| ![Emergency numbers and travel advice for Japan](docs/safety.webp) | ![The list of radio stations](docs/radio.webp) |
| Emergency numbers for 229 countries and territories, compared across official lists, with travel advice and holidays. | 45 checked public stations, and a community directory for every other country. It keeps playing while you look around. |

| The sun and space weather | Flying weather |
|---|---|
| ![A picture of the sun, NOAA's scales and charts of the solar wind](docs/space.webp) | ![Airports sorted by the weather measured there](docs/flying.webp) |
| Sunspots, flares, solar wind, aurora, asteroids, rocket launches, and when the space station passes over you. | Weather measured at about 5,000 airports, forecasts, warnings to pilots, and delays at US airports. |

| Relationships, not causes | A situation report every day |
|---|---|
| ![Links between events, with the self-check of the engine](docs/found.webp) | ![The daily report, with a source behind every sentence](docs/report.webp) |
| Every link is tested against chance and shown with the case for it and the case against it. | Written from plain facts with their sources. A free AI model on your own computer can write the prose. |

**The planet from space:** 16 satellite layers for the globe, from sea temperature to lights at night, beside carbon dioxide, sea ice, El Niño, buoys and tide gauges.

![Sea temperature laid over the globe, beside climate charts](docs/planet.webp)

## Start

1. Download the zip file from [Releases](../../releases/latest) and unpack it.
2. Double-click `GIOS.exe`. A window opens, and the first events appear within seconds.

You need Windows 10 or 11 with Microsoft Edge or Google Chrome, which draws the window. GIOS uses a separate profile, so your own tabs, history and extensions are not touched.

Windows will warn about an unknown publisher, because the program is not signed. Each release lists the checksum of its file, or you can [build it yourself](#build-it-yourself).

- **First launch:** GIOS also reads up to a year of history. That takes a few minutes and about 110 MB.
- **After that** it uses about 17 MB an hour while it is open, plus the maps and satellite pictures you look at. Be careful on a phone connection.
- **Closing the window** stops everything. Starting GIOS twice opens a second view of the same data, for a second screen.
- **Without internet** it opens with what it already knows and says what it cannot tell.
- **Everything it knows** is in the `data` folder next to the program. Delete that folder to begin again.

### Optional: the AI writer

The daily report works without AI. To have a language model write its prose, run this once in PowerShell, in the folder of `GIOS.exe`:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\get-model.ps1
```

It fetches llama.cpp and Qwen3-4B, both free and open source, about 2.5 GB, and checks them against known checksums. The model runs on your processor for three to four minutes per report and needs about 3 GB of memory while it does. With less than 5 GB free it is not started, and the report is written without it. To remove it, delete the `runtime` folder.

## Pages

| Key | Page | What is there |
|---|---|---|
| `1` | Overview | Every instrument at a glance, for the world, a country or a city |
| `2` | Alerts | What needs attention, the latest events, headlines from 16 newsrooms |
| `3` | Links | Relationships between events, and how they were tested |
| `4` | Seismic | Earthquakes, tsunami bulletins, volcanoes and their cameras |
| `5` | Weather | Cyclones with their forecast tracks, floods, droughts, warnings, seas |
| `6` | Fire and air | Wildfires seen by satellite, air quality in 144 cities |
| `7` | Flying | Airport weather, warnings to pilots, delays |
| `8` | Planet | Climate, ice, oceans, satellite layers, the whole Earth from 1.5 million km |
| `9` | Space | Sun, solar wind, aurora, launches, asteroids, moon |
| `0` | Society | Unrest, outbreaks, refugees, economy, what the world is reading |
| `N` | Networks | Internet disruptions, software flaws that attackers use |
| `E` | Safety | Emergency numbers, travel advice, public holidays |
| `R` | Radio | Public radio around the world |
| `D` | Report | The daily situation report |
| `L` | Log | Everything GIOS has done and noticed |
| `S` | System | Every feed and its state, all traffic, settings |
| `A` | About | What GIOS is, its limits, versions, licences and credits |

`/` goes to any country, city, airport, station or event. `Esc` steps back. The arrows, `+` and `-` move the globe. Drag the timeline below the globe to replay the past.

## Reading the screen

- **White is measured or reported. Magenta is calculated or forecast.** City weather and air quality are magenta too, because they come from models.
- **Cyan can be clicked.** Green is normal, amber means caution, red means warning.
- The shape of a symbol says what kind of event it is, and its colour how serious it is, so nothing depends on colour alone.
- **Silence is not calm.** A dark lamp means that the feeds answered and reported nothing. A hatched lamp means that GIOS cannot tell right now, because a feed has not answered lately.
- An alert is judged by how things stand now. Smog that has eased is no longer red.

## Relationships, not causes

On a busy planet something always happens after something else. So GIOS asks only questions that were fixed in advance, each with a documented mechanism. It tests every pair against chance, runs control questions that should find nothing, and shows what speaks against each link. It never says that one event caused another, and tests read its sentences to make sure.

[How it works, step by step](docs/links.md)

## What it cannot do

- **It is not an emergency service.** Feeds can be late, wrong or missing. When safety is at stake, follow your local authorities.
- **Emergency numbers can change.** They come from GOV.UK, the ITU, Wikidata and national pages, and were compared in December 2026. Where lists disagree, GIOS shows both.
- Weather warnings are uneven. India, Pakistan, Nigeria, Brazil, Bangladesh, Ethiopia and Japan publish none through the worldwide feed GIOS uses. The country view says so.
- Air quality comes from a global model, not from sensors in the street.
- Civil unrest is coded by software from news text and can be misplaced or wrong. It never rises above the lowest alert level.
- The aircraft shown are those that volunteers receive, so oceans and some countries look empty.
- Rain radar covers only some regions, and an empty picture does not prove a dry sky.
- Some questions about relationships need weeks or months of record before they can be answered.
- Borders come from Natural Earth, which draws who controls land in practice. That is not a statement about who should.

## Privacy and terms

GIOS has no telemetry and no server of its own. It fetches public data over encrypted connections from a fixed list of hosts, at a set pace, and System, Traffic shows every one of them. Like any website, they see your internet address. The requests say nothing else about you. More in [SECURITY.md](SECURITY.md).

**The data is for personal, non-commercial use.** Open-Meteo, OpenSky, IODA, RainViewer and the World Health Organization allow their free service only on that condition. [All sources and their terms](docs/sources.md)

NASA's shared key allows few requests, so solar eruptions sometimes arrive late. A free key of your own from [api.nasa.gov](https://api.nasa.gov/) lifts that. Set it as the environment variable `NASA_API_KEY`.

## Build it yourself

You need Go 1.26 and Node.js 24.

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build.ps1          # makes GIOS.exe
powershell -ExecutionPolicy Bypass -File scripts\build.ps1 -Test    # runs all tests first
```

It also builds on macOS and Linux: `npm ci && npx vite build` in `web`, then `go build ./cmd/gios`. That compiles but has not been tried out.

| Folder | Contents |
|---|---|
| `cmd/gios` | The program: starts the local server and the window. Options: `-port`, `-data`, `-runtime`, `-serve` (no window) |
| `internal/egress` | The only way out to the internet: allowed hosts, pace, limits, pauses |
| `internal/sources` | The feeds and their parsers |
| `internal/fusion` | Merges reports of one event and judges how serious it is |
| `internal/correlate` | The correlation engine and its self-tests |
| `internal/report` | The daily report, the AI writer and its checker |
| `internal/radio`, `safety` | Radio stations and their relay, emergency numbers |
| `internal/hub`, `store`, `api`, `geo`, `journal`, `model` | Scheduling, database, local interface, maps, log, shared types |
| `web` | The interface: TypeScript, Solid and Three.js |
| `tools` | Pictures of the interface, checks and prepared data |

Corrections and code are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) has the house rules, and [CHANGELOG.md](CHANGELOG.md) tells what changed.

## Licence and thanks

GIOS is under the [MIT licence](LICENSE). It is built with Go, SQLite, Solid, Three.js, satellite.js and others, and set in B612, the typeface Airbus had made for its cockpits. Their licences are in [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).

The real work is done by the agencies, universities, volunteers and newsrooms who give their data away. None of them has anything to do with GIOS or stands behind it.
