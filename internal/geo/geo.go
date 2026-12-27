// Package geo answers "where is this?" without calling anyone: great-circle
// maths, point-in-country lookup, the theatre cities and a headline gazetteer.
package geo

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"unicode"
)

const EarthKm = 6371.0088

func rad(d float64) float64 { return d * math.Pi / 180 }
func deg(r float64) float64 { return r * 180 / math.Pi }

// Km is the great-circle distance between two points.
func Km(lat1, lon1, lat2, lon2 float64) float64 {
	dLat, dLon := rad(lat2-lat1), rad(lon2-lon1)
	a := math.Pow(math.Sin(dLat/2), 2) + math.Cos(rad(lat1))*math.Cos(rad(lat2))*math.Pow(math.Sin(dLon/2), 2)
	return 2 * EarthKm * math.Asin(math.Min(1, math.Sqrt(a)))
}

// Bearing is the initial compass bearing from the first point to the second.
func Bearing(lat1, lon1, lat2, lon2 float64) float64 {
	y := math.Sin(rad(lon2-lon1)) * math.Cos(rad(lat2))
	x := math.Cos(rad(lat1))*math.Sin(rad(lat2)) - math.Sin(rad(lat1))*math.Cos(rad(lat2))*math.Cos(rad(lon2-lon1))
	return math.Mod(deg(math.Atan2(y, x))+360, 360)
}

// AngleDiff is the unsigned difference between two bearings, 0 to 180.
func AngleDiff(a, b float64) float64 {
	d := math.Mod(math.Abs(a-b), 360)
	if d > 180 {
		return 360 - d
	}
	return d
}

var rose = [...]string{"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE", "S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW"}

// Compass names a bearing.
func Compass(b float64) string { return rose[int(math.Mod(b+11.25, 360)/22.5)] }

// CapShare is the fraction of the Earth's surface within r km of a point.
func CapShare(r float64) float64 { return (1 - math.Cos(math.Min(math.Pi, r/EarthKm))) / 2 }

// Country is one Natural Earth admin-0 unit.
type Country struct {
	ID     int     `json:"id"`
	ISO3   string  `json:"iso3"`
	ISO2   string  `json:"iso2"`
	FIPS   string  `json:"fips"`
	Name   string  `json:"name"`
	Short  string  `json:"short"`
	Region string  `json:"region"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Rank   int     `json:"rank"`
	Pop    int64   `json:"pop"`

	Polys [][][][2]float64 `json:"polys,omitempty"`
	boxes [][4]float64
}

// City is a place whose weather and air can be followed.
type City struct {
	ID      int     `json:"id"`
	Name    string  `json:"name"`
	ISO3    string  `json:"iso3"`
	Admin   string  `json:"admin"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Pop     int64   `json:"pop"`
	Elev    float64 `json:"elev"`
	TZ      string  `json:"tz"`
	Capital bool    `json:"capital"`
}

// Theatres are the countries that every copy watches, most populous first. The
// reader can add others.
var Theatres = []string{"IND", "CHN", "USA", "IDN", "PAK", "NGA", "BRA", "BGD", "RUS", "ETH", "MEX", "JPN"}

//go:embed data/countries.json.gz
var countriesGz []byte

//go:embed data/cities.json
var citiesJSON []byte

//go:embed data/towns.json.gz
var townsGz []byte

//go:embed data/spots.json.gz
var spotsGz []byte

//go:embed data/gazetteer.json.gz
var gazetteerGz []byte

type vertex struct {
	lat, lon float64
	c        *Country
}

type place struct {
	Name     string
	Lat, Lon float64
	ISO3     string
	Type     byte // 'c' city, 'a' province, 'n' nation
}

// Spot is a town that serves to say where something is.
type Spot struct {
	Name     string
	Lat, Lon float64
	ISO3     string
}

