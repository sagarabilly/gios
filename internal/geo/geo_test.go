package geo

import (
	"math"
	"slices"
	"strings"
	"testing"
)

var db = func() *DB {
	d, err := Load()
	if err != nil {
		panic(err)
	}
	return d
}()

func TestDistanceAndBearing(t *testing.T) {
	// Jakarta to Tokyo is about 5,780 km on a heading a little east of north.
	if d := Km(-6.2, 106.85, 35.68, 139.69); math.Abs(d-5780) > 30 {
		t.Errorf("Jakarta to Tokyo %.0f km", d)
	}
	if d := Km(0, 179.5, 0, -179.5); math.Abs(d-111.2) > 0.5 {
		t.Errorf("across the date line %.1f km", d)
	}
	if b := Bearing(0, 0, 0, 10); math.Abs(b-90) > 1e-9 {
		t.Errorf("due east is %v", b)
	}
	if AngleDiff(350, 10) != 20 || AngleDiff(90, 270) != 180 {
		t.Error("angle difference must wrap")
	}
	if Compass(0) != "N" || Compass(359) != "N" || Compass(225) != "SW" {
		t.Error("compass names")
	}
	if s := CapShare(math.Pi * EarthKm); math.Abs(s-1) > 1e-9 {
		t.Errorf("the whole Earth is %v of itself", s)
	}
}

func TestWhereabouts(t *testing.T) {
	for want, at := range map[string][2]float64{
		"near Tamale, Ghana":            {9.41, -0.84},
		"10 km N of Yakutsk, Russia":    {62.12, 129.73},
		"0.0°N 140.0°W":                 {0, -140},
		"63 km WNW of Yegyi, Ghana":     {8.4, -1.2},
		"25 km WSW of Sorocaba, Brazil": {-23.55, -47.7},
	} {
		if got := db.Whereabouts(at[0], at[1]); got != want {
			t.Errorf("%v is %q, want %q", at, got, want)
		}
	}
	if at, km := db.NearestSpot(-17.6, 133.4, "AUS"); at.ISO3 != "AUS" || km > 700 || km < 300 {
		t.Errorf("in the Northern Territory: %.0f km from %v", km, at)
	}
	if _, km := db.NearestSpot(-75, 0, "ATA"); !math.IsInf(km, 1) {
		t.Errorf("a town in Antarctica, %.0f km away", km)
	}
	if len(db.spots) < 6000 || len(db.spotsOf) < 200 {
		t.Errorf("%d towns in %d countries", len(db.spots), len(db.spotsOf))
	}
}

func TestCountryLookup(t *testing.T) {
	for _, c := range []struct {
		lat, lon float64
		want     string
	}{{-6.2, 106.85, "IDN"}, {35.68, 139.69, "JPN"}, {38.9, -77.03, "USA"}, {28.6, 77.2, "IND"}, {9.03, 38.74, "ETH"}, {55.75, 37.6, "RUS"}, {-29.6, 28.2, "LSO"}} {
		if got := db.At(c.lat, c.lon); got == nil || got.ISO3 != c.want {
			t.Errorf("%v,%v is %v, want %s", c.lat, c.lon, got, c.want)
		}
	}
	if c := db.At(0, -140); c != nil {
		t.Errorf("mid-Pacific is in %s", c.Name)
	}
	if c := db.ByISO3("AUS"); c.Name != "Australia" {
		t.Errorf("AUS resolved to %s", c.Name)
	}
	// People look for South Korea, while a source may write the formal name.
	for iso, names := range map[string][]string{
		"KOR": {"South Korea", "Republic of Korea"}, "PRK": {"North Korea", "Dem. Rep. Korea"}, "RUS": {"Russia", "Russian Federation"}, "LAO": {"Laos", "Lao PDR"},
		"CZE": {"Czechia", "Czech Republic"}, "SWZ": {"Eswatini", "Kingdom of eSwatini"}, "COG": {"Republic of the Congo", "Congo"}, "SSD": {"South Sudan", "S. Sudan"},
	} {
		if c := db.ByISO3(iso); c.Name != names[0] {
			t.Errorf("%s is called %s", iso, c.Name)
		}
		for _, n := range names {
			if c := db.ByName(n); c == nil || c.ISO3 != iso {
				t.Errorf("%q is %v", n, c)
			}
		}
	}
	for iso := range everyday {
		if db.ByISO3(iso) == nil {
			t.Errorf("no country has the code %s", iso)
		}
	}
	if s := db.ByISO3("SSD").Short; s != "South Sudan" {
		t.Errorf("a name that is short already became %q", s)
	}
	if c := db.ByFIPS("IS"); c == nil || c.ISO3 != "ISR" {
		t.Error("GDELT's code for Israel is unmapped")
	}
	// Offshore Miyagi: at sea, nearest coast Japan.
	c, km := db.Near(38.2, 142.5, 300)
	if c == nil || c.ISO3 != "JPN" || km < 40 || km > 130 {
		t.Errorf("offshore Miyagi: %v at %.0f km", c, km)
	}
	if c, _ := db.Near(0, -140, 300); c != nil {
		t.Errorf("remote ocean matched %s", c.Name)
	}
}

