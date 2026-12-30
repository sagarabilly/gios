# Changelog

## 4.2.0 (31 December 2026)

All countries of the G20 are on the list.

- **Eleven more countries from the start:** Argentina, Australia, Canada, France, Germany, Italy, Saudi Arabia, South Africa, South Korea, Turkey and the United Kingdom. With the ten most populous countries, Mexico and Japan that makes 23, each with twelve cities. Eight others can still join them.
- The list shows all of them, the ten most populous or the G20, and each heading sorts it.
- Headlines from 24 newsrooms instead of 16. New are Anadolu Agency, ANSA, the Buenos Aires Times, CBC, RFI, SABC News, the Saudi Gazette and Yonhap, and the pages of the BBC and Deutsche Welle about their own countries.
- 21 more checked radio stations, so that every country on the list has its own.
- The weather and air of the cities need half as many requests. GIOS keeps the coming hours of every city and asks about each one every second time.
- **Air that an airport contradicts:** if an airport nearby sees much further than the dust or smoke of the air model would allow, GIOS shows a question mark, says why, and raises no alarm. In December 2026 the model had Riyadh in thick dust for weeks, while its airport saw ten kilometres and more. Just after a start GIOS waits for the word of the airports, ten minutes at most, before it raises an alarm about such air.
- Parliaments whose members are appointed are told apart from those that are elected.

### Corrected

- Rain in the cities was that of the last 15 minutes, although it was shown as millimetres in an hour.
- Official warnings of the United Kingdom never appeared, some of China stood in the wrong province, and those of Argentina were counted several times.
- Adding a country with a single city, such as Singapore, could stop the weather of all cities.
- Headlines are now also placed by words such as "Cuban" or "S. Korea", and "US$" no longer counts as the United States.
- Some parliaments had broken names, such as Russia's, or were houses that no longer exist. The parties in Mexico's were missing. Many names of parties are now written out.
- The daily report gave air quality above 500, where the scale ends. When it lists warnings, it now names each country once.
- A token that leaves the price of its share or fund and comes back days later no longer looks like a move of the market.
- Quizzes, editorials and summaries of the day no longer stand among the headlines.
- Power in Nigeria, Bangladesh and Tokyo no longer counts as failing just after midnight there, while the table of the new day is still empty.
- If a feed first answered after the download of its history was done, as can happen on a first launch, the statistics left that history out.
- An error in one part, such as the report, no longer ends the whole program. GIOS notes it in the log and goes on.
- Northern lights fade as you come closer, and the numbers of sunspots no longer cover each other.

## 4.1.0 (29 December 2026)

Settings of its own, and more room along the edge.

- The pages at the right edge stand in five groups that scroll and fold away. Settings, System, Log and About share one key at the bottom.
- **Settings** is a page (key S; System moved to Y). New in it: size of text, less movement, the countries, timeline and gauges on or off, which pages stand at the edge, and which instruments are on the overview.
- The line between the globe and the page can be dragged.
- Optional keys stand in `gios.cfg` in the data folder. Settings opens it, each service can be switched off without losing its key, and GIOS follows changes to the file at once. A key kept by an older version moves there by itself.
- With a free key from Finnhub, prices of US shares are those of the shares themselves, not of tokens that follow them.
- A key for NASA can be entered in Settings. The environment variable `NASA_API_KEY` still works.
- Corrected: power in Germany no longer stops when one kind of power station reports the new week late. That kind is named as missing.

## 4.0.0 (29 December 2026)

What countries are like: who governs, who lives there, how they live, and what they grow, make and sell.

### New pages

- **Politics**: who leads each of 197 countries and since when, kinds of government, parliaments with their parties, elections of the past and coming months, and figures such as voter turnout and corruption.
- **Culture**: peoples, languages and religions, 1,271 World Heritage places on the globe, and 903 living traditions.
- **Life**: health and habits, from working hours to smoking, alcohol and trust, always beside the middle of all countries. "What sets it apart" lists the figures in which a country lies closest to either end.
- **Food**: world food prices since 1990, who grows 21 kinds of food, what people eat, and hunger.
- **Industry**: about 8,000 steel works, refineries, cement plants, mines, factories and shipyards on the globe, with their size where it is known.
- **Supply**: who sells and who buys 36 kinds of goods, from chips to wheat, how much depends on a few sellers, and the trade of any country by kind and by partner.
- **Compare**: countries side by side in all figures.

### Everywhere

- The search finds leaders, foods, goods, figures, World Heritage places and works.
- The view of a country names its leader and opens each of the new pages. The overview has new tiles for them.
- The daily report names new leaders and elections of the past week.
- The globe can be painted by every new figure, by kind of government and by largest religious group.
- 28 more yearly figures from the World Bank.

### Corrected

- After a refusal GIOS now waits as long as the source asks, at least five seconds. Before it always waited half a minute or more.
- The food price chart had only six years.
- The Planet page could not be drawn if one of its two temperature records had not arrived.
- Power in Germany stopped on Mondays if the file of the new week came late.

## 3.0.0 (27 December 2026)

Everything that moves: aircraft, ships, prices and power. Any country can join the list, and there are nine looks.

### New pages

