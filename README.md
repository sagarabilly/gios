# GIOS, the Global Intelligence Overseer System

**One window that watches the whole planet.** Earthquakes, storms, fires, flights, ships, markets, power grids, air, oceans, the sun, the internet and the news, live on a 3D globe. And what every country is like: who governs it, who lives there, and what it grows, makes and sells.

![The main screen: countries on the left, the globe with live events in the middle, instruments on the right](docs/gios.webp)

GIOS reads more than 110 live feeds from 93 organisations, such as USGS, NASA, NOAA, the World Meteorological Organization, the IMF and the World Bank. It keeps its own record, and it looks for relationships between events without claiming that one caused another.

It is one program that runs on your own computer. **It is free, and it needs no account, no key and no cloud.**

> [!IMPORTANT]
> **For personal use, not for commercial use.** The code is open source, but the data belongs to its sources. Several of them, among them Open-Meteo, OpenSky, adsb.fi and CoinGecko, give it away only for private, non-commercial purposes. That also holds for you if you clone, fork or change GIOS. [What this means](#not-for-commercial-use)

## A look inside

### Flights

Follow any aircraft that is heard: where it came from, where it is going, when it lands, and the way it has flown. Faint dashes mean that nobody heard it there.

![Qantas flight 1 on its way from Singapore to London, with its route on the globe and its height since take-off](docs/flights.webp)

### Ships and trade

| Ships, live | Straits, canals and ports |
|---|---|
| ![A ferry on its way to Turku, among cargo ships and tankers](docs/ships.webp) | ![The Strait of Hormuz on the globe, with its number of ships a day](docs/straits.webp) |
| Cargo ships, tankers and ferries in the Baltic and off Norway as they move, with flag, size and destination. | How many ships pass 28 straits and canals and call at nearly 2,000 ports, against what is usual. Here the Strait of Hormuz in December 2026: 2 ships a day instead of 89. |

### Money and electricity

| Markets | Power |
|---|---|
| ![Prices of shares, funds, raw materials and currencies](docs/markets.webp) | ![What electricity is made from in 18 grids](docs/power.webp) |
| Shares, funds, metals, oil and currencies as they move, the opening hours of 52 exchanges, and the economy of every country. | What electricity is made from right now, in 18 grids from Brazil to Taiwan. |

### Countries and cities

| Any country | Any of its cities |
|---|---|
| ![Japan with its cities, their weather and air](docs/country.webp) | ![New York with rain radar, airports and live aircraft](docs/city.webp) |
| Alerts, emergency numbers, travel advice, measured weather, money, trade, headlines, and yearly figures with the country's rank. | Streets, rain radar for the past two hours, live aircraft, weather, air, and the nearest tide gauge. |

GIOS watches 23 countries closely, with twelve cities each: the ten with the most people and all nineteen of the G20. **Up to eight others can join them:** open a country and press Watch. Here it is Norway just after midnight, with the northern lights that NOAA expects over it.

![Norway with its cities, weather, currency, power grid, politics and trade](docs/watch.webp)

| Whom to call, anywhere | Radio from around the world |
|---|---|
| ![Emergency numbers and travel advice for Japan](docs/safety.webp) | ![The list of radio stations](docs/radio.webp) |
| Emergency numbers for 229 countries and territories, compared across official lists, with travel advice and holidays. | 66 checked stations, most of them public, and a community directory for every other country. It keeps playing while you look around. |

### What countries are like

| Who governs | Who lives there |
|---|---|
| ![Leaders, kind of government and parliament of Japan](docs/politics.webp) | ![Religions of the world and World Heritage places on the globe](docs/culture.webp) |
| Leaders of 197 countries, kinds of government, parliaments with their parties, and elections. | Peoples, languages, religions, 1,271 World Heritage places and 903 living traditions. |

| How they live | What they grow |
|---|---|
| ![Health and habits of Japan beside the middle of all countries](docs/life.webp) | ![World food prices and who grows rice](docs/food.webp) |
| Health, work, food, trust and more, each beside the middle of all countries, with its year and source. | Food prices since 1990, 21 harvests, diets and hunger. |

| What they make | What they sell |
|---|---|
| ![Large works on the globe](docs/industry.webp) | ![Who sells and buys chips](docs/supply.webp) |
| About 8,000 steel works, refineries, cement plants, mines, factories and shipyards. | Who sells and who buys 36 kinds of goods, and the trade of any country. |

### Sky and planet

| The sun and space weather | Airports |
|---|---|
| ![A picture of the sun, NOAA's scales and charts of the solar wind](docs/space.webp) | ![Airports sorted by the weather measured there](docs/airports.webp) |
| Sunspots, flares, solar wind, aurora, asteroids, rocket launches, and when the space station passes over you. | Weather measured at about 5,000 airports, forecasts, warnings to pilots, and delays at US airports. |

**The planet from space:** 16 satellite layers for the globe, from sea temperature to lights at night, beside carbon dioxide, sea ice, El Niño, buoys and tide gauges.

![Sea temperature laid over the globe, beside climate charts](docs/planet.webp)

### What GIOS makes of it

| Relationships, not causes | A situation report every day |
|---|---|
| ![Links between events, with the self-check of the engine](docs/found.webp) | ![The daily report, with a source behind every sentence](docs/report.webp) |
| Every link is tested against chance and shown with the case for it and the case against it. | Written from plain facts with their sources. A free AI model on your own computer can write the prose. |

### Nine looks

Press `T` to change how everything looks, or let GIOS follow the light or dark setting of your computer. Warnings keep their colours in every theme.

![The main screen in all nine themes: Night deck, Daylight, Radar, Cyberpunk, Roses, Midnight rose, Blueprint, Sea chart and High contrast](docs/themes.webp)

## Start

1. Download the zip file from [Releases](../../releases/latest) and unpack it.
2. Double-click `GIOS.exe`. A window opens, and the first events appear within seconds.

You need Windows 10 or 11 with Microsoft Edge or Google Chrome, which draws the window. GIOS uses a separate profile, so your own tabs, history and extensions are not touched.

Windows will warn about an unknown publisher, because the program is not signed. Each release lists the checksum of its file, or you can [build it yourself](#build-it-yourself).

- **First launch:** GIOS also reads up to a year of history. That takes a few minutes and about 110 MB.
- **After that** it uses about 40 MB an hour while it is open, plus the maps and satellite pictures you look at. Be careful on a phone connection.
- **Closing the window** stops everything. Starting GIOS twice opens a second window with the same data, for a second screen. Then the last one counts.
- **Without internet** it opens with what it already knows and says what it cannot tell.
- **Everything it knows** is in the `data` folder next to the program. Delete that folder to begin again.
- **A new version** replaces `GIOS.exe`. Keep the `data` folder, and your history stays. If the old one is still running, the new one offers to stop it.

### Optional: free keys

GIOS works without any key. Two services give one away to whoever signs up, and each adds something:

| Service | What it adds |
|---|---|
| [Finnhub](https://finnhub.io/register) | Prices of US shares themselves, every two minutes. Without it GIOS shows tokens that follow them. For personal use only |
| [NASA](https://api.nasa.gov/) | Solar eruptions sooner. Without it GIOS uses the key that everybody shares, which allows few requests |

Paste a key in Settings, under Data and keys, where each service can also be switched off. The keys stand as plain text in `data/gios.cfg`, which you can edit by hand. A key is sent only to the service it belongs to. Never share that file.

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
| `2` | Alerts | What needs attention, the latest events, headlines from 24 newsrooms |
| `3` | Links | Relationships between events, and how they were tested |
| `4` | Seismic | Earthquakes, tsunami bulletins, volcanoes and their cameras |
| `5` | Weather | Cyclones with their forecast tracks, floods, droughts, warnings, seas |
| `6` | Fire and air | Wildfires seen by satellite, air quality in every watched city |
| `F` | Flights | Aircraft in the air, arrivals and departures, alarm codes, military aircraft |
| `7` | Airports | Weather at airports, warnings to pilots, delays |
| `P` | Shipping | Ships, ports, straits, disrupted routes, rivers, waits at US borders |
| `8` | Planet | Climate, ice, oceans, satellite layers, the whole Earth from 1.5 million km |
| `9` | Space | Sun, solar wind, aurora, launches, asteroids, moon, contact with spacecraft |
| `0` | Society | Unrest, outbreaks, refugees, what the world is reading |
| `M` | Markets | Prices, exchanges, currencies, economies, interest rates, food prices |
| `V` | Politics | Leaders, kinds of government, parliaments, elections |
| `C` | Culture | Peoples, languages, religions, World Heritage, living traditions |
| `H` | Life | Health and habits, and what sets a country apart |
| `G` | Food | Food prices, harvests, diets, hunger |
| `I` | Industry | Large works, factories and mines |
| `U` | Supply | Who sells and buys what, straits and ports on the way |
| `K` | Compare | Countries side by side |
| `W` | Power | What electricity is made from, grid by grid |
| `N` | Networks | Internet disruptions, trouble at 17 large online services, software flaws that attackers use |
| `E` | Safety | Emergency numbers, travel advice, public holidays |
| `R` | Radio | Public radio around the world |
| `D` | Report | The daily situation report |
| `L` | Log | Everything GIOS has done and noticed |
| `S` | Settings | Theme, size of text, panels, pages, places, alerts, sound, keys |
| `Y` | System | Every feed and its state, all traffic |
| `A` | About | What GIOS is, its limits, versions, licences and credits |
| `T` | Themes | Nine looks |

`/` goes to any country, city, airport, flight, ship, share, currency, station or event. `Esc` steps back. The arrows, `+` and `-` move the globe. Drag the timeline below the globe to replay the past.

## Reading the screen

- **White is measured or reported. Magenta is calculated or forecast.** City weather and air quality are magenta too, because they come from models.
- **Cyan can be clicked.** Green is normal, amber means caution, red means warning.
- Prices and traffic are blue when they rise and brown when they fall, with an arrow. A falling price is not an alarm.
- The shape of a symbol says what kind of event it is, and its colour how serious it is, so nothing depends on colour alone.
- **Silence is not calm.** A dark lamp means that the feeds answered and reported nothing. A hatched lamp means that GIOS cannot tell right now, because a feed has not answered lately.
- An alert is judged by how things stand now. Smog that has eased is no longer red.

## Relationships, not causes

On a busy planet something always happens after something else. So GIOS asks only questions that were fixed in advance, each with a documented mechanism. It tests every pair against chance, runs control questions that should find nothing, and shows what speaks against each link. It never says that one event caused another, and tests read its sentences to make sure.

Prices and traffic are left out on purpose. They react to everything, so a search among them would always find something.

[How it works, step by step](docs/links.md)

## What it cannot do

**It is not an emergency service.** Feeds can be late, wrong or missing. When safety is at stake, follow your local authorities.

- **Emergency numbers can change.** They come from GOV.UK, the ITU, Wikidata and national pages, and were compared in December 2026. Where lists disagree, GIOS shows both.
- **Share prices are those of tokens.** Stock exchanges sell their live prices. GIOS shows tokens that follow a share or a fund on a public market instead. They stay close to the real price while the exchange is open and can drift at night and at weekends. If one leaps away and back within a week, GIOS measures no change from the days between. For countries without one there is the official share index by month, if there is any. Nothing here is advice.
- **Aircraft are heard by volunteers,** so oceans and some countries look empty. The world picture is renewed every 16 minutes, a region that you zoom in on every 10 seconds, and the aircraft you follow every 6. When no receiver hears that one, GIOS shows what either of two networks heard last, and how long ago. Where an aircraft comes from and goes to is looked up by its call sign and can be wrong.
- **Few airports publish a free board.** Hong Kong, Taoyuan and 16 airports in Norway do. Elsewhere GIOS works out arrivals and departures from the aircraft in the air, and shows them in magenta.
- **Ships are live only where countries publish them,** which Finland and Norway do. Ports and straits are counted by the IMF, about a week late.
- **Weather warnings are uneven.** So far none has come from India, Pakistan, Nigeria, Brazil, Bangladesh, Ethiopia, Japan, Turkey or South Africa through the worldwide feed GIOS uses. The country view says so.
- **Air quality** comes from a global model, not from sensors in the street. The model can be far off about desert dust. Where an airport nearby sees much further than such air would allow, GIOS shows a question mark instead of the figure and raises no alarm.
- **Civil unrest** is coded by software from news text and can be misplaced or wrong. That software likes to put a war where somebody speaks about it, so GIOS counts violence in a capital only if it was aimed at that country. It never rises above the lowest alert level.
- **Rain radar** covers only some regions, and an empty picture does not prove a dry sky.
- **Some questions about relationships** need weeks or months of record before they can be answered.
- **Figures about countries are averages.** Many come from surveys, some of them years old, and they say nothing about any one person. GIOS shows the year and the source and does not explain differences.
- **Politics is partly judgement.** Kinds of government are those of the researchers of V-Dem. Names of leaders come from Wikipedia and Wikidata, which volunteers keep, so a change can take hours to appear.
- **Country profiles stop at January 2026,** when the CIA World Factbook closed.
- **Works are estimates.** Climate TRACE works out most of them from satellite pictures. The lists of car plants, chip plants and shipyards come from Wikidata and miss many.
- **Borders** come from Natural Earth, which draws who controls land in practice. That is not a statement about who should.

## Privacy

GIOS has no telemetry and no server of its own. It fetches public data over encrypted connections from a fixed list of hosts, at a set pace, and System, Traffic shows every one of them. Like any website, they see your internet address and what is asked for, such as the map of a city or the place of a flight. The requests say nothing else about you. More in [SECURITY.md](SECURITY.md).

GIOS does not store or show who owns an aircraft, and it leaves out sailing boats and pleasure craft.

## Not for commercial use

**The code is free for everyone, the data is not.** The [MIT licence](LICENSE) covers the code in this repository. The data belongs to its sources, and these allow their free service only for personal, non-commercial purposes: Open-Meteo, OpenSky, adsb.fi, CoinGecko, Finnhub, RainViewer, the Inter-Parliamentary Union, the World Health Organization and many newsrooms. IODA reserves all rights.

So GIOS as it stands must not be sold, offered as a paid service or used by a business. The same holds for every clone, fork or other program that asks these sources. If you have something commercial in mind, get their permission or a paid plan first, or take them out.

[What each of them gives to GIOS, and where its terms are](docs/sources.md#not-for-commercial-use). Terms change, so read them yourself before you build on GIOS.

## Build it yourself

You need Git, Go 1.26 and Node.js 24. Before you share or build on your copy, read [Not for commercial use](#not-for-commercial-use).

```powershell
git clone https://github.com/sagarabilly/gios.git
cd gios
powershell -ExecutionPolicy Bypass -File scripts\build.ps1          # makes GIOS.exe
powershell -ExecutionPolicy Bypass -File scripts\build.ps1 -Test    # runs all tests first
```

It also builds on Linux and macOS: `npm ci && npx vite build` in `web`, then `go build ./cmd/gios`. On Ubuntu 24.04 all feeds and pages worked, in a browser at the address that it prints. On macOS it compiles but has not been tried out.

| Folder | Contents |
|---|---|
| `cmd/gios` | The program: starts the local server and the window. Options: `-port`, `-data`, `-runtime`, `-serve` (no window) |
| `internal/egress` | The only way out to the internet: allowed hosts, pace, limits, pauses |
| `internal/sources` | The feeds and their parsers |
| `internal/fusion` | Merges reports of one event and judges how serious it is |
| `internal/correlate` | The correlation engine and its self-tests |
| `internal/report` | The daily report, the AI writer and its checker |
| `internal/markets`, `aero` | Hours and holidays of the exchanges, and which flight goes where |
| `internal/radio`, `safety` | Radio stations and their relay, emergency numbers |
| `internal/lands` | Profiles of 236 countries from the last World Factbook |
| `internal/hub`, `store`, `api`, `geo`, `journal`, `model` | Scheduling, database, local interface, countries and cities, log, shared types |
| `web` | The interface: TypeScript, Solid and Three.js |
| `tools` | Pictures of the interface, checks and prepared data |

Corrections and code are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) has the house rules, and [CHANGELOG.md](CHANGELOG.md) tells what changed.

## Licence and thanks

The code of GIOS is under the [MIT licence](LICENSE), the data is not: see [Not for commercial use](#not-for-commercial-use). GIOS is built with Go, SQLite, Solid, Three.js, satellite.js and others, and set in B612, the typeface Airbus had made for its cockpits. Their licences are in [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).

The real work is done by the agencies, universities, volunteers and newsrooms who give their data away. None of them has anything to do with GIOS or stands behind it.