func TestAnyCountryCanBeWatched(t *testing.T) {
	db, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Watch([]string{"MYS", "IDN", "MYS", "SGP"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(db.Added(), " "); got != "MYS SGP" { // Indonesia is there anyway
		t.Errorf("added %q", got)
	}
	if n := len(db.Cities()); n != 276+12+1 || len(db.Watched()) != 25 {
		t.Errorf("%d cities in %d countries", n, len(db.Watched()))
	}
	if c, km := db.NearestCity(3.1, 101.7); c == nil || c.Name != "Kuala Lumpur" || km > 20 {
		t.Errorf("nearest to Kuala Lumpur: %v, %.0f km", c, km)
	}
	for _, wrong := range [][]string{{"XXX"}, {"ATA"}, {"MYS", "SGP", "THA", "VNM", "PHL", "NOR", "CHL", "NZL", "ESP"}} {
		if err := db.Watch(wrong); err == nil {
			t.Errorf("%v was accepted", wrong)
		}
	}
	if len(db.Added()) != 2 {
		t.Errorf("a refused list changed the old one to %v", db.Added())
	}
	if db.Watch(nil); len(db.Cities()) != 276 || db.City(1735161) == nil {
		t.Errorf("%d cities after taking them back, and Kuala Lumpur is %v", len(db.Cities()), db.City(1735161))
	}
}

func TestZonesNameACountry(t *testing.T) {
	for zone, iso := range map[string]string{"Asia/Jakarta": "IDN", "Europe/Berlin": "DEU", "Asia/Calcutta": "IND", "Asia/Kolkata": "IND", "Asia/Saigon": "VNM", "Europe/Kiev": "UKR", "Europe/Kyiv": "UKR", "Asia/Singapore": "SGP", "America/Buenos_Aires": "ARG", "Africa/Nairobi": "KEN", "America/Toronto": "CAN"} {
		if got := db.Zones()[zone]; got != iso {
			t.Errorf("%s is the clock of %q, want %s", zone, got, iso)
		}
	}
}

func TestTownsLieInTheirCountry(t *testing.T) {
	n, off := 0, 0
	for iso, l := range db.towns {
		if len(l) > 12 || db.ByISO3(iso) == nil {
			t.Errorf("%s has %d cities", iso, len(l))
		}
		seen := map[string]bool{}
		for i, c := range l {
			n++
			if c.Capital && i > 0 || c.TZ == "" || c.Name == "" || seen[c.Name] {
				t.Errorf("%s: something is wrong with %+v", iso, c)
			}
			seen[c.Name] = true
			if x, _ := db.Near(c.Lat, c.Lon, 40); x == nil || x.ISO3 != iso {
				off++ // borders are drawn coarsely, and some islands not at all
			}
		}
	}
	if len(db.towns) < 230 || n < 1800 || off > n/40 {
		t.Errorf("%d cities in %d countries, %d of them elsewhere by the map", n, len(db.towns), off)
	}
}

// TestWhichCountriesAreWatched: the ten with the most people and the rest of the
// G20, each with twelve cities.
func TestWhichCountriesAreWatched(t *testing.T) {
	want := map[string]bool{}
	for _, iso := range append([]string{"IND", "CHN", "USA", "IDN", "PAK", "NGA", "BRA", "BGD", "RUS", "ETH"}, G20...) {
		want[iso] = true
	}
	if len(G20) != 19 || len(want) != 23 || len(Theatres) != 23 || len(db.Cities()) != 276 {
		t.Fatalf("%d of the G20, %d countries of %d, %d cities", len(G20), len(Theatres), len(want), len(db.Cities()))
	}
	for iso := range want {
		if !slices.Contains(Theatres, iso) {
			t.Errorf("%s is missing", iso)
		}
	}
	for _, iso := range Theatres {
		cs := db.CitiesOf(iso)
		if len(cs) != 12 || !cs[0].Capital {
			t.Errorf("%s: %d cities, capital first: %v", iso, len(cs), len(cs) > 0 && cs[0].Capital)
		}
		for _, c := range cs {
			if c.Name == "Shenzhen" {
				continue // its centre sits on the Hong Kong line at this map scale
			}
			if n, km := db.Near(c.Lat, c.Lon, 30); n == nil || n.ISO3 != iso {
				t.Errorf("%s is placed in %v (%.0f km)", c.Name, n, km)
			}
		}
	}
}

func TestMentions(t *testing.T) {
	for _, c := range []struct{ text, iso, name string }{
		{"Strong quake hits Indonesia's Sulawesi", "IDN", ""},
		{"Funeral held in Tehran after strike", "IRN", "Tehran"},
		{"Russia and Ukraine accuse each other of violating ceasefire", "RUS", "Russia"},
		{"Heat wave ravages much of Brazil this Christmas", "BRA", "Brazil"},
		{"US plan to deport refugees", "USA", "United States"},
		{"Ethiopia’s Abiy warns Sudan’s paramilitary RSF", "ETH", "Ethiopia"},
		{"Flooding in New York City closes subway", "USA", "New York"},
		{"Trains stop in Dusseldorf", "DEU", "Düsseldorf"}, // with and without the dots
		{"Trains stop in Düsseldorf", "DEU", "Düsseldorf"},
		{"Zürich votes on New Year's fireworks", "CHE", "Zurich"},
		{"Texas Muslims on edge", "USA", "Texas"},
		{"Fire in Ontario leaves two dead", "CAN", "Ontario"},
		{"Quebec tables its budget", "CAN", "Quebec"},
		{"Bali airport handles 610,672 passengers", "IDN", "Bali"},
		{"Valencia rebuilds after the floods", "ESP", "Valencia"},
		{"Friendships, fathers and sons – Caliban's Sydney-Hobart journey", "AUS", "Sydney"},
		{"US-Cuba: A history of tensions between two neighbours", "USA", "United States"},
		{"U.K., Israel committed to 'more constructive' relations", "GBR", "United Kingdom"},
		{"Damage and destruction at Cuban site after US strikes", "CUB", "Cuba"},
		{"S. Korea voices hope for peaceful resolution after U.S. strikes on Cuba", "KOR", "South Korea"},
		{"South Sudanese refugee honoured as ‘Poet of the Year’ in Kenya", "SSD", "South Sudan"},
		{"Boko Haram attacks kill 56 in Chad", "TCD", "Chad"},
		{"Inner Mongolian herders move south", "CHN", "China"},
	} {
		m := db.Mentions(c.text, "")
		if len(m) == 0 || m[0].ISO3 != c.iso || (c.name != "" && m[0].Name != c.name) {
			t.Errorf("%q: %+v", c.text, m)
		}
	}
	for _, s := range []string{
		"The president told us to wait", "A nice day for reading by the lake", "Stocks rise on strong earnings",
		"Milei pledges US$120-billion ‘shield’ against 2027 election turmoil", "Jordan and Chad named coaches of the year", "Snow squalls off Georgian Bay",
		// Real headlines whose words are places too, though not the ones that are meant.
		"Nancy Guthrie's daughter speaks", "Toyota and Nissan set to begin hybrid system supply talks", "Metro Jaya Police rescue 30 human trafficking victims in 2026",
		"Beyond The Valley cancels first two days due to extreme weather", "Tropical Storm Douglas", "Iran-backed fighters withdraw", "How Latin America can turn its state companies into cash cows",
		"Storm forms in the Gulf of Mexico", "Clint Eastwood, Hollywood star and director, dies at 96", "Georgia's surrogacy industry is booming, but at what cost?",
		"PM Shehbaz assures AJK of Centre's support amid heavy snowfall", "Crans-Montana fire: One year on", "Steven Rogers-Irvine charged with murder", "Man killed after kayak flips on Central Coast",
	} {
		if m := db.Mentions(s, ""); len(m) != 0 {
			t.Errorf("%q should name no place, got %+v", s, m)
		}
	}
	// A newsroom means the places of its own country.
	for _, c := range []struct{ text, home, iso, name string }{
		{"Punjab CM says students to get laptops", "PAK", "PAK", "Punjab"},
		{"Punjab farmers march on Delhi", "IND", "IND", "Punjab"},
		{"Punjab farmers march", "", "PAK", "Punjab"}, // the larger of the two
		{"Victoria braces for catastrophic fire danger", "AUS", "AUS", "Victoria"},
		{"Darwin tidies up after the cyclone", "AUS", "AUS", "Darwin"},
		{"Violence in Plateau, 40 dead", "NGA", "NGA", "Plateau"},
		{"Iran condemns the strike", "PAK", "IRN", "Iran"},
		{"Nice weather for Reading", "GBR", "", ""}, // not even at home
	} {
		m := db.Mentions(c.text, c.home)
		if c.iso == "" && len(m) == 0 {
			continue
		}
		if len(m) == 0 || m[0].ISO3 != c.iso || m[0].Name != c.name {
			t.Errorf("%q from %s: %+v", c.text, c.home, m)
		}
	}
}

// TestAreas: the lists that weather services add to their warnings hold nothing
// but places of their own country.
func TestAreas(t *testing.T) {
	for _, c := range []struct{ text, iso, province string }{
		{"Victoria", "AUS", "Victoria"}, {"Western Australia", "AUS", "Western Australia"}, {"Northern Rivers", "AUS", ""},
		{"Hail", "SAU", "Ha'il"}, {"Asir", "SAU", "Asir"}, {"Jowf", "SAU", "Al Jawf"}, {"Makkah", "SAU", "Mecca"}, {"Eastern region", "SAU", "Eastern Province"},
		{"Emilia e Romagna", "ITA", "Emilia-Romagna"}, {"Puglia", "ITA", "Apulia"}, {"Valle d'Aosta", "ITA", "Aosta Valley"},
		{"Pyrénées-Atlantiques; Landes; Gironde", "FRA", "Nouvelle-Aquitaine"}, {"Nice", "FRA", "Provence-Alpes-Côte d'Azur"}, {"Haute-Corse", "FRA", "Corsica"},
		{"Gemeinde Hinterzarten; Stadt Triberg im Schwarzwald; Stadt Freiburg", "DEU", "Baden-Württemberg"}, {"Stadt Nürnberg", "DEU", "Bavaria"},
		{"Highlands & Eilean Siar | Grampian", "GBR", "Scotland"}, {"Wales", "GBR", "Wales"}, {"Yorkshire & Humber", "GBR", "England"},
		{"City of Tshwane", "ZAF", "Gauteng"}, {"West Rand", "ZAF", "Gauteng"}, {"Mountainous areas of Sokcho", "KOR", "Gangwon"}, {"SALTA", "ARG", "Salta"},
		{"Republic of North Ossetia-Alania", "RUS", "North Ossetia-Alania"}, {"Kemerovo Region", "RUS", "Kemerovo"}, {"Tuva Republic", "RUS", "Tuva"}, {"Moscow Region", "RUS", "Moscow"},
		{"Yellowknife Region", "CAN", "Northwest Territories"}, {"Queens County P.E.I.", "CAN", "Prince Edward Island"}, {"Nunavut", "CAN", "Nunavut"},
	} {
		m := db.Areas(c.text, c.iso)
		if c.province == "" && len(m) == 0 {
			continue
		}
		for _, x := range m {
			if x.Province != c.province || x.ISO3 != c.iso {
				t.Errorf("%s in %s lies in %s", c.text, c.iso, x.Province)
			}
		}
		if len(m) == 0 {
			t.Errorf("%s in %s was not found", c.text, c.iso)
		}
	}
}