// DB is the loaded geography. Only the list of watched countries can change
// after Load.
type DB struct {
	Countries []*Country
	iso3      map[string]*Country
	iso2      map[string]*Country
	fips      map[string]*Country
	name      map[string]*Country
	city      map[int]*City
	towns     map[string][]City // of every country, capital first
	spots     []Spot            // sorted by country
	spotsOf   map[string][]Spot
	zones     map[string]string
	watch     atomic.Pointer[watch]
	coast     map[[2]int][]vertex // 2-degree cells
	places    map[string]place
	maxWords  int
}

func gunzip(b []byte, v any) error {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

const cellDeg = 2.0

func cellOf(lat, lon float64) [2]int {
	return [2]int{int(math.Floor(lat / cellDeg)), int(math.Floor(lon / cellDeg))}
}

// Load parses the embedded datasets and builds the lookup indexes.
func Load() (*DB, error) {
	db := &DB{
		iso3: map[string]*Country{}, iso2: map[string]*Country{}, fips: map[string]*Country{}, name: map[string]*Country{},
		city: map[int]*City{}, towns: map[string][]City{}, coast: map[[2]int][]vertex{}, places: map[string]place{},
	}
	if err := gunzip(countriesGz, &db.Countries); err != nil {
		return nil, err
	}
	for _, c := range db.Countries {
		// Small territories share their parent's code; the parent wins.
		if old := db.iso3[c.ISO3]; old == nil || c.Pop > old.Pop {
			db.iso3[c.ISO3] = c
			if c.ISO2 != "" {
				db.iso2[c.ISO2] = c
			}
		}
		if c.FIPS != "" && db.fips[c.FIPS] == nil {
			db.fips[c.FIPS] = c
		}
		db.name[Fold(c.Name)] = c
		db.name[Fold(c.Short)] = c
		for _, poly := range c.Polys {
			box := [4]float64{90, 180, -90, -180}
			for i, p := range poly[0] {
				box[0], box[1] = math.Min(box[0], p[1]), math.Min(box[1], p[0])
				box[2], box[3] = math.Max(box[2], p[1]), math.Max(box[3], p[0])
				if i%2 == 0 {
					k := cellOf(p[1], p[0])
					db.coast[k] = append(db.coast[k], vertex{p[1], p[0], c})
				}
			}
			c.boxes = append(c.boxes, box)
		}
	}
	for iso, name := range everyday {
		c := db.iso3[iso]
		c.Name, db.name[Fold(name)] = name, c
	}
	db.iso3["USA"].Short = "United States"
	for _, c := range db.Countries {
		if len([]rune(c.Name)) <= 14 {
			c.Short = c.Name // "South Sudan" needs no "S. Sudan"
		}
	}
	// Codes GDELT uses that Natural Earth leaves blank.
	for code, iso := range map[string]string{"IS": "ISR", "NO": "NOR", "WE": "PSE", "GZ": "PSE", "OD": "SSD"} {
		db.fips[code] = db.iso3[iso]
	}
	var first, more []City
	if err := json.Unmarshal(citiesJSON, &first); err != nil {
		return nil, err
	}
	if err := gunzip(townsGz, &more); err != nil {
		return nil, err
	}
	for _, c := range append(first, more...) {
		db.city[c.ID] = &c
		db.towns[c.ISO3] = append(db.towns[c.ISO3], c)
	}
	db.zones = zonesOf(db.towns)
	if err := db.loadSpots(); err != nil {
		return nil, err
	}
	if err := db.Watch(nil); err != nil {
		return nil, err
	}
	return db, db.loadGazetteer()
}

func (db *DB) ByISO3(s string) *Country { return db.iso3[s] }
func (db *DB) ByISO2(s string) *Country { return db.iso2[strings.ToUpper(s)] }
func (db *DB) ByFIPS(s string) *Country { return db.fips[s] }
func (db *DB) ByName(s string) *Country { return db.name[Fold(s)] }
func (db *DB) City(id int) *City        { return db.city[id] }

// CitiesOf lists the cities of a country that can be followed, capital first.
func (db *DB) CitiesOf(iso3 string) []City { return db.towns[iso3] }

// Browsers still call some time zones by their older names.
var oldZones = map[string]string{
	"Asia/Kolkata": "Asia/Calcutta", "Asia/Ho_Chi_Minh": "Asia/Saigon", "Asia/Kathmandu": "Asia/Katmandu", "Asia/Yangon": "Asia/Rangoon", "Europe/Kyiv": "Europe/Kiev",
	"America/Argentina/Buenos_Aires": "America/Buenos_Aires", "America/Nuuk": "America/Godthab", "Atlantic/Faroe": "Atlantic/Faeroe", "Africa/Asmara": "Africa/Asmera",
	"Pacific/Chuuk": "Pacific/Truk", "Pacific/Pohnpei": "Pacific/Ponape", "America/Argentina/Cordoba": "America/Cordoba", "America/Indiana/Indianapolis": "America/Indianapolis",
}

func zonesOf(towns map[string][]City) map[string]string {
	out, most := map[string]string{}, map[string]int64{}
	for iso, l := range towns {
		for _, c := range l {
			if out[c.TZ] == "" || c.Pop > most[c.TZ] {
				out[c.TZ], most[c.TZ] = iso, c.Pop
			}
		}
	}
	for name, old := range oldZones {
		if out[name] != "" {
			out[old] = out[name]
		} else if out[old] != "" {
			out[name] = out[old]
		}
	}
	return out
}

// Zones tells which country lives by each time zone, so that the window can
// guess where the reader is without asking anybody.
func (db *DB) Zones() map[string]string { return db.zones }

// Spare is how many countries can be added. Open-Meteo gives away 10,000
// answers a day, and the cities of twenty countries need most of them.
const Spare = 8

type watch struct {
	added, all []string
	cities     []City
}

// Watch replaces the countries that are watched besides the Theatres.
func (db *DB) Watch(more []string) error {
	w := &watch{all: slices.Clone(Theatres)}
	for _, iso := range more {
		if slices.Contains(w.all, iso) {
			continue
		}
		c := db.ByISO3(iso)
		if c == nil {
			return fmt.Errorf("GIOS knows no country %q", iso)
		}
		if len(db.towns[iso]) == 0 {
			return fmt.Errorf("GIOS knows no city of %s", c.Name)
		}
		w.added, w.all = append(w.added, iso), append(w.all, iso)
	}
	if len(w.added) > Spare {
		return fmt.Errorf("no more than %d countries can be added, because the free weather service sets a limit", Spare)
	}
	for _, iso := range w.all {
		w.cities = append(w.cities, db.towns[iso]...)
	}
	db.watch.Store(w)
	return nil
}

// Watched lists the watched countries, the Theatres first. Added lists only
// the others, and Cities the cities of all of them.
func (db *DB) Watched() []string { return db.watch.Load().all }
func (db *DB) Added() []string   { return db.watch.Load().added }
func (db *DB) Cities() []City    { return db.watch.Load().cities }

func inRing(lat, lon float64, ring [][2]float64) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		if (ring[i][1] > lat) != (ring[j][1] > lat) &&
			lon < (ring[j][0]-ring[i][0])*(lat-ring[i][1])/(ring[j][1]-ring[i][1])+ring[i][0] {
			in = !in
		}
	}
	return in
}

