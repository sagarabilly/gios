package sources

import (
	"fmt"
	"slices"
	"time"
)

const (
	minute = time.Minute
	days   = 24 * time.Hour
)

// All lists every scheduled feed. Intervals follow how often each publisher
// updates and what they ask of automated clients, not how fast GIOS could go.
func All() []Source {
	if only == nil {
		return all()
	}
	return slices.DeleteFunc(all(), func(s Source) bool { return !slices.Contains(only, s.ID) })
}

var only []string

// Only limits GIOS to some feeds, for work on one of them.
func Only(ids []string) { only = ids }

func all() []Source {
	firesDaily, firesWeekly := newFIRMS()
	src := []Source{
		// Seismic
		{ID: "usgs", Feeds: []string{"usgs"}, Look: 24 * time.Hour, Name: "USGS earthquakes, live", Org: "US Geological Survey", Class: "official", Home: "https://earthquake.usgs.gov/", Terms: "Public domain", Every: minute,
			Fetch: simple("https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/all_day.geojson", ParseUSGS)},
		{ID: "emsc", Name: "EMSC earthquakes", Org: "European-Mediterranean Seismological Centre", Class: "academic", Home: "https://www.seismicportal.eu/", Terms: "CC BY 4.0", Every: 5 * minute,
			Fetch: simple("https://www.seismicportal.eu/fdsnws/event/1/query?limit=300&minmag=2.5&format=json", ParseEMSC)},
		{ID: "emsc-live", Name: "EMSC earthquakes, live", Org: "European-Mediterranean Seismological Centre", Class: "academic", Home: "https://www.seismicportal.eu/", Terms: "CC BY 4.0", Stream: StreamEMSC},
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
		{ID: "openmeteo", Name: "City weather", Org: "Open-Meteo", Class: "open", Home: "https://open-meteo.com/", Terms: "CC BY 4.0, non-commercial", Every: skies.every, Rev: 1, Fetch: fetchCityWeather},
		{ID: "openmeteo-air", Feeds: []string{"aqi"}, Look: time.Hour, Name: "City air quality", Org: "Open-Meteo / Copernicus CAMS", Class: "open", Home: "https://open-meteo.com/", Terms: "CC BY 4.0, non-commercial", Every: airs.every, Rev: 1, Fetch: newCityAir()},
		{ID: "gfs", Name: "Global weather model", Org: "NOAA GFS via University of Hawaii", Class: "official", Home: "https://www.pacioos.hawaii.edu/", Terms: "Free to use", Every: 3 * time.Hour, Fetch: fetchGFS},
		{ID: "clouds", Name: "Global cloud mosaic", Org: "NOAA nowCOAST", Class: "official", Home: "https://nowcoast.noaa.gov/", Terms: "Public domain", Every: 60 * minute, Fetch: fetchClouds},

		// Flying and the sea
		{ID: "metar", Name: "Airport weather reports", Org: "NOAA Aviation Weather Center", Class: "official", Home: "https://aviationweather.gov/", Terms: "Public domain", Every: 15 * minute, Demand: true, Fetch: fetchReports},
		{ID: "stations", Name: "Airport names", Org: "NOAA Aviation Weather Center", Class: "official", Home: "https://aviationweather.gov/", Terms: "Public domain", Every: 14 * days,
			Fetch: simple(awc+"/data/cache/stations.cache.json.gz", ParseStations)},
		{ID: "sigmet", Name: "Warnings to aircraft", Org: "NOAA Aviation Weather Center, for every state", Class: "official", Home: "https://aviationweather.gov/gfa/#sigmet", Terms: "Public domain", Every: 10 * minute, Demand: true, Fetch: fetchSigmets},
		{ID: "faa", Name: "US airport delays", Org: "US Federal Aviation Administration", Class: "official", Home: "https://nasstatus.faa.gov/", Terms: "Public domain", Every: 10 * minute, Demand: true,
			Fetch: simple("https://nasstatus.faa.gov/api/airport-status-information", ParseFAA)},
		{ID: "buoys", Name: "Ocean buoys", Org: "NOAA National Data Buoy Center", Class: "official", Home: "https://www.ndbc.noaa.gov/", Terms: "Public domain", Every: 30 * minute, Demand: true,
			Fetch: simple("https://www.ndbc.noaa.gov/data/latest_obs/latest_obs.txt", ParseBuoys)},
		{ID: "gauges", Name: "Tide gauges", Org: "IOC of UNESCO / Flanders Marine Institute", Class: "academic", Home: "https://www.ioc-sealevelmonitoring.org/", Terms: "Credit VLIZ and IOC; not quality checked", Every: 7 * days,
			Fetch: simple("https://www.ioc-sealevelmonitoring.org/service.php?query=stationlist&showall=a&output=general", ParseGauges)},

		// The planet's slow numbers
		{ID: "co2", Name: "Carbon dioxide at Mauna Loa", Org: "NOAA Global Monitoring Laboratory", Class: "official", Home: "https://gml.noaa.gov/ccgg/trends/", Terms: "Public domain", Every: 24 * time.Hour,
			Fetch: simple("https://gml.noaa.gov/webdata/ccgg/trends/co2/co2_daily_mlo.csv", ParseCO2)},
		{ID: "ch4", Name: "Methane, world average", Org: "NOAA Global Monitoring Laboratory", Class: "official", Home: "https://gml.noaa.gov/ccgg/trends_ch4/", Terms: "Public domain", Every: 7 * days,
			Fetch: simple("https://gml.noaa.gov/webdata/ccgg/trends/ch4/ch4_mm_gl.csv", ParseCH4)},
		{ID: "ice", Name: "Sea ice, both poles", Org: "NOAA / National Snow and Ice Data Center", Class: "official", Home: "https://nsidc.org/sea-ice-today", Terms: "Free to use, credit NSIDC", Every: 24 * time.Hour, Fetch: fetchIce},
		{ID: "nino", Name: "El Niño watch", Org: "NOAA Climate Prediction Center", Class: "official", Home: "https://www.cpc.ncep.noaa.gov/", Terms: "Public domain", Every: 24 * time.Hour,
			Fetch: simple("https://www.cpc.ncep.noaa.gov/data/indices/wksst9120.for", ParseNino)},
		{ID: "warming", Name: "Global temperature", Org: "NASA GISS and UK Met Office", Class: "official", Home: "https://data.giss.nasa.gov/gistemp/", Terms: "Public domain; Open Government Licence", Every: 3 * days, Fetch: fetchWarming},
		{ID: "volcanoes", Name: "Every volcano of the last 12,000 years", Org: "Smithsonian Global Volcanism Program", Class: "academic", Home: "https://volcano.si.edu/", Terms: "Credit Global Volcanism Program", Every: 30 * days,
			Fetch: simple("https://webservices.volcano.si.edu/geoserver/GVP-VOTW/ows?service=WFS&version=2.0.0&request=GetFeature&typeName=GVP-VOTW:Smithsonian_VOTW_Holocene_Volcanoes&outputFormat=application%2Fjson", ParseVolcanoes)},
		{ID: "cameras", Name: "Volcano cameras", Org: "US Geological Survey", Class: "official", Home: "https://volcview.wr.usgs.gov/", Terms: "Public domain", Every: 60 * minute, Demand: true,
			Fetch: simple("https://volcview.wr.usgs.gov/ashcam-api/webcamApi/webcams", ParseCameras)},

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
		{ID: "outlook27", Name: "27-day space weather outlook", Org: "NOAA Space Weather Prediction Center", Class: "official", Home: "https://www.swpc.noaa.gov/", Terms: "Public domain", Every: 12 * time.Hour,
			Fetch: simple("https://services.swpc.noaa.gov/text/27-day-outlook.txt", ParseOutlook27)},
		{ID: "regions", Name: "Sunspot groups", Org: "NOAA Space Weather Prediction Center", Class: "official", Home: "https://www.swpc.noaa.gov/", Terms: "Public domain", Every: 6 * time.Hour,
			Fetch: simple("https://services.swpc.noaa.gov/json/solar_regions.json", ParseRegions)},
		{ID: "launches", Name: "Rocket launches", Org: "The Space Devs", Class: "open", Home: "https://thespacedevs.com/", Terms: "Free to use, credit The Space Devs", Every: 60 * minute, Demand: true,
			Fetch: simple("https://ll.thespacedevs.com/2.3.0/launches/upcoming/?limit=14&mode=normal", ParseLaunches)},
		{ID: "epic", Name: "The whole Earth from 1.5 million km", Org: "NASA EPIC on NOAA's DSCOVR", Class: "official", Home: "https://epic.gsfc.nasa.gov/", Terms: "Public domain", Every: 6 * time.Hour, Demand: true,
			Fetch: simple("https://epic.gsfc.nasa.gov/api/natural", ParseEPIC)},
		{ID: "celestrak", Name: "Satellite orbits", Org: "CelesTrak", Class: "open", Home: "https://celestrak.org/", Terms: "Free to use", Every: 8 * time.Hour, Fetch: fetchSatellites},

		// Society
		{ID: "news", Name: fmt.Sprintf("Headlines from %d newsrooms", len(Outlets())), Org: "Public broadcasters and newspapers", Class: "media", Home: "", Terms: "Headline and link only", Every: 10 * minute, Fetch: newHeadlines()},
		{ID: "gdelt", Feeds: []string{"gdelt"}, Look: 24 * time.Hour, Name: "Coded news events", Org: "The GDELT Project", Class: "academic", Home: "https://www.gdeltproject.org/", Terms: "Free to use, credit GDELT", Every: 5 * minute, Fetch: newGDELT(30 * time.Hour)},
		{ID: "ioda", Feeds: []string{"ioda"}, Look: 3 * days, Name: "Internet outages", Org: "IODA, Georgia Tech", Class: "academic", Home: "https://ioda.inetintel.cc.gatech.edu/", Terms: "All rights reserved by Georgia Tech, made for research", Every: 15 * minute, Fetch: fetchIODA(3)},
		{ID: "who", Feeds: []string{"who"}, Look: 600 * days, Name: "Disease Outbreak News", Org: "World Health Organization", Class: "official", Home: "https://www.who.int/", Terms: "CC BY-NC-SA 3.0 IGO", Every: 6 * time.Hour,
			Fetch: simple("https://www.who.int/api/news/diseaseoutbreaknews?$orderby=PublicationDateAndTime%20desc&$top=100&$select=Title,PublicationDateAndTime,ItemDefaultUrl,DonId", ParseWHO)},
		{ID: "advice", Name: "Travel advice", Org: "US Department of State and UK Foreign Office", Class: "official", Home: "https://www.gov.uk/foreign-travel-advice", Terms: "Public domain; Open Government Licence v3.0", Every: 6 * time.Hour, Fetch: fetchAdvice},
		{ID: "displaced", Name: "Refugees and displaced people", Org: "UN Refugee Agency (UNHCR)", Class: "official", Home: "https://www.unhcr.org/refugee-statistics/", Terms: "CC BY 4.0", Every: 30 * days, Fetch: fetchDisplaced},
		{ID: "kev", Name: "Software holes in active use", Org: "US Cybersecurity and Infrastructure Security Agency", Class: "official", Home: "https://www.cisa.gov/known-exploited-vulnerabilities-catalog", Terms: "CC0", Every: 6 * time.Hour,
			Fetch: simple("https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json", ParseKEV)},
		{ID: "wiki", Name: "What the world is reading", Org: "Wikipedia (English)", Class: "open", Home: "https://en.wikipedia.org/", Terms: "CC BY-SA 4.0", Every: 3 * time.Hour, Demand: true, Fetch: fetchWikipedia},
		{ID: "worldbank", Name: "Population and economy", Org: "World Bank", Class: "official", Home: "https://data.worldbank.org/", Terms: "CC BY 4.0", Every: 7 * 24 * time.Hour, Rev: 4, Fetch: fetchWorldBank},
	}
	src = append(src, marketFeeds()...)
	src = append(src, economyFeeds()...)
	src = append(src, shipFeeds()...)
	src = append(src, flightFeeds()...)
	src = append(src, powerFeeds()...)
	src = append(src, serviceFeeds()...)
	src = append(src, peopleFeeds()...)
	src = append(src, makingFeeds()...)
	return append(src,
		// History, fetched once so the timeline and baselines work on day one.
		// A spell already under way when a record opens has an unknown start, so
		// some of these claim a day less than they fetch.
		Source{ID: "usgs-year", Feeds: []string{"usgs"}, Look: 365 * days, Name: "Earthquakes, past year", Org: "US Geological Survey", Class: "official", Home: "https://earthquake.usgs.gov/", Terms: "Public domain", Once: true, Fetch: usgsHistory},
		Source{ID: "kp-year", Feeds: []string{"kp"}, Look: 365 * days, Name: "Geomagnetic index, past year", Org: "GFZ Potsdam", Class: "academic", Home: "https://kp.gfz.de/", Terms: "CC BY 4.0", Once: true, Fetch: kpHistory},
		Source{ID: "city-month", Feeds: []string{"aqi"}, Look: 29 * days, Then: "openmeteo-air", Name: "City baselines, past month", Org: "Open-Meteo", Class: "open", Home: "https://open-meteo.com/", Terms: "CC BY 4.0, non-commercial", Once: true, Fetch: cityHistory},
		Source{ID: "ioda-month", Feeds: []string{"ioda"}, Look: 34 * days, Name: "Internet outages, past month", Org: "IODA, Georgia Tech", Class: "academic", Home: "https://ioda.inetintel.cc.gatech.edu/", Terms: "All rights reserved by Georgia Tech, made for research", Once: true, Fetch: fetchIODA(35)},
		Source{ID: "gdelt-week", Feeds: []string{"gdelt"}, Look: 7 * days, Name: "Coded news events, past week", Org: "The GDELT Project", Class: "academic", Home: "https://www.gdeltproject.org/", Terms: "Free to use, credit GDELT", Once: true, Rev: newsRule, Fetch: gdeltHistory(7 * days)},
		Source{ID: "gdacs-year", Feeds: []string{"gdacs"}, Look: 364 * days, Name: "Disaster alerts, past year", Org: "United Nations / European Commission", Class: "official", Home: "https://www.gdacs.org/", Terms: "Free to use, credit GDACS", Once: true,
			Fetch: fetchGDACS("TC;FL;VO;DR", 365, 14, "green;orange;red")},
		Source{ID: "eonet-year", Feeds: []string{"eonet"}, Look: 364 * days, Name: "Natural events, past year", Org: "NASA Goddard", Class: "official", Home: "https://eonet.gsfc.nasa.gov/", Terms: "Public domain", Once: true, Fetch: eonetHistory},
		Source{ID: "firms-week", Feeds: []string{"firms"}, Look: 6 * days, Then: "firms", Name: "Active fires, past week", Org: "NASA FIRMS", Class: "official", Home: "https://firms.modaps.eosdis.nasa.gov/", Terms: "Free to use, credit NASA FIRMS", Once: true, Fetch: firesWeekly},
	)
}

// Outlets lists the newsrooms behind the headline feed.
func Outlets() []string {
	var out []string
	for _, o := range outlets {
		if !slices.Contains(out, o.name) {
			out = append(out, o.name)
		}
	}
	return out
}
