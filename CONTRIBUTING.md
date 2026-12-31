# Contributing

Corrections are as welcome as code. A wrong emergency number, a radio station that has gone silent or a source that has moved can be reported with the form "Something shown is wrong".

## House rules

1. **Free, official, encrypted.** A source must be free without an account or a key, come from the body that makes the data or an established open project, answer over https, and allow what GIOS does with it. If a site turns automated requests away, leave it alone. A free key of the reader's own may add something, but nothing may depend on it.
2. **Silence is not calm.** Nothing may say "none" or show a quiet lamp unless the feeds that would know have answered lately.
3. **No claims of cause.** GIOS reports timing, place and rarity. Tests read its sentences and fail on words that say more.
4. **White is measured, magenta is calculated.** Amber and red are for caution and warning only, and never without a shape or a word beside them. This holds in every theme, and tests check the contrast.
5. **A hole in a record is shown as a hole.** No line is drawn through hours in which nobody measured.
6. **Nothing leaves the computer** except plain requests for public data, from a fixed list of hosts, with a generic name. A key goes only to the service it belongs to.
7. **People are left out.** GIOS does not say who owns an aircraft and does not show private boats.

## Build and run

You need Go 1.26 and Node.js 24.

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build.ps1 -Test
```

To work on the interface with live reloading, run these in two terminals and open http://127.0.0.1:5173:

```
go run ./cmd/gios -serve -data bin/dev
cd web && npm ci && npx vite
```

`-serve` runs without a window, `-port` picks another port and `-data` another folder, so a second copy does not touch the record of the first. `-only usgs,wmo` runs just these feeds, which spares the others while you work on one. Git ignores the folders `data` and `bin`. If GIOS is already open, Vite uses that copy and the first command is not needed.

## Common changes

**A new feed.** Add its host to the list in `internal/egress/egress.go` with a pace and a daily limit, write the parser in `internal/sources` with a shortened sample in `testdata` and a test, and register it in `registry.go` or in the list at the end of its own file. Then run `node tools/sources.mjs` against the running program to update `docs/sources.md`.

**A country on the list.** Add its code to `Theatres` in `internal/geo/geo.go` and the names of twelve cities to `THEATRES` in `tools/prep-geo.mjs`, then run that script. Give it a radio station and, if there is one, a newsroom in `internal/sources/society.go`. Its cities ask Open-Meteo about 220 times a day, and all countries together have to stay below 10,000.

**A radio station.** Edit `internal/radio/stations.json`. Take the address from the broadcaster's own player, then run `node tools/listen.mjs`, which presses play on every station and lists those that stay silent.

**An emergency number.** Edit `tools/numbers-checked.json`, name the official page, then run `node tools/prep-numbers.mjs <cache folder>`. Do not edit `internal/safety/numbers.json` itself, as it is generated.

**A stock exchange.** Hours and holidays come from the open-source project exchange_calendars. What it lacks is in `tools/exchanges.py`, checked by hand on the pages of the exchanges. That script writes `internal/markets/exchanges.json`.

**A theme.** Add its colours to `web/src/lib/theme.ts`. The tests tell you which pairs are too close to read.

**A question for the engine.** It needs a documented mechanism, a reference, a time window and a distance, all chosen before looking at results. See [how links are found](docs/links.md).

**A new package.** Run `node tools/notices.mjs`, so that its licence travels with the program.

## Tools

| Tool | What it does |
|---|---|
| `tools/tour.mjs` | Walks through the interface and saves a picture of each stop |
| `tools/listen.mjs` | Plays every radio station and measures whether sound comes out |
| `tools/sources.mjs` | Writes `docs/sources.md` from the running program |
| `tools/notices.mjs` | Writes `THIRD-PARTY-NOTICES.txt` |
| `tools/prep-*.mjs` | Prepare the maps, cities, colour scales, plate boundaries and emergency numbers that are built in |
| `tools/exchanges.py` | Writes the hours and holidays of the stock exchanges |
| `tools/aero` | Packs the public tables of airlines, airports and routes |
| `tools/icon.mjs` | Makes the icon and version details of `GIOS.exe` |

They use the Edge or Chrome that is installed and download no browser of their own.

## Releasing

1. Change the version in `internal/api/more.go` and `web/package.json`, and describe it in `CHANGELOG.md`.
2. Run `node tools/icon.mjs`, `node tools/notices.mjs` and the build with `-Test`.
3. Commit, then push a tag such as `v1.1.0`. GitHub tests and builds the program and publishes it with its checksum.