// At returns the country containing a point, or nil at sea.
func (db *DB) At(lat, lon float64) *Country {
	for _, c := range db.Countries {
		for i, b := range c.boxes {
			if lat < b[0] || lat > b[2] || lon < b[1] || lon > b[3] || !inRing(lat, lon, c.Polys[i][0]) {
				continue
			}
			hole := false
			for _, h := range c.Polys[i][1:] {
				hole = hole || inRing(lat, lon, h)
			}
			if !hole {
				return c
			}
		}
	}
	return nil
}

// Near returns the country at a point or, offshore, the closest one within
// maxKm, with the distance to its shore. Offshore earthquakes matter most to
// the coast they are nearest.
func (db *DB) Near(lat, lon, maxKm float64) (*Country, float64) {
	if c := db.At(lat, lon); c != nil {
		return c, 0
	}
	var best *Country
	bestKm := maxKm
	k := cellOf(lat, lon)
	dy := int(math.Ceil(maxKm / 111 / cellDeg))
	dx := int(math.Ceil(maxKm / 111 / math.Max(0.15, math.Cos(rad(lat))) / cellDeg))
	n := int(360 / cellDeg)
	for y := -dy; y <= dy; y++ {
		for x := -dx; x <= dx; x++ {
			cx := k[1] + x
			if cx < -n/2 {
				cx += n
			} else if cx >= n/2 {
				cx -= n
			}
			for _, v := range db.coast[[2]int{k[0] + y, cx}] {
				if d := Km(lat, lon, v.lat, v.lon); d < bestKm {
					best, bestKm = v.c, d
				}
			}
		}
	}
	return best, bestKm
}