- **Flights**: aircraft around the world with route, height, speed and landing time. Follow one, look up a flight number, see the busiest airports and airlines, aircraft with an alarm code, and military aircraft that show themselves. Arrivals and departures of 3,800 airports: the official board where there is a free one, worked out from the aircraft in the air elsewhere.
- **Shipping**: ships live in the Baltic and off Norway, ships that report the weather on all oceans, 28 straits and canals, 2,000 ports, disrupted routes, rivers that carry freight, and waits at the borders of the United States. A free key of your own adds ships on most other coasts.
- **Markets**: shares, funds, metals, oil, gas and currencies as they move, hours and holidays of 52 exchanges, exchange rates of 200 countries with up to 20 years of history, forecasts and monthly figures of economies, interest rates, food prices and business headlines.
- **Power**: what electricity is made from right now, in 18 grids.
- **Networks** also shows the state of 17 large online services, and **Space** the antennas that are talking to spacecraft.

### Any country

- Up to eight countries can join the twelve on the list, each with the weather and air of its largest cities, what is usual there, alerts and news.
- The view of a country also shows its currency, exchange, trade at sea, flights on their way and power grid, and how far its clock is from yours.
- A country that has never sent an official warning is told apart from one where all is calm.

### Nine looks

- Night deck, Daylight, Radar, Cyberpunk, Roses, Midnight rose, Blueprint, Sea chart and High contrast. GIOS can also follow the light or dark setting of the computer.

### Everywhere

- The daily report and the log follow markets, trade, power and online services.
- The search finds flights, the aircraft of an airline, ships, ports, straits, shares, currencies, exchanges, power grids and themes, and a country by any name that people use, such as UK or Ivory Coast. General words such as flood or plane lead to their page.
- A fire is named by the nearest town. Until now most had only the name of a country.
- The page Flying is now called Airports.

### Corrected

- Right after the start, some new events could be lost, because two parts of the program wrote to the database at the same moment. They now take turns.
- Closing the window did not always stop GIOS. It could go on unseen, mostly after the first start of a new version.
- Starting a new version while an old one was running showed the old one. Now the new one offers to take its place.
- The date beside a local clock was the date in UTC.
- A cyclone that nobody has reported on for two days is over, even if its source still lists it. The daily report names storms and floods that are still open even if the last bulletin is more than a day old.
- The shading in charts no longer covers hours without measurements.
- Aircraft over a city come from adsb.fi, with a daily limit. Version 2 could ask adsb.lol more often than its free service allows.
- Without internet the header says so within seconds, old figures say how old they are, and aircraft of hours ago are no longer drawn as if they were still flying. The Planet page can be opened before its data has arrived.
- Memory no longer grows with every place, event and forecast that is opened.
- "Armed violence reports, White House": the software that reads the news often takes the place where somebody speaks about a war for the place of the war. Violence in a capital now counts only if it was aimed at that country, and not if parties merely "fight".
- A broken thermometer could be the hottest or coldest place of a country.
- Airports outside North America have their whole names: Jakarta has Soekarno-Hatta, not Hatta.
- Figures of countries that are more than five years old show their year.
- Travel advice from another year looked as if it were new, and some of its words were cut in two.

## 2.0.0 (25 December 2026)

A denser interface, and much more to see in it.

### New pages

- **Overview**: every instrument at a glance, for the whole world, any country or a city.
- **Safety**: emergency numbers for 229 countries and territories, travel advice from the US and UK governments, public holidays. Where official lists disagree, both are shown.
- **Radio**: 45 checked public stations, and a community directory for every other country. The sound keeps playing while you use other pages.
- **Flying**: measured weather at about 5,000 airports, forecasts, warnings to pilots, delays at US airports.
- **Planet**: carbon dioxide, methane, sea ice, El Niño, global temperature, ocean buoys, tide gauges, and pictures of the whole Earth from 1.5 million km away.
- **Networks**: internet disruptions, and software flaws that are being exploited.
- **Log**: everything GIOS has done and noticed, with search and filters.
- **About**: what GIOS is, how to read it, its limits, what leaves the computer, versions, licences and thanks.

### On the globe

- 16 satellite layers, among them sea temperature, rain, floods, smoke, vegetation and lights at night.
- Plate boundaries, every volcano of the last 12,000 years, airports by flying weather, warnings to pilots, buoys, tide gauges, launch sites, and satellites with their paths.
- Countries shaded by wealth, health, energy and more, or by travel advice.
- Any country can be opened, not only the 12 largest.

### In the city

- Rain radar for the past two hours.
- Weather measured at the nearest airport beside the model's, the nearest tide gauge, volcanoes and airports on the map.

### Everywhere

- Volcano cameras, sunspot groups, a 27-day space weather outlook, rocket launches, moon, and when the space station passes overhead.
- Refugees, more than 30 yearly figures per country with ranks, and what the world is reading.
- Settings: home city, distance to watch, notes on the desktop, sound, first page.
- Search finds pages, countries, cities, airports, stations and events.

### Corrected

- Articles that companies pay for no longer appear among the headlines, and The Daily Star from Bangladesh, whose feed was not understood, is heard.
- Right after the start, nothing claims to be calm before the feeds that would know have answered.
- A feed that fails is asked again after 30 seconds, and a single failure no longer counts as trouble.

## 1.0.0 (25 December 2026)

First version: the globe with live events from 45 feeds, a timeline that replays the past, the correlation engine with its self-tests, city maps with live aircraft, and the daily report.
