package sources

import "time"

const (
	minute = time.Minute
	days   = 24 * time.Hour
)

// All lists every scheduled feed. Intervals follow how often each publisher
// updates and what they ask of automated clients, not how fast GIOS could go.
func All() []Source {
	firesDaily, firesWeekly := newFIRMS()
	src := []Source{
		// Seismic
		{ID: "usgs", Feeds: []string{"usgs"}, Look: 24 * time.Hour, Name: "USGS earthquakes, live", Org: "US Geological Survey", Class: "official", Home: "https://earthquake.usgs.gov/", Terms: "Public domain", Every: minute,
			Fetch: simple("https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/all_day.geojson", ParseUSGS)},
		{ID: "emsc", Name: "EMSC earthquakes", Org: "European-Mediterranean Seismological Centre", Class: "academic", Home: "https://www.seismicportal.eu/", Terms: "CC BY 4.0", Every: 5 * minute,
			Fetch: simple("https://www.seismicportal.eu/fdsnws/event/1/query?limit=300&minmag=2.5&format=json", ParseEMSC)},
		{ID: "bmkg", Name: "BMKG earthquakes", Org: "BMKG Indonesia", Class: "official", Home: "https://data.bmkg.go.id/", Terms: "Open data, credit BMKG", Every: 2 * minute, Fetch: fetchBMKG},
		{ID: "jma", Name: "JMA earthquakes", Org: "Japan Meteorological Agency", Class: "official", Home: "https://www.jma.go.jp/", Terms: "Government of Japan standard terms", Every: 2 * minute,
			Fetch: simple("https://www.jma.go.jp/bosai/quake/data/list.json", ParseJMA)},
		{ID: "tsu-pac", Feeds: []string{"tsu"}, Name: "Tsunami bulletins, Pacific", Org: "NOAA Pacific Tsunami Warning Center", Class: "official", Home: "https://www.tsunami.gov/", Terms: "Public domain", Every: 2 * minute,
			Fetch: simple("https://www.tsunami.gov/events/xml/PHEBAtom.xml", ParseTsunami("ptwc"))},
		{ID: "tsu-us", Name: "Tsunami bulletins, North America", Org: "NOAA National Tsunami Warning Center", Class: "official", Home: "https://www.tsunami.gov/", Terms: "Public domain", Every: 2 * minute,
			Fetch: simple("https://www.tsunami.gov/events/xml/PAAQAtom.xml", ParseTsunami("ntwc"))},

		// Natural hazards
		{ID: "gdacs", Feeds: []string{"gdacs"}, Look: 20 * days, Name: "GDACS disaster alerts", Org: "United Nations / European Commission", Class: "official", Home: "https://www.gdacs.org/", Terms: "Free to use, credit GDACS", Every: 10 * minute,
			Fetch: fetchGDACS("TC;FL;VO;DR", 21, 3, "green;orange;red")},
		{ID: "gdacs-eq", Name: "GDACS earthquake and fire impact", Org: "United Nations / European Commission", Class: "official", Home: "https://www.gdacs.org/", Terms: "Free to use, credit GDACS", Every: 15 * minute,
			Fetch: fetchGDACS("EQ;WF", 30, 1, "orange;red")},
		{ID: "eonet", Feeds: []string{"eonet"}, Look: 7 * days, Name: "NASA EONET events", Org: "NASA Goddard", Class: "official", Home: "https://eonet.gsfc.nasa.gov/", Terms: "Public domain", Every: 30 * minute,
			Fetch: simple("https://eonet.gsfc.nasa.gov/api/v3/events?status=open&days=60", ParseEONET)},
		{ID: "gvp", Name: "Weekly volcanic activity", Org: "Smithsonian Institution / USGS", Class: "academic", Home: "https://volcano.si.edu/", Terms: "Credit Global Volcanism Program", Every: 6 * time.Hour,
			Fetch: simple("https://volcano.si.edu/news/WeeklyVolcanoRSS.xml", ParseGVP)},
		{ID: "hans", Snapshot: true, Name: "US volcano alert levels", Org: "US Geological Survey", Class: "official", Home: "https://www.usgs.gov/volcanoes", Terms: "Public domain", Every: 15 * minute,
			Fetch: simple("https://volcanoes.usgs.gov/vsc/api/volcanoApi/vhpstatus", ParseHANS)},
		{ID: "nhc", Snapshot: true, Name: "Hurricane advisories", Org: "NOAA National Hurricane Center", Class: "official", Home: "https://www.nhc.noaa.gov/", Terms: "Public domain", Every: 20 * minute,
			Fetch: simple("https://www.nhc.noaa.gov/CurrentStorms.json", ParseNHC)},
		{ID: "firms", Feeds: []string{"firms"}, Look: 24 * time.Hour, Name: "Active fires, last 24 h", Org: "NASA FIRMS, NOAA-20 VIIRS", Class: "official", Home: "https://firms.modaps.eosdis.nasa.gov/", Terms: "Free to use, credit NASA FIRMS", Every: 3 * time.Hour, Fetch: firesDaily},

		// Weather and air
		{ID: "nws", Feeds: []string{"nws"}, Snapshot: true, Name: "US weather warnings", Org: "US National Weather Service", Class: "official", Home: "https://www.weather.gov/", Terms: "Public domain", Every: 5 * minute,
			Fetch: simple("https://api.weather.gov/alerts/active?severity=Extreme,Severe", ParseNWS)},
		{ID: "wmo", Feeds: []string{"wmo"}, Snapshot: true, Name: "Worldwide weather warnings", Org: "World Meteorological Organization", Class: "official", Home: "https://severeweather.wmo.int/", Terms: "Credit WMO and issuing service", Every: 10 * minute,
			Fetch: simple("https://severeweather.wmo.int/json/wmo_all.json", ParseWMO)},
		{ID: "bmkgw", Feeds: []string{"bmkgw"}, Snapshot: true, Name: "Indonesia weather warnings", Org: "BMKG Indonesia", Class: "official", Home: "https://www.bmkg.go.id/", Terms: "Open data, credit BMKG", Every: 10 * minute,
			Fetch: simple("https://www.bmkg.go.id/alerts/nowcast/id", ParseBMKGWarn)},
		{ID: "openmeteo", Name: "City weather", Org: "Open-Meteo", Class: "open", Home: "https://open-meteo.com/", Terms: "CC BY 4.0, non-commercial", Every: 60 * minute, Fetch: fetchCityWeather},
		{ID: "openmeteo-air", Feeds: []string{"aqi"}, Look: time.Hour, Name: "City air quality", Org: "Open-Meteo / Copernicus CAMS", Class: "open", Home: "https://open-meteo.com/", Terms: "CC BY 4.0, non-commercial", Every: 2 * time.Hour, Fetch: fetchCityAir},
		{ID: "gfs", Name: "Global weather model", Org: "NOAA GFS via University of Hawaii", Class: "official", Home: "https://www.pacioos.hawaii.edu/", Terms: "Free to use", Every: 3 * time.Hour, Fetch: fetchGFS},
		{ID: "clouds", Name: "Global cloud mosaic", Org: "NOAA nowCOAST", Class: "official", Home: "https://nowcoast.noaa.gov/", Terms: "Public domain", Every: 60 * minute, Fetch: fetchClouds},

		// Space
		{ID: "swpc-kp", Feeds: []string{"kp"}, Look: 6 * days, Name: "Geomagnetic index", Org: "NOAA Space Weather Prediction Center", Class: "official", Home: "https://www.swpc.noaa.gov/", Terms: "Public domain", Every: 15 * minute, Fetch: fetchKp},
		{ID: "swpc-wind", Name: "Solar wind at L1", Org: "NOAA Space Weather Prediction Center", Class: "official", Home: "https://www.swpc.noaa.gov/", Terms: "Public domain", Every: 5 * minute, Fetch: newSolarWind()},
		{ID: "swpc-xray", Feeds: []string{"flare"}, Look: 6 * days, Name: "Solar X-rays and protons", Org: "NOAA Space Weather Prediction Center", Class: "official", Home: "https://www.swpc.noaa.gov/", Terms: "Public domain", Every: 5 * minute, Fetch: newXray()},
		{ID: "swpc-context", Name: "Aurora, scales and bulletins", Org: "NOAA Space Weather Prediction Center", Class: "official", Home: "https://www.swpc.noaa.gov/", Terms: "Public domain", Every: 15 * minute, Fetch: fetchSolarContext},
		{ID: "donki", Name: "Solar event analysis", Org: "NASA DONKI", Class: "official", Home: "https://ccmc.gsfc.nasa.gov/tools/DONKI/", Terms: "Public domain", Every: 6 * time.Hour, Fetch: fetchDONKI},
		{ID: "sun", Name: "Solar imagery", Org: "NASA Solar Dynamics Observatory", Class: "official", Home: "https://sdo.gsfc.nasa.gov/", Terms: "Public domain", Every: 30 * minute, Demand: true, Fetch: fetchSun},
		{ID: "cad", Name: "Asteroid close approaches", Org: "NASA Jet Propulsion Laboratory", Class: "official", Home: "https://cneos.jpl.nasa.gov/", Terms: "Public domain", Every: 12 * time.Hour,
			Fetch: simple("https://ssd-api.jpl.nasa.gov/cad.api?dist-max=0.05&date-min=-7&date-max=%2B30&sort=date", ParseCAD)},
		{ID: "fireball", Feeds: []string{"bolide"}, Look: 300 * days, Name: "Fireballs", Org: "NASA Jet Propulsion Laboratory", Class: "official", Home: "https://cneos.jpl.nasa.gov/fireballs/", Terms: "Public domain", Every: 12 * time.Hour,
			Fetch: simple("https://ssd-api.jpl.nasa.gov/fireball.api?req-loc=true&limit=60", ParseFireballs)},
		{ID: "celestrak", Name: "Satellite orbits", Org: "CelesTrak", Class: "open", Home: "https://celestrak.org/", Terms: "Free to use", Every: 8 * time.Hour, Fetch: fetchSatellites},

		// Society
		{ID: "opensky", Name: "Global air traffic", Org: "OpenSky Network", Class: "academic", Home: "https://opensky-network.org/", Terms: "Research and personal use", Every: 15 * minute, Demand: true, Fetch: fetchOpenSky},
		{ID: "news", Name: "Headlines from 16 newsrooms", Org: "Public broadcasters and newspapers", Class: "media", Home: "", Terms: "Headline and link only", Every: 10 * minute, Fetch: fetchHeadlines},
		{ID: "gdelt", Feeds: []string{"gdelt"}, Look: 24 * time.Hour, Name: "Coded news events", Org: "The GDELT Project", Class: "academic", Home: "https://www.gdeltproject.org/", Terms: "Free to use, credit GDELT", Every: 5 * minute, Fetch: newGDELT(30 * time.Hour)},
		{ID: "ioda", Feeds: []string{"ioda"}, Look: 3 * days, Name: "Internet outages", Org: "IODA, Georgia Tech", Class: "academic", Home: "https://ioda.inetintel.cc.gatech.edu/", Terms: "Research and personal use", Every: 15 * minute, Fetch: fetchIODA(3)},
		{ID: "who", Feeds: []string{"who"}, Look: 600 * days, Name: "Disease Outbreak News", Org: "World Health Organization", Class: "official", Home: "https://www.who.int/", Terms: "CC BY-NC-SA 3.0 IGO", Every: 6 * time.Hour,
			Fetch: simple("https://www.who.int/api/news/diseaseoutbreaknews?$orderby=PublicationDateAndTime%20desc&$top=100&$select=Title,PublicationDateAndTime,ItemDefaultUrl,DonId", ParseWHO)},
		{ID: "worldbank", Name: "Population and economy", Org: "World Bank", Class: "official", Home: "https://data.worldbank.org/", Terms: "CC BY 4.0", Every: 7 * 24 * time.Hour, Fetch: fetchWorldBank},
		{ID: "fx", Name: "Exchange rates", Org: "Frankfurter, central bank rates", Class: "open", Home: "https://frankfurter.dev/", Terms: "Free to use", Every: 12 * time.Hour, Fetch: fetchFX},

		// History, fetched once so the timeline and baselines work on day one.
		// A spell already under way when a record opens has an unknown start, so
		// some of these claim a day less than they fetch.
		{ID: "usgs-year", Feeds: []string{"usgs"}, Look: 365 * days, Name: "Earthquakes, past year", Org: "US Geological Survey", Class: "official", Home: "https://earthquake.usgs.gov/", Terms: "Public domain", Once: true, Fetch: usgsHistory},
		{ID: "kp-year", Feeds: []string{"kp"}, Look: 365 * days, Name: "Geomagnetic index, past year", Org: "GFZ Potsdam", Class: "academic", Home: "https://kp.gfz.de/", Terms: "CC BY 4.0", Once: true, Fetch: kpHistory},
		{ID: "city-month", Feeds: []string{"aqi"}, Look: 29 * days, Name: "City baselines, past month", Org: "Open-Meteo", Class: "open", Home: "https://open-meteo.com/", Terms: "CC BY 4.0, non-commercial", Once: true, Fetch: cityHistory},
		{ID: "ioda-month", Feeds: []string{"ioda"}, Look: 34 * days, Name: "Internet outages, past month", Org: "IODA, Georgia Tech", Class: "academic", Home: "https://ioda.inetintel.cc.gatech.edu/", Terms: "Research and personal use", Once: true, Fetch: fetchIODA(35)},
		{ID: "gdelt-week", Feeds: []string{"gdelt"}, Look: 7 * days, Name: "Coded news events, past week", Org: "The GDELT Project", Class: "academic", Home: "https://www.gdeltproject.org/", Terms: "Free to use, credit GDELT", Once: true, Fetch: gdeltHistory(7 * days)},
		{ID: "gdacs-year", Feeds: []string{"gdacs"}, Look: 364 * days, Name: "Disaster alerts, past year", Org: "United Nations / European Commission", Class: "official", Home: "https://www.gdacs.org/", Terms: "Free to use, credit GDACS", Once: true,
			Fetch: fetchGDACS("TC;FL;VO;DR", 365, 14, "green;orange;red")},
		{ID: "eonet-year", Feeds: []string{"eonet"}, Look: 364 * days, Name: "Natural events, past year", Org: "NASA Goddard", Class: "official", Home: "https://eonet.gsfc.nasa.gov/", Terms: "Public domain", Once: true, Fetch: eonetHistory},
		{ID: "firms-week", Feeds: []string{"firms"}, Look: 6 * days, Then: "firms", Name: "Active fires, past week", Org: "NASA FIRMS", Class: "official", Home: "https://firms.modaps.eosdis.nasa.gov/", Terms: "Free to use, credit NASA FIRMS", Once: true, Fetch: firesWeekly},
	}
	return src
}

// Outlets lists the newsrooms behind the headline feed.
func Outlets() []string {
	out := make([]string, len(outlets))
	for i, o := range outlets {
		out[i] = o.name
	}
	return out
}