// NearestCity returns the closest watched city and its distance.
func (db *DB) NearestCity(lat, lon float64) (*City, float64) {
	var best *City
	d := math.Inf(1)
	cities := db.Cities()
	for i := range cities {
		if k := Km(lat, lon, cities[i].Lat, cities[i].Lon); k < d {
			best, d = &cities[i], k
		}
	}
	return best, d
}

func (db *DB) loadSpots() error {
	var rows [][4]any
	if err := gunzip(spotsGz, &rows); err != nil {
		return err
	}
	for _, r := range rows {
		db.spots = append(db.spots, Spot{r[0].(string), r[1].(float64), r[2].(float64), r[3].(string)})
	}
	db.spotsOf = map[string][]Spot{}
	for from, i := 0, 1; i <= len(db.spots); i++ {
		if i == len(db.spots) || db.spots[i].ISO3 != db.spots[from].ISO3 {
			db.spotsOf[db.spots[from].ISO3] = db.spots[from:i]
			from = i
		}
	}
	return nil
}

// NearestSpot finds the closest of the towns that are the largest in their
// square degree, among those of one country if it is named.
func (db *DB) NearestSpot(lat, lon float64, iso3 string) (at Spot, km float64) {
	l := db.spots
	if iso3 != "" {
		l = db.spotsOf[iso3]
	}
	km = math.Inf(1)
	for i := range l {
		if math.Abs(l[i].Lat-lat)*111 < km {
			if d := Km(lat, lon, l[i].Lat, l[i].Lon); d < km {
				at, km = l[i], d
			}
		}
	}
	return at, km
}

// From writes how a point lies from a town: "120 km SSW of Tamale".
func (s Spot) From(lat, lon, km float64) string {
	d := fmt.Sprintf("%.0f", km)
	if km >= 100 {
		d = fmt.Sprintf("%.0f", math.Round(km/10)*10)
	}
	if len(d) > 3 {
		d = d[:len(d)-3] + "," + d[len(d)-3:]
	}
	if km < 5 {
		return "near " + s.Name
	}
	return fmt.Sprintf("%s km %s of %s", d, Compass(Bearing(s.Lat, s.Lon, lat, lon)), s.Name)
}

// Whereabouts describes a point by the closest town, or by its coordinates far out.
func (db *DB) Whereabouts(lat, lon float64) string {
	if at, km := db.NearestSpot(lat, lon, ""); km <= 1500 {
		if c := db.ByISO3(at.ISO3); c != nil {
			return at.From(lat, lon, km) + ", " + c.Name
		}
	}
	ns, ew := "N", "E"
	if lat < 0 {
		ns = "S"
	}
	if lon < 0 {
		ew = "W"
	}
	return fmt.Sprintf("%.1f°%s %.1f°%s", math.Abs(lat), ns, math.Abs(lon), ew)
}

var foldMap = map[rune]string{
	'á': "a", 'à': "a", 'â': "a", 'ä': "a", 'ã': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a", 'é': "e", 'è': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ę': "e", 'ě': "e",
	'í': "i", 'ì': "i", 'î': "i", 'ï': "i", 'ī': "i", 'ı': "i", 'ó': "o", 'ò': "o", 'ô': "o", 'ö': "o", 'õ': "o", 'ø': "o", 'ō': "o", 'ú': "u", 'ù': "u", 'û': "u",
	'ü': "u", 'ū': "u", 'ů': "u", 'ç': "c", 'ć': "c", 'č': "c", 'ñ': "n", 'ń': "n", 'ň': "n", 'ş': "s", 'ś': "s", 'š': "s", 'ž': "z", 'ź': "z", 'ż': "z", 'ý': "y",
	'ğ': "g", 'ł': "l", 'ř': "r", 'ť': "t", 'ď': "d", 'đ': "d", 'ß': "ss", 'æ': "ae", 'œ': "oe", '\'': "", '’': "", '‘': "", 'ʻ': "", '`': "",
}

// Fold lowercases a name and strips diacritics and apostrophes.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if v, ok := foldMap[r]; ok {
			b.WriteString(v)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Names that people use, where the atlas has a formal or an outdated one.
var everyday = map[string]string{
	"RUS": "Russia", "KOR": "South Korea", "PRK": "North Korea", "LAO": "Laos", "BRN": "Brunei", "SWZ": "Eswatini", "CPV": "Cabo Verde", "FSM": "Micronesia", "GMB": "Gambia",
	"CZE": "Czechia", "FRO": "Faroe Islands", "STP": "São Tomé and Príncipe", "HMD": "Heard and McDonald Islands", "SGS": "South Georgia and the South Sandwich Islands",
}

// Adjectives and alternate names that appear in headlines far more often than
// the formal country name does.
var aliases = map[string]string{
	"us": "USA", "u.s": "USA", "usa": "USA", "america": "USA", "american": "USA", "united states": "USA", "uk": "GBR", "britain": "GBR", "british": "GBR",
	"england": "GBR", "scotland": "GBR", "wales": "GBR", "russia": "RUS", "russian": "RUS", "china": "CHN", "chinese": "CHN", "india": "IND", "indian": "IND",
	"indonesia": "IDN", "indonesian": "IDN", "pakistan": "PAK", "pakistani": "PAK", "nigeria": "NGA", "nigerian": "NGA", "brazil": "BRA", "brazilian": "BRA",
	"bangladesh": "BGD", "bangladeshi": "BGD", "ethiopia": "ETH", "ethiopian": "ETH", "mexico": "MEX", "mexican": "MEX", "japan": "JPN", "japanese": "JPN",
	"iran": "IRN", "iranian": "IRN", "iraq": "IRQ", "iraqi": "IRQ", "israel": "ISR", "israeli": "ISR", "gaza": "PSE", "palestinian": "PSE", "west bank": "PSE",
	"ukraine": "UKR", "ukrainian": "UKR", "turkey": "TUR", "turkish": "TUR", "turkiye": "TUR", "syria": "SYR", "syrian": "SYR", "lebanon": "LBN", "lebanese": "LBN",
	"egypt": "EGY", "egyptian": "EGY", "sudan": "SDN", "sudanese": "SDN", "south sudan": "SSD", "somalia": "SOM", "somali": "SOM", "kenya": "KEN", "kenyan": "KEN",
	"congo": "COD", "dr congo": "COD", "drc": "COD", "south africa": "ZAF", "south african": "ZAF", "france": "FRA", "french": "FRA", "germany": "DEU", "german": "DEU",
	"spain": "ESP", "spanish": "ESP", "italy": "ITA", "italian": "ITA", "greece": "GRC", "greek": "GRC", "poland": "POL", "polish": "POL", "netherlands": "NLD", "dutch": "NLD",
	"australia": "AUS", "australian": "AUS", "new zealand": "NZL", "canada": "CAN", "canadian": "CAN", "argentina": "ARG", "argentine": "ARG", "chile": "CHL", "chilean": "CHL",
	"peru": "PER", "peruvian": "PER", "colombia": "COL", "colombian": "COL", "venezuela": "VEN", "venezuelan": "VEN", "ecuador": "ECU", "bolivia": "BOL", "cuba": "CUB", "haiti": "HTI",
	"philippines": "PHL", "philippine": "PHL", "filipino": "PHL", "vietnam": "VNM", "vietnamese": "VNM", "thailand": "THA", "thai": "THA", "myanmar": "MMR", "malaysia": "MYS",
	"malaysian": "MYS", "singapore": "SGP", "cambodia": "KHM", "laos": "LAO", "taiwan": "TWN", "taiwanese": "TWN", "south korea": "KOR", "south korean": "KOR", "north korea": "PRK",
	"nepal": "NPL", "sri lanka": "LKA", "afghanistan": "AFG", "afghan": "AFG", "saudi": "SAU", "saudi arabia": "SAU", "yemen": "YEM", "yemeni": "YEM", "qatar": "QAT", "uae": "ARE",
	"libya": "LBY", "algeria": "DZA", "morocco": "MAR", "tunisia": "TUN", "mali": "MLI", "niger": "NER", "burkina faso": "BFA", "cameroon": "CMR", "ghana": "GHA", "uganda": "UGA",
	"rwanda": "RWA", "tanzania": "TZA", "mozambique": "MOZ", "madagascar": "MDG", "zimbabwe": "ZWE", "eritrea": "ERI", "iceland": "ISL", "norway": "NOR", "sweden": "SWE",
	"finland": "FIN", "denmark": "DNK", "portugal": "PRT", "belgium": "BEL", "austria": "AUT", "switzerland": "CHE", "hungary": "HUN", "romania": "ROU", "bulgaria": "BGR",
	"republic of korea": "KOR", "czech republic": "CZE", "swaziland": "SWZ", "ivory coast": "CIV", "cape verde": "CPV", "burma": "MMR",
	"serbia": "SRB", "papua new guinea": "PNG", "fiji": "FJI", "vanuatu": "VUT", "tonga": "TON",
}

// Names that are far more often a person, a thing or a different place.
var notPlaces = map[string]bool{"jersey": true, "guernsey": true, "chad": true, "jordan": true, "georgia": true, "dominica": true, "palau": true, "niue": true}

func (db *DB) loadGazetteer() error {
	var rows [][5]any
	if err := gunzip(gazetteerGz, &rows); err != nil {
		return err
	}
	add := func(p place) {
		db.places[p.Name] = p
		db.maxWords = max(db.maxWords, strings.Count(p.Name, " ")+1)
	}
	for _, r := range rows {
		add(place{r[0].(string), r[1].(float64), r[2].(float64), r[3].(string), r[4].(string)[0]})
	}
	for _, c := range db.Countries {
		if n := Fold(c.Name); len(n) > 3 && !notPlaces[n] {
			add(place{n, c.Lat, c.Lon, c.ISO3, 'n'})
		}
	}
	for n, iso := range aliases {
		if c := db.iso3[iso]; c != nil {
			add(place{n, c.Lat, c.Lon, iso, 'n'})
		}
	}
	return nil
}

// Mention is a place named in some text.
type Mention struct {
	Name     string  `json:"name"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	ISO3     string  `json:"iso3"`
	Specific bool    `json:"specific"` // a city or province rather than a whole country
}

// Mentions finds the places named in a headline, longest names first. Only
// capitalised words count, so "nice weather" never lands on the Riviera.
func (db *DB) Mentions(text string) []Mention {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return !(unicode.IsLetter(r) || r == '\'' || r == '’' || r == '.' || r == '-')
	})
	var out []Mention
	seen := map[string]bool{}
	for i := 0; i < len(words); {
		step := 1
		if !unicode.IsUpper([]rune(words[i])[0]) {
			i++
			continue
		}
		for n := min(db.maxWords, len(words)-i); n >= 1; n-- {
			key := strings.TrimSuffix(strings.Trim(Fold(strings.Join(words[i:i+n], " ")), ".-"), "s ")
			p, ok := db.places[key]
			if !ok {
				p, ok = db.places[strings.TrimSuffix(key, "s")] // "Indonesia's" folds to "indonesias"
			}
			if !ok || (key == "us" && words[i] != "US") {
				continue
			}
			if !seen[p.Name] {
				seen[p.Name] = true
				out = append(out, Mention{p.Name, p.Lat, p.Lon, p.ISO3, p.Type != 'n'})
			}
			step = n
			break
		}
		i += step
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Specific && !out[b].Specific })
	return out
}
